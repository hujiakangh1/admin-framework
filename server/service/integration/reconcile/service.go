package reconcile

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	integrationModel "github.com/flipped-aurora/gin-vue-admin/server/model/integration"
	"github.com/flipped-aurora/gin-vue-admin/server/service/integration/connectors/transport"
	"go.uber.org/zap"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

const (
	settingName  = "default"
	defaultRunAt = "06:30"
	// runTimeout must stay below leaseTime, or a second run could start.
	runTimeout      = 25 * time.Minute
	leaseTime       = 30 * time.Minute
	saveBatch       = 200
	maxActionItems  = 100
	maxReason       = 200
	defaultPageSize = 10
	maxPageSize     = 100
)

// Names of the manual actions.
const (
	ActionIgnore  = "ignore"
	ActionRestore = "restore"
)

// ErrInvalid marks a rejected request. Its text is shown to operators.
var ErrInvalid = errors.New("对账参数错误")

type Service struct {
	db     *gorm.DB
	checks []Check
	logger *zap.Logger
}

func NewService(db *gorm.DB, checks []Check, logger *zap.Logger) *Service {
	return &Service{db: db, checks: checks, logger: logger}
}

// storedTime is kept unchanged by every database.
func storedTime(t time.Time) time.Time { return t.UTC().Truncate(time.Millisecond) }

// nextRun is the next time of day after now, in Beijing.
func nextRun(now time.Time, runAt string) (time.Time, error) {
	hour, minute, err := ParseRunAt(runAt)
	if err != nil {
		return time.Time{}, err
	}
	local := now.In(transport.ChinaTime)
	next := time.Date(local.Year(), local.Month(), local.Day(), hour, minute, 0, 0, transport.ChinaTime)
	if !next.After(now) {
		next = next.AddDate(0, 0, 1)
	}
	return next.UTC(), nil
}

// setting returns the only row, creating it switched off.
func (s *Service) setting() (integrationModel.HubReconcileSetting, error) {
	var row integrationModel.HubReconcileSetting
	err := s.db.Where("name = ?", settingName).First(&row).Error
	if !errors.Is(err, gorm.ErrRecordNotFound) {
		return row, err
	}
	fresh := integrationModel.HubReconcileSetting{Name: settingName, RunAt: defaultRunAt}
	if err := s.db.Clauses(clause.OnConflict{DoNothing: true}).Create(&fresh).Error; err != nil {
		return row, err
	}
	err = s.db.Where("name = ?", settingName).First(&row).Error
	return row, err
}

// Save switches the daily run on or off and sets its time.
func (s *Service) Save(enabled bool, runAt string, operatorID uint, now time.Time) error {
	next, err := nextRun(now, runAt)
	if err != nil {
		return err
	}
	row, err := s.setting()
	if err != nil {
		return err
	}
	return s.db.Model(&row).Updates(map[string]any{"enabled": enabled, "run_at": runAt, "next_run_at": next, "updated_by": operatorID}).Error
}

// Request starts a run within a minute, also while the daily run is off.
func (s *Service) Request(now time.Time) error {
	row, err := s.setting()
	if err != nil {
		return err
	}
	if running(row, now) {
		return fmt.Errorf("%w：正在对账，请等它完成", ErrInvalid)
	}
	return s.db.Model(&row).Update("requested_at", storedTime(now)).Error
}

func running(row integrationModel.HubReconcileSetting, now time.Time) bool {
	return row.LeaseUntil != nil && row.LeaseUntil.After(now)
}

// Tick runs all checks when they are due. It is called every minute and
// returns whether it ran. After a crash the run starts again when the lease is
// over.
func (s *Service) Tick(ctx context.Context, now time.Time) (bool, error) {
	now = storedTime(now)
	claim := s.db.Model(&integrationModel.HubReconcileSetting{}).
		Where("name = ? AND (lease_until IS NULL OR lease_until <= ?)", settingName, now).
		Where("requested_at IS NOT NULL OR (enabled = ? AND next_run_at <= ?)", true, now).
		Update("lease_until", storedTime(now.Add(leaseTime)))
	if claim.Error != nil || claim.RowsAffected == 0 {
		return false, claim.Error
	}
	runCtx, cancel := context.WithTimeout(ctx, runTimeout)
	defer cancel()
	runErr := s.run(runCtx, now)
	row, err := s.setting()
	if err != nil {
		return true, errors.Join(runErr, err)
	}
	finished := storedTime(time.Now())
	if finished.Before(now) {
		finished = now // the clock of a test
	}
	next, err := nextRun(now, row.RunAt)
	if err != nil {
		return true, errors.Join(runErr, err)
	}
	return true, errors.Join(runErr, s.db.Model(&row).Updates(map[string]any{
		"lease_until": nil, "requested_at": nil, "next_run_at": next, "last_run_at": finished,
	}).Error)
}

