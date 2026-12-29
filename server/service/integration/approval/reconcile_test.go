package approval

import (
	"context"
	"testing"
	"time"

	integrationModel "github.com/flipped-aurora/gin-vue-admin/server/model/integration"
	"github.com/flipped-aurora/gin-vue-admin/server/service/integration/reconcile"
	"github.com/stretchr/testify/require"
)

func (f *flowFixture) compare() reconcile.Result {
	f.t.Helper()
	require.NoError(f.t, f.db.Model(&integrationModel.HubFlow{}).Where("1 = 1").Updates(map[string]any{"last_poll_at": f.now, "last_poll_status": integrationModel.HubPollSuccess}).Error)
	result, err := Checks()[0].Run(context.Background(), &reconcile.Sources{DB: f.db, Now: f.now})
	require.NoError(f.t, err)
	return result
}

func TestReconcileApprovals(t *testing.T) {
	f := newPollFixture(t)
	f.round()
	require.Equal(t, integrationModel.HubStatusSuccess, f.task("I1").Status)
	result := f.compare()
	require.Equal(t, 1, result.Compared, "payments have their own check")
	require.Empty(t, result.Differences)

	// Approved since, but not picked up.
	f.addExpense("A-1", "LOST", f.now.Add(-3*time.Hour))
	f.addExpense("A-1", "NEW", f.now.Add(-time.Hour))
	f.addExpense("A-1", "EARLY", flowStart.Add(-time.Hour))
	result = f.compare()
	require.Equal(t, []reconcile.Difference{{BizKey: "S-LOST_LOST", Kind: reconcile.NotHandled, Detail: "飞书已通过，平台没有处理这张审批"}}, result.Differences)

	// A task that still waits for a person is on the task page.
	f.edit("LOST", func(q *request) { q.unlisted = true })
	require.NoError(t, f.db.Model(&integrationModel.HubTask{}).Where("biz_key = ?", "S-I1_I1").Update("status", integrationModel.HubStatusManual).Error)
	form := documentFlows[0].documentForm().ID
	documents := f.books.documents[form]
	f.books.change(func() { f.books.documents[form] = nil })
	require.Empty(t, f.compare().Differences)
	require.NoError(t, f.db.Model(&integrationModel.HubTask{}).Where("biz_key = ?", "S-I1_I1").Update("status", integrationModel.HubStatusSuccess).Error)
	result = f.compare()
	require.Len(t, result.Differences, 1)
	require.Equal(t, reconcile.TargetMissing, result.Differences[0].Kind)
	require.Contains(t, result.Differences[0].Detail, documents[0].number)

	second := documents[0]
	second.id, second.number = "9", "NO9"
	f.books.change(func() { f.books.documents[form] = []document{documents[0], second} })
	require.Equal(t, reconcile.TargetRepeated, f.compare().Differences[0].Kind)

	// A success without a document: withdrawn before there was one.
	require.NoError(t, f.db.Where("1 = 1").Delete(&integrationModel.HubDocLink{}).Error)
	require.Empty(t, f.compare().Differences)
	require.NotContains(t, f.books.services[len(f.books.services)-1], "Save")
}

func TestReconcileNeedsFeishu(t *testing.T) {
	f := newPollFixture(t)
	f.round()
	f.compare()
	f.feishu.fail["A-1"] = `{"code":99991400,"msg":"limited"}`
	_, err := Checks()[0].Run(context.Background(), &reconcile.Sources{DB: f.db, Now: f.now})
	require.Error(t, err)
}
