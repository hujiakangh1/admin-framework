package integration

import (
	"context"
	"testing"
	"time"

	integrationModel "github.com/flipped-aurora/gin-vue-admin/server/model/integration"
	"github.com/stretchr/testify/require"
)

func TestRetryServiceCountsMaterialRecords(t *testing.T) {
	db := newIntegrationTestDB(t)
	migrateIntegrationModels(t, db)
	stateSvc := NewKingdeeLingxingStateService(db)
	now := time.Date(2026, 8, 19, 10, 0, 0, 0, time.UTC)
	record, _, err := stateSvc.GetOrCreateRecord(GetOrCreateRecordInput{SyncType: integrationModel.SyncTypeMaterialKingdeeToLingxing, SourceSystem: integrationModel.SystemTypeKingdee, SourceBizNo: "MAT-RETRY", TargetSystem: integrationModel.SystemTypeLingxing, TargetBizType: integrationModel.TargetBizTypeProductSKU})
	require.NoError(t, err)
	require.NoError(t, stateSvc.MarkRecordFailed(record.ID, integrationModel.ErrorCodeNetworkError, "timeout", "{}", now.Add(-10*time.Minute)))

	svc := NewKingdeeLingxingRetryService(stateSvc, nil, nil, nil)
	summary, err := svc.RunRetrySync(context.Background(), now)
	require.NoError(t, err)
	require.Equal(t, 1, summary.DueCount)
	require.Equal(t, 1, summary.MaterialCount)
}
