package hub

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	integrationModel "github.com/flipped-aurora/gin-vue-admin/server/model/integration"
	integration "github.com/flipped-aurora/gin-vue-admin/server/service/integration"
	"github.com/flipped-aurora/gin-vue-admin/server/service/integration/connectors/transport"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

const (
	// leaseTime is how long a claimed task belongs to its runner without being
	// renewed. After that, e.g. after a crash, any runner may claim it.
	leaseTime       = 10 * time.Minute
	maxBizKeyLength = 128

	enqueueAttempts   = 3
	enqueueRetryDelay = 50 * time.Millisecond
)

// errLeaseLost means another runner has taken over the task, so this one must
// not write its result.
var errLeaseLost = errors.New("task lease lost")

// Change is one changed business object of the source.
type Change struct {
	// BizKey is used exactly as given, 1 to 128 characters.
	BizKey string
	// Version orders the changes of one object: the source's modify time in
	// milliseconds, or a version number.
	Version int64
	// Payload must encode as JSON. Leave out values that differ on every read,
	// or the same data counts as changed each time.
	Payload any
}

// Queue stores tasks and hands them out.
type Queue struct {
	db    *gorm.DB
	codec *integration.SecretCodec
	now   func() time.Time
}

func NewQueue(db *gorm.DB, codec *integration.SecretCodec, now func() time.Time) *Queue {
	// Whole milliseconds in UTC are what every database stores unchanged.
	return &Queue{db: db, codec: codec, now: func() time.Time { return storedTime(now()) }}
}

func storedTime(t time.Time) time.Time { return t.UTC().Truncate(time.Millisecond) }

type preparedChange struct {
	Change
	hash, encrypted string
}

// Enqueue saves one page of changes together with the polling progress, or
// nothing at all. A zero cursor leaves the progress as it is. It returns how
// many changes were new.
func (q *Queue) Enqueue(flow Flow, changes []Change, cursor time.Time) (int, error) {
	prepared, err := q.prepare(flow, changes)
	if err != nil {
		return 0, err
	}
	accepted := 0
	err = retrySave(func() error {
		accepted, err = q.save(flow, prepared, cursor)
		return err
	})
	return accepted, err
}

// prepare checks and encrypts changes before a transaction is opened.
func (q *Queue) prepare(flow Flow, changes []Change) ([]preparedChange, error) {
	prepared := make([]preparedChange, len(changes))
	for i, change := range changes {
		if change.BizKey == "" || utf8.RuneCountInString(change.BizKey) > maxBizKeyLength {
			return nil, fmt.Errorf("flow %s: a business key must have 1 to %d characters", flow.Name, maxBizKeyLength)
		}
		payload, err := json.Marshal(change.Payload)
		if err != nil {
			return nil, fmt.Errorf("flow %s: payload cannot be encoded as JSON", flow.Name)
		}
		encrypted, err := q.codec.Encrypt(string(payload))
		if err != nil {
			return nil, fmt.Errorf("flow %s: payload cannot be encrypted", flow.Name)
		}
		sum := sha256.Sum256(payload)
		prepared[i] = preparedChange{Change: change, hash: hex.EncodeToString(sum[:]), encrypted: encrypted}
	}
	return prepared, nil
}

// retrySave repeats a transaction that failed, e.g. by a deadlock.
func retrySave(save func() error) error {
	for attempt := 1; ; attempt++ {
		err := save()
		if err == nil || attempt == enqueueAttempts {
			return err
		}
		time.Sleep(time.Duration(attempt) * enqueueRetryDelay)
	}
}

// save is one attempt of Enqueue. It leaves nothing behind when it fails, e.g.
// by a deadlock, so it can simply be repeated.
func (q *Queue) save(flow Flow, changes []preparedChange, cursor time.Time) (accepted int, err error) {
	err = q.db.Transaction(func(tx *gorm.DB) error {
		for _, change := range changes {
			added, err := q.put(tx, flow, change)
			if err != nil {
				return err
			}
			if added {
				accepted++
			}
		}
		if cursor.IsZero() {
			return nil
		}
		// A source whose clock is ahead must not move the progress past now, or
		// later changes would be skipped.
		cursor = storedTime(cursor)
		if now := q.now(); cursor.After(now) {
			cursor = now
		}
		return tx.Model(&integrationModel.HubFlow{}).
			Where("flow = ? AND (cursor_time IS NULL OR cursor_time < ?)", flow.Name, cursor).
			Update("cursor_time", cursor).Error
	})
	if err != nil {
		return 0, err
	}
	return accepted, nil
}

