package hub

import (
	"fmt"
	"time"

	integrationModel "github.com/flipped-aurora/gin-vue-admin/server/model/integration"
	integration "github.com/flipped-aurora/gin-vue-admin/server/service/integration"
	"github.com/flipped-aurora/gin-vue-admin/server/service/integration/connectors/beisen"
	"github.com/flipped-aurora/gin-vue-admin/server/service/integration/connectors/transport"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

const (
	// A snapshot with more removals than both limits waits for a person: it
	// more likely shows a problem in the source than a real change.
	freeRemovals       = 3
	freeRemovalPercent = 5

	approvalTime = time.Hour
	// snapshotVersion is the version of every snapshot task. A snapshot has no
	// modify time, so only its content tells whether something changed.
	snapshotVersion = 1
	snapshotBatch   = 500
)

// SourceState is what the source says about one object.
type SourceState string

const (
	SourceActive   SourceState = "active"
	SourceInactive SourceState = "inactive" // switched off in the source
	SourceMissing  SourceState = "missing"  // no longer returned by the source
)

// SnapshotItem is one object of a snapshot. A step only sees Payload, so
// Payload must also tell the state.
type SnapshotItem struct {
	BizKey  string
	State   SourceState
	Payload any
}

// Beisen returns a new client of the default connection for every poll: the
// scrolling queries of two flows must not share a session.
func (p *PollRun) Beisen() (*beisen.HTTPClient, error) {
	client, _, err := integration.NewBeisenClient(p.queue.db, 0)
	if err != nil {
		return nil, transport.WithClass(transport.ClassConnection, err)
	}
	return client, nil
}

// Known returns the business keys that were active in the last accepted
// snapshot.
func (p *PollRun) Known() ([]string, error) {
	var keys []string
	err := p.queue.db.Model(&integrationModel.HubSourceItem{}).
		Where("flow = ? AND state = ?", p.flow.Name, string(SourceActive)).Order("id").Pluck("biz_key", &keys).Error
	return keys, err
}

// EmitSnapshot saves the current state of the source: a task for everything
// that changed, or nothing at all when too many objects were switched off or
// went missing at once. Known objects that items does not mention stay as they
// are, so the flow has to list the missing ones itself. A flow uses either
// Emit or EmitSnapshot.
func (p *PollRun) EmitSnapshot(items []SnapshotItem) error {
	states := make(map[string]SourceState, len(items))
	changes := make([]Change, len(items))
	for i, item := range items {
		if _, repeated := states[item.BizKey]; repeated {
			return fmt.Errorf("flow %s: a snapshot holds the same business key twice", p.flow.Name)
		}
		switch item.State {
		case SourceActive, SourceInactive, SourceMissing:
		default:
			return fmt.Errorf("flow %s: unknown source state %q", p.flow.Name, item.State)
		}
		states[item.BizKey] = item.State
		changes[i] = Change{BizKey: item.BizKey, Version: snapshotVersion, Payload: item.Payload}
	}
	prepared, err := p.queue.prepare(p.flow, changes)
	if err != nil {
		return err
	}
	return retrySave(func() error { return p.queue.saveSnapshot(p.flow, prepared, states) })
}

func (q *Queue) saveSnapshot(flow Flow, changes []preparedChange, states map[string]SourceState) error {
	return q.db.Transaction(func(tx *gorm.DB) error {
		// Locked first, so that an approval cannot arrive in between.
		var row integrationModel.HubFlow
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("flow = ?", flow.Name).First(&row).Error; err != nil {
			return err
		}
		var known []integrationModel.HubSourceItem
		if err := tx.Where("flow = ?", flow.Name).Find(&known).Error; err != nil {
			return err
		}
		removals := countRemovals(known, states)
		if removals.tooMany() && !approved(row, removals.count, q.now()) {
			return setRemovals(tx, row.ID, removals.count)
		}
		if err := q.putChanged(tx, flow, changes); err != nil {
			return err
		}
		if err := q.saveStates(tx, flow, known, changes, states); err != nil {
			return err
		}
		return setRemovals(tx, row.ID, 0)
	})
}

type removals struct{ count, active int }

// countRemovals compares a snapshot with the last accepted one.
func countRemovals(known []integrationModel.HubSourceItem, states map[string]SourceState) (r removals) {
	for _, item := range known {
		if item.State != string(SourceActive) {
			continue
		}
		r.active++
		if state, mentioned := states[item.BizKey]; mentioned && state != SourceActive {
			r.count++
		}
	}
	return r
}

func (r removals) tooMany() bool {
	return r.count > freeRemovals && r.count*100 > r.active*freeRemovalPercent
}

func approved(row integrationModel.HubFlow, count int, now time.Time) bool {
	return row.ApprovedUntil != nil && row.ApprovedUntil.After(now) && count <= row.ApprovedRemovals
}

// setRemovals records how many removals wait for a person. Every snapshot uses
// up the approval, whether it was enough or not.
func setRemovals(tx *gorm.DB, flowID uint, pending int) error {
	return tx.Model(&integrationModel.HubFlow{}).Where("id = ?", flowID).
		Updates(map[string]any{"pending_removals": pending, "approved_removals": 0, "approved_until": nil}).Error
}

// putChanged saves tasks for the changes whose content is new. Most are not,
// and put would lock each of those rows.
func (q *Queue) putChanged(tx *gorm.DB, flow Flow, changes []preparedChange) error {
	var tasks []integrationModel.HubTask
	if err := tx.Select("key_hash", "payload_hash").Where("flow = ?", flow.Name).Find(&tasks).Error; err != nil {
		return err
	}
	hashes := make(map[string]string, len(tasks))
	for _, task := range tasks {
		hashes[task.KeyHash] = task.PayloadHash
	}
	for _, change := range changes {
		if hashes[integrationModel.HubKeyHash(flow.Name, change.BizKey)] == change.hash {
			continue
		}
		if _, err := q.put(tx, flow, change); err != nil {
			return err
		}
	}
	return nil
}

// saveStates brings the list of source objects up to date.
func (q *Queue) saveStates(tx *gorm.DB, flow Flow, known []integrationModel.HubSourceItem, changes []preparedChange, states map[string]SourceState) error {
	now := q.now()
	missingSince := func(state SourceState) *time.Time {
		if state == SourceMissing {
			return &now
		}
		return nil
	}
	isKnown := make(map[string]bool, len(known))
	changed := map[SourceState][]uint{}
	for _, item := range known {
		isKnown[item.BizKey] = true
		if state, mentioned := states[item.BizKey]; mentioned && string(state) != item.State {
			changed[state] = append(changed[state], item.ID)
		}
	}
	for state, ids := range changed {
		for ; len(ids) > 0; ids = ids[min(snapshotBatch, len(ids)):] {
			err := tx.Model(&integrationModel.HubSourceItem{}).Where("id IN ?", ids[:min(snapshotBatch, len(ids))]).
				Updates(map[string]any{"state": string(state), "missing_since": missingSince(state)}).Error
			if err != nil {
				return err
			}
		}
	}
	var added []integrationModel.HubSourceItem
	for _, change := range changes {
		if state := states[change.BizKey]; !isKnown[change.BizKey] {
			added = append(added, integrationModel.HubSourceItem{
				KeyHash: integrationModel.HubKeyHash(flow.Name, change.BizKey), Flow: flow.Name, BizKey: change.BizKey,
				State: string(state), MissingSince: missingSince(state),
			})
		}
	}
	if len(added) == 0 {
		return nil
	}
	return tx.CreateInBatches(added, snapshotBatch).Error
}

// ApproveRemovals lets the next snapshot switch off up to count objects, within
// an hour, and polls right away. count must be the number the operator was
// shown.
func ApproveRemovals(db *gorm.DB, flows []Flow, name string, count int, operatorID uint, now time.Time) error {
	flow, err := flowByName(flows, name)
	if err != nil {
		return err
	}
	now = storedTime(now)
	return db.Transaction(func(tx *gorm.DB) error {
		row, err := ensureFlow(tx, flow)
		if err != nil {
			return err
		}
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&row, row.ID).Error; err != nil {
			return err
		}
		switch {
		case !row.Enabled:
			return flowIsOff(flow)
		case row.PendingRemovals == 0:
			return fmt.Errorf("%w：流程“%s”没有等待确认的停用", ErrInvalidFlow, flow.Title)
		case row.PendingRemovals != count:
			return fmt.Errorf("%w：待确认数量已变成 %d，请刷新后重新核对", ErrInvalidFlow, row.PendingRemovals)
		}
		return tx.Model(&integrationModel.HubFlow{}).Where("id = ?", row.ID).Updates(map[string]any{
			"approved_removals": count,
			"approved_until":    now.Add(approvalTime),
			"approved_by":       operatorID,
			"next_poll_at":      now,
			"hold_until":        nil,
			"hold_reason":       "",
		}).Error
	})
}
