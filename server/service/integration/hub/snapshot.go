package hub

import (
	"encoding/json"
	"fmt"
	"slices"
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

// HeldItem is one removal that waits for a person.
type HeldItem struct {
	BizKey string      `json:"bizKey"`
	State  SourceState `json:"state"`
}

// shownHeldItems is how many of them the overview lists.
const shownHeldItems = 20

// Beisen returns a new client of the default connection for every poll: the
// scrolling queries of two flows must not share a session.
func (p *PollRun) Beisen() (*beisen.HTTPClient, error) {
	client, _, err := integration.NewBeisenClient(p.queue.db, 0)
	if err != nil {
		return nil, transport.WithClass(transport.ClassConnection, err)
	}
	return client, nil
}

// Known returns the business keys that had one of these states in the last
// accepted snapshot, or were active when none is given.
func (p *PollRun) Known(states ...SourceState) ([]string, error) {
	if len(states) == 0 {
		states = []SourceState{SourceActive}
	}
	var keys []string
	err := p.queue.db.Model(&integrationModel.HubSourceItem{}).
		Where("flow = ? AND state IN ?", p.flow.Name, states).Order("id").Pluck("biz_key", &keys).Error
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
		if !row.Enabled {
			return nil // switched off during the poll; it polls again when it is back
		}
		var known []integrationModel.HubSourceItem
		if err := tx.Where("flow = ?", flow.Name).Find(&known).Error; err != nil {
			return err
		}
		removals, active := newRemovals(known, states)
		if tooMany(len(removals), active) && !approved(row, removals, q.now()) {
			return saveRemovals(tx, row.ID, removals)
		}
		if err := q.putChanged(tx, flow, changes); err != nil {
			return err
		}
		if err := q.saveStates(tx, flow, known, changes, states); err != nil {
			return err
		}
		return saveRemovals(tx, row.ID, nil)
	})
}

// newRemovals compares a snapshot with the last accepted one. An object that
// was missing and is now inactive counts again: only then is it switched off.
func newRemovals(known []integrationModel.HubSourceItem, states map[string]SourceState) (removals []HeldItem, active int) {
	for _, item := range known {
		before := SourceState(item.State)
		if before == SourceActive {
			active++
		}
		state, mentioned := states[item.BizKey]
		if !mentioned || state == before || state == SourceActive || before == SourceInactive {
			continue
		}
		removals = append(removals, HeldItem{BizKey: item.BizKey, State: state})
	}
	return removals, active
}

func tooMany(removals, active int) bool {
	return removals > freeRemovals && removals*100 > active*freeRemovalPercent
}

// approved tells whether the operator has confirmed all these removals. Others,
// even fewer ones, need a new confirmation.
func approved(row integrationModel.HubFlow, removals []HeldItem, now time.Time) bool {
	if row.ApprovedUntil == nil || !row.ApprovedUntil.After(now) {
		return false
	}
	held := heldItems(row)
	return !slices.ContainsFunc(removals, func(item HeldItem) bool { return !slices.Contains(held, item) })
}

// heldItems returns the objects of the snapshot that waits for a person.
func heldItems(row integrationModel.HubFlow) []HeldItem {
	items := []HeldItem{}
	if row.PendingItems != "" {
		// An unreadable list covers nothing, so nothing is approved by it.
		_ = json.Unmarshal([]byte(row.PendingItems), &items)
	}
	return items
}

// removalUpdates records the removals that wait for a person. It always ends
// the approval: that one covers a single snapshot, whether it was enough or
// not.
func removalUpdates(removals []HeldItem) map[string]any {
	list := ""
	if len(removals) > 0 {
		encoded, _ := json.Marshal(removals) // two strings always encode
		list = string(encoded)
	}
	return map[string]any{"pending_removals": len(removals), "pending_items": list, "approved_until": nil}
}

func saveRemovals(tx *gorm.DB, flowID uint, removals []HeldItem) error {
	return tx.Model(&integrationModel.HubFlow{}).Where("id = ?", flowID).Updates(removalUpdates(removals)).Error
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

// ApproveRemovals lets the next snapshot remove the objects that are held now,
// within an hour, and polls right away. count must be the number the operator
// was shown.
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
			"approved_until": now.Add(approvalTime),
			"approved_by":    operatorID,
			"next_poll_at":   now,
			"hold_until":     nil,
			"hold_reason":    "",
		}).Error
	})
}