func (q *Queue) put(tx *gorm.DB, flow Flow, change preparedChange) (bool, error) {
	keyHash := integrationModel.HubKeyHash(flow.Name, change.BizKey)
	now := q.now()
	// Look without a lock first: on MySQL, locking a key that does not exist
	// blocks its neighbours too, and flows that enqueue at the same time would
	// deadlock.
	var ids []uint
	if err := tx.Model(&integrationModel.HubTask{}).Where("key_hash = ?", keyHash).Limit(1).Pluck("id", &ids).Error; err != nil {
		return false, err
	}
	if len(ids) == 0 {
		return true, tx.Create(&integrationModel.HubTask{
			KeyHash:          keyHash,
			Flow:             flow.Name,
			BizKey:           change.BizKey,
			SourceVersion:    change.Version,
			PayloadHash:      change.hash,
			PayloadEncrypted: change.encrypted,
			Status:           integrationModel.HubStatusPending,
			Step:             flow.Steps[0].Name,
			NextRunAt:        &now,
		}).Error
	}
	var task integrationModel.HubTask
	if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("key_hash = ?", keyHash).First(&task).Error; err != nil {
		return false, err
	}
	if change.Version < task.SourceVersion || (change.Version == task.SourceVersion && change.hash == task.PayloadHash) {
		return false, nil
	}
	updates := map[string]any{"dirty": true}
	if task.Status != integrationModel.HubStatusRunning {
		updates = restartUpdates(flow, now)
	}
	updates["source_version"] = change.Version
	updates["payload_hash"] = change.hash
	updates["payload_encrypted"] = change.encrypted
	return true, tx.Model(&integrationModel.HubTask{}).Where("id = ?", task.ID).Updates(updates).Error
}

// restartUpdates makes a task run again from the first step.
func restartUpdates(flow Flow, now time.Time) map[string]any {
	return map[string]any{
		"status":             integrationModel.HubStatusPending,
		"step":               flow.Steps[0].Name,
		"attempts":           0,
		"next_run_at":        now,
		"lease_token":        "",
		"lease_until":        nil,
		"dirty":              false,
		"last_error_code":    "",
		"last_error_message": "",
		"manual_since":       nil,
		"waiting_since":      nil,
	}
}

// claim is a task this runner holds, with the data it had when claimed.
type claim struct {
	flow       Flow
	task       integrationModel.HubTask
	token      string
	payload    []byte
	payloadErr error
}

const dueCondition = "((status IN ? AND next_run_at <= ?) OR (status = ? AND lease_until < ?))"

// claimNext takes the task that has been due longest, or returns nil.
func (q *Queue) claimNext(flow Flow) (*claim, error) {
	for {
		now := q.now()
		due := []any{[]string{integrationModel.HubStatusPending, integrationModel.HubStatusRetrying}, now, integrationModel.HubStatusRunning, now}
		var ids []uint
		err := q.db.Model(&integrationModel.HubTask{}).Where("flow = ?", flow.Name).Where(dueCondition, due...).
			Order("next_run_at, id").Limit(1).Pluck("id", &ids).Error
		if err != nil || len(ids) == 0 {
			return nil, err
		}
		c, err := q.claimTask(flow, ids[0], due, now)
		if c != nil || err != nil {
			return c, err
		}
	}
}

// claimTask returns nil when another runner was faster. The update, the read
// and a possible restart share one transaction: otherwise new data could
// arrive in between and be used by a later step.
func (q *Queue) claimTask(flow Flow, id uint, due []any, now time.Time) (*claim, error) {
	c := &claim{flow: flow, token: rand.Text()}
	won := false
	err := q.db.Transaction(func(tx *gorm.DB) error {
		result := tx.Model(&integrationModel.HubTask{}).Where("id = ?", id).Where(dueCondition, due...).
			Updates(map[string]any{"status": integrationModel.HubStatusRunning, "lease_token": c.token, "lease_until": now.Add(leaseTime)})
		if result.Error != nil || result.RowsAffected == 0 {
			return result.Error
		}
		won = true
		if err := tx.First(&c.task, id).Error; err != nil {
			return err
		}
		if !c.task.Dirty && flow.stepIndex(c.task.Step) >= 0 {
			return nil
		}
		c.task.Dirty, c.task.Step, c.task.Attempts, c.task.WaitingSince = false, flow.Steps[0].Name, 0, nil
		return tx.Model(&integrationModel.HubTask{}).Where("id = ?", id).
			Updates(map[string]any{"dirty": false, "step": c.task.Step, "attempts": 0, "waiting_since": nil}).Error
	})
	if err != nil || !won {
		return nil, err
	}
	payload, err := q.codec.Decrypt(c.task.PayloadEncrypted)
	if err != nil || payload == "" {
		c.payloadErr = errors.New("来源数据无法解密，请确认部署密钥没有变化")
		return c, nil
	}
	c.payload = []byte(payload)
	return c, nil
}