// run does every check. One that fails does not stop the others and keeps the
// differences it found before.
func (s *Service) run(ctx context.Context, now time.Time) error {
	sources := &Sources{DB: s.db.WithContext(ctx), Now: now}
	var failures error
	for _, check := range s.checks {
		if err := s.runCheck(ctx, check, sources, now); err != nil {
			failures = errors.Join(failures, fmt.Errorf("%s: %w", check.Name, err))
		}
	}
	return failures
}

// runCheck returns an error only when the result cannot be saved.
func (s *Service) runCheck(ctx context.Context, check Check, sources *Sources, now time.Time) error {
	row := integrationModel.HubReconcileCheck{CheckName: check.Name, CheckedAt: &now, Status: integrationModel.ReconcileCheckSkipped}
	updates := []string{"status", "message", "checked_at", "updated_at"}
	active, err := check.Active(s.db)
	var result Result
	if err == nil && active {
		result, err = guarded(ctx, check, sources)
	}
	switch {
	case err != nil:
		text, hidden := explain(err)
		row.Status, row.Message = integrationModel.ReconcileCheckFailed, firstRunes(text, integrationModel.HubMessageLimit)
		if hidden {
			s.logger.Error("对账没有完成", zap.String("check", check.Name), zap.Error(err))
		}
	case active:
		row.Status, row.Compared, row.OKAt = integrationModel.ReconcileCheckSuccess, result.Compared, &now
		updates = append(updates, "compared", "ok_at")
	default:
		updates = append(updates, "compared")
	}
	return s.db.Transaction(func(tx *gorm.DB) error {
		if row.Status != integrationModel.ReconcileCheckFailed {
			if err := saveItems(tx, check.Name, result.Differences, now); err != nil {
				return err
			}
		}
		return tx.Clauses(clause.OnConflict{Columns: []clause.Column{{Name: "check_name"}}, DoUpdates: clause.AssignmentColumns(updates)}).Create(&row).Error
	})
}

// guarded keeps a panic from ending the whole run.
func guarded(ctx context.Context, check Check, sources *Sources) (result Result, err error) {
	defer func() {
		if cause := recover(); cause != nil {
			err = fmt.Errorf("panic: %v", cause)
		}
	}()
	return check.Run(ctx, sources)
}

// saveItems makes the stored differences of a check those that were found now.
// What a person has ignored stays ignored until the difference is gone.
func saveItems(tx *gorm.DB, check string, differences []Difference, now time.Time) error {
	var stored []integrationModel.HubReconcileItem
	if err := tx.Select("id", "key_hash").Where("check_name = ?", check).Find(&stored).Error; err != nil {
		return err
	}
	var rows []integrationModel.HubReconcileItem
	current := map[string]bool{}
	for _, d := range differences {
		hash := integrationModel.HubKeyHash(check, d.BizKey, d.Kind)
		if current[hash] {
			continue
		}
		current[hash] = true
		rows = append(rows, integrationModel.HubReconcileItem{
			KeyHash: hash, CheckName: check, BizKey: firstRunes(d.BizKey, 128), Kind: d.Kind, Detail: firstRunes(d.Detail, integrationModel.HubMessageLimit),
			Status: integrationModel.ReconcileItemOpen, FirstSeenAt: now, LastSeenAt: now,
		})
	}
	var gone []uint
	for _, item := range stored {
		if !current[item.KeyHash] {
			gone = append(gone, item.ID)
		}
	}
	for ids := range slices.Chunk(gone, saveBatch) {
		if err := tx.Where("id IN ?", ids).Delete(&integrationModel.HubReconcileItem{}).Error; err != nil {
			return err
		}
	}
	if len(rows) == 0 {
		return nil
	}
	return tx.Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "key_hash"}},
		DoUpdates: clause.AssignmentColumns([]string{"detail", "last_seen_at", "updated_at"}),
	}).CreateInBatches(rows, saveBatch).Error
}

func firstRunes(text string, limit int) string {
	if utf8.RuneCountInString(text) <= limit {
		return text
	}
	return string([]rune(text)[:limit])
}

type Overview struct {
	integrationModel.HubReconcileSetting
	// Running is true from the request until the run is over.
	Running bool        `json:"running"`
	Checks  []CheckView `json:"checks"`
}

