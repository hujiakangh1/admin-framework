package reconcile

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	integrationModel "github.com/flipped-aurora/gin-vue-admin/server/model/integration"
	integrationReq "github.com/flipped-aurora/gin-vue-admin/server/model/integration/request"
	integration "github.com/flipped-aurora/gin-vue-admin/server/service/integration"
	"github.com/stretchr/testify/require"
)

func TestCompareOrders(t *testing.T) {
	db := newDB(t)
	var asked []string // the periods asked for at Lingxing
	lingxing := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.Contains(r.URL.Path, "auth-server") {
			fmt.Fprint(w, `{"code":"200","msg":"OK","data":{"access_token":"t1","refresh_token":"r1","expires_in":7199}}`)
			return
		}
		if !strings.HasSuffix(r.URL.Path, "/orders") {
			t.Errorf("unexpected call %s", r.URL.Path)
		}
		var body map[string]any
		_ = json.NewDecoder(r.Body).Decode(&body)
		asked = append(asked, fmt.Sprint(body["start_date"], " - ", body["end_date"]))
		fmt.Fprint(w, `{"code":0,"data":[
			{"amazon_order_id":"O1","gmt_modified":"2026-12-28 10:00:00"},{"amazon_order_id":"O9","gmt_modified":"2026-12-28 11:00:00"},
			{"amazon_order_id":"FAILED","gmt_modified":"2026-12-28 11:00:00"},{"amazon_order_id":"MCF","is_mcf_order":1,"gmt_modified":"2026-12-28 11:00:00"}]}`)
	}))
	t.Cleanup(lingxing.Close)
	kingdee := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.Contains(r.URL.Path, "LoginByAppSecret"):
			http.SetCookie(w, &http.Cookie{Name: "kdservice-sessionid", Value: "s"})
			fmt.Fprint(w, `{"LoginResultType":1}`)
		case strings.Contains(r.URL.Path, "ExecuteBillQuery"):
			var body struct{ Data struct{ StartRow int } }
			_ = json.NewDecoder(r.Body).Decode(&body)
			if body.Data.StartRow > 0 {
				fmt.Fprint(w, `[]`)
				return
			}
			fmt.Fprint(w, `[["1","SO1","O1"],["3","SO3","O3"],["4","SO4","O3"]]`)
		default:
			t.Errorf("unexpected call %s", r.URL.Path)
		}
	}))
	t.Cleanup(kingdee.Close)
	configs, err := integration.NewRuntimeConfigService(db)
	require.NoError(t, err)
	for _, req := range []integrationReq.SaveConfigReq{
		{SystemType: integrationModel.SystemTypeLingxing, BaseURL: lingxing.URL, AppKey: "ak_test12345678x", AppSecret: "s", ExtraConfigJSON: "{}"},
		{SystemType: integrationModel.SystemTypeKingdee, BaseURL: kingdee.URL, AccountID: "db", Username: "u", AppKey: "a", AppSecret: "s", ExtraConfigJSON: `{"externalOrderNoField":"F_NO"}`},
	} {
		req.Name, req.IsActive, req.IsDefault = req.SystemType, true, true
		_, err = configs.SaveConfig(req)
		require.NoError(t, err)
	}
	record := func(number, status string, createdAt time.Time) {
		row := integrationModel.KingdeeLingxingRecord{SyncType: orderSync, SourceBizNo: number, TargetBizNo: "SO-" + number, IdempotencyKey: number, Status: status}
		row.CreatedAt, row.UpdatedAt = createdAt, createdAt
		require.NoError(t, db.Create(&row).Error)
	}
	check := OrderCheck()
	active, err := check.Active(db)
	require.NoError(t, err)
	require.False(t, active)
	require.NoError(t, db.Create(&integrationModel.KingdeeLingxingSchedule{ScheduleType: orderSync, IntervalMinutes: 10, Enabled: true}).Error)
	active, err = check.Active(db)
	require.NoError(t, err)
	require.True(t, active)

	run := func() Result {
		t.Helper()
		result, err := check.Run(context.Background(), &Sources{DB: db, Now: start})
		require.NoError(t, err)
		return result
	}
	require.Empty(t, run().Differences, "nothing was synced yet")
	require.Empty(t, asked)

	first := start.Add(-30 * time.Hour)
	record("O1", integrationModel.SyncStatusSuccess, first)
	record("O2", integrationModel.SyncStatusSuccess, start.Add(-20*time.Hour))
	record("O3", integrationModel.SyncStatusSuccess, start.Add(-20*time.Hour))
	record("FAILED", integrationModel.SyncStatusFailed, start.Add(-20*time.Hour))
	cursor := start.Add(-10 * time.Hour)
	require.NoError(t, db.Create(&integrationModel.KingdeeLingxingCursor{SyncType: orderSync, ProfileID: integration.DefaultProfileID, CursorTime: &cursor}).Error)
	result := run()
	require.Equal(t, 4, result.Compared)
	require.Equal(t, []Difference{
		{"O2", TargetMissing, "平台生成过金蝶单据 SO-O2，现在查不到带这个来源单号的单据"},
		{"O3", TargetRepeated, "金蝶有 2 张单据带同一个来源单号：SO3、SO4"},
		{"O9", NotHandled, "领星已发货，同步中心没有这个订单的记录"},
	}, result.Differences)
	// From the first record to the cursor, in Beijing time.
	require.Equal(t, "2026-12-28 02:00:00", asked[0][:19])
	require.Equal(t, "2026-12-28 22:00:00", asked[len(asked)-1][22:])
}