func (c *claim) owned(tx *gorm.DB) *gorm.DB {
	return tx.Model(&integrationModel.HubTask{}).Where("id = ? AND lease_token = ?", c.task.ID, c.token)
}

func (q *Queue) renew(c *claim) error {
	result := c.owned(q.db).Update("lease_until", q.now().Add(leaseTime))
	if result.Error != nil || result.RowsAffected > 0 {
		return result.Error
	}
	// MySQL also reports no affected rows when nothing changed.
	var count int64
	if err := c.owned(q.db).Count(&count).Error; err != nil {
		return err
	}
	if count == 0 {
		return errLeaseLost
	}
	return nil
}

// logEntry is what happened to a task in one step.
type logEntry struct {
	step, result, code, message string
	took                        time.Duration
}

// advance records a finished step and moves on to the next one.
func (q *Queue) advance(c *claim, next string, entry logEntry) error {
	err := q.db.Transaction(func(tx *gorm.DB) error {
		result := c.owned(tx).Updates(map[string]any{
			"step": next, "attempts": 0, "last_error_code": "", "last_error_message": "", "waiting_since": nil, "lease_until": q.now().Add(leaseTime),
		})
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected == 0 {
			return errLeaseLost
		}
		return saveLog(tx, c.task, entry, 0)
	})
	if err == nil {
		c.task.Step, c.task.Attempts = next, 0
		c.task.LastErrorCode, c.task.LastErrorMessage, c.task.WaitingSince = "", "", nil
	}
	return err
}

// outcome is the state a run leaves its task in.
type outcome struct {
	status, step  string
	attempts      int
	nextRunAt     time.Time
	code, message string
}

// finish ends the claim. A task whose source changed during the run starts
// over with the new data, whatever the outcome was.
func (q *Queue) finish(c *claim, end outcome, entry logEntry) error {
	return q.db.Transaction(func(tx *gorm.DB) error {
		now := q.now()
		updates := map[string]any{
			"status":             end.status,
			"step":               end.step,
			"attempts":           end.attempts,
			"lease_token":        "",
			"lease_until":        nil,
			"last_error_code":    limitText(end.code, integrationModel.HubErrorCodeLimit),
			"last_error_message": limitMessage(end.message),
			"manual_since":       nil,
			"waiting_since":      c.waitingSince(end.code, now),
		}
		if !end.nextRunAt.IsZero() {
			updates["next_run_at"] = storedTime(end.nextRunAt)
		}
		switch end.status {
		case integrationModel.HubStatusSuccess:
			updates["payload_encrypted"] = ""
		case integrationModel.HubStatusManual:
			updates["manual_since"] = now
		}
		result := c.owned(tx).Where("dirty = ?", false).Updates(updates)
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected == 0 {
			result = c.owned(tx).Where("dirty = ?", true).Updates(restartUpdates(c.flow, now))
			if result.Error != nil {
				return result.Error
			}
			if result.RowsAffected == 0 {
				return errLeaseLost
			}
			entry.result = integrationModel.HubResultRestart
		}
		if c.sameWait(entry) {
			return nil
		}
		return saveLog(tx, c.task, entry, 0)
	})
}

func saveLog(tx *gorm.DB, task integrationModel.HubTask, entry logEntry, operatorID uint) error {
	return tx.Create(&integrationModel.HubTaskLog{
		TaskID:        task.ID,
		SourceVersion: task.SourceVersion,
		Step:          entry.step,
		Result:        entry.result,
		ErrorCode:     limitText(entry.code, integrationModel.HubErrorCodeLimit),
		Message:       limitMessage(entry.message),
		DurationMs:    entry.took.Milliseconds(),
		OperatorID:    operatorID,
	}).Error
}

func limitMessage(message string) string {
	return limitText(message, integrationModel.HubMessageLimit)
}

// limitText makes text fit its column. MySQL refuses text that is too long or
// not UTF-8, and a result that cannot be saved would repeat the step forever.
// Truncate adds one character when it cuts.
func limitText(text string, limit int) string {
	return transport.Truncate(strings.ToValidUTF8(text, "?"), limit-1)
}