type CheckView struct {
	Name      string     `json:"name"`
	Title     string     `json:"title"`
	Active    bool       `json:"active"` // what it compares is switched on
	Status    string     `json:"status"` // empty before the first run
	Message   string     `json:"message"`
	Compared  int        `json:"compared"`
	Open      int64      `json:"open"`
	Ignored   int64      `json:"ignored"`
	CheckedAt *time.Time `json:"checkedAt"`
	OKAt      *time.Time `json:"okAt"`
}

func (s *Service) Overview(now time.Time) (Overview, error) {
	overview := Overview{Checks: make([]CheckView, 0, len(s.checks))}
	var err error
	if overview.HubReconcileSetting, err = s.setting(); err != nil {
		return overview, err
	}
	overview.Running = overview.RequestedAt != nil || running(overview.HubReconcileSetting, now)
	var rows []integrationModel.HubReconcileCheck
	if err := s.db.Find(&rows).Error; err != nil {
		return overview, err
	}
	var counts []struct {
		CheckName, Status string
		Total             int64
	}
	if err := s.db.Model(&integrationModel.HubReconcileItem{}).Select("check_name, status, COUNT(*) AS total").Group("check_name, status").Scan(&counts).Error; err != nil {
		return overview, err
	}
	for _, check := range s.checks {
		view := CheckView{Name: check.Name, Title: check.Title}
		if view.Active, err = check.Active(s.db); err != nil {
			return overview, err
		}
		for _, row := range rows {
			if row.CheckName == check.Name {
				view.Status, view.Message, view.Compared, view.CheckedAt, view.OKAt = row.Status, row.Message, row.Compared, row.CheckedAt, row.OKAt
			}
		}
		for _, count := range counts {
			switch {
			case count.CheckName != check.Name:
			case count.Status == integrationModel.ReconcileItemIgnored:
				view.Ignored = count.Total
			default:
				view.Open = count.Total
			}
		}
		overview.Checks = append(overview.Checks, view)
	}
	return overview, nil
}

// Filter selects differences; empty fields match everything.
type Filter struct {
	Check, Status, Kind string
	BizKey              string // beginning of the key
	Page, PageSize      int
}

var likeEscaper = strings.NewReplacer("!", "!!", "%", "!%", "_", "!_")

func (s *Service) Items(filter Filter) (list []integrationModel.HubReconcileItem, total int64, err error) {
	query := s.db.Model(&integrationModel.HubReconcileItem{})
	for column, value := range map[string]string{"check_name": filter.Check, "status": filter.Status, "kind": filter.Kind} {
		if value != "" {
			query = query.Where(column+" = ?", value)
		}
	}
	if filter.BizKey != "" {
		query = query.Where("biz_key LIKE ? ESCAPE '!'", likeEscaper.Replace(filter.BizKey)+"%")
	}
	if err := query.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	size := filter.PageSize
	if size <= 0 {
		size = defaultPageSize
	}
	size = min(size, maxPageSize)
	list = []integrationModel.HubReconcileItem{}
	err = query.Order("first_seen_at DESC, id DESC").Offset((max(filter.Page, 1) - 1) * size).Limit(size).Find(&list).Error
	return list, total, err
}

// Act ignores differences or takes that back. It returns how many it changed.
func (s *Service) Act(action string, ids []uint, reason string, operatorID uint) (int64, error) {
	reason = strings.TrimSpace(reason)
	if len(ids) == 0 || len(ids) > maxActionItems {
		return 0, fmt.Errorf("%w：每次选择 1 到 %d 条", ErrInvalid, maxActionItems)
	}
	from, updates := integrationModel.ReconcileItemOpen, map[string]any{"status": integrationModel.ReconcileItemIgnored, "reason": reason, "operator_id": operatorID}
	switch action {
	case ActionIgnore:
		if reason == "" || utf8.RuneCountInString(reason) > maxReason {
			return 0, fmt.Errorf("%w：请填写忽略原因，最多 %d 字", ErrInvalid, maxReason)
		}
	case ActionRestore:
		from = integrationModel.ReconcileItemIgnored
		updates = map[string]any{"status": integrationModel.ReconcileItemOpen, "reason": "", "operator_id": operatorID}
	default:
		return 0, fmt.Errorf("%w：不支持的操作", ErrInvalid)
	}
	result := s.db.Model(&integrationModel.HubReconcileItem{}).Where("id IN ? AND status = ?", ids, from).Updates(updates)
	return result.RowsAffected, result.Error
}
