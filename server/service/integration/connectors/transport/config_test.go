package transport

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestParseOptionsKingdeeDefaults(t *testing.T) {
	options, err := ParseOptions("kingdee", "{}")
	require.NoError(t, err)
	require.Equal(t, "XSDD01_SYS", options.SalesOrderBillType)
	require.Equal(t, 2052, options.LCID)
	require.Equal(t, 0.0, options.EffectiveTaxRate())
}

func TestParseOptionsKingdeeSalesFields(t *testing.T) {
	options, err := ParseOptions("kingdee", `{"externalOrderNoField":"F_ABC_LxOrderNo","taxRate":13,"salerNumber":"S01","saleDeptNumber":"D01","useOrgNumber":"100","salesOrderBillType":"XSDD02"}`)
	require.NoError(t, err)
	require.Equal(t, "F_ABC_LxOrderNo", options.ExternalOrderNoField)
	require.Equal(t, 13.0, options.EffectiveTaxRate())
	require.Equal(t, "S01", options.SalerNumber)
	require.Equal(t, "D01", options.SaleDeptNumber)
	require.Equal(t, "100", options.UseOrgNumber)
	require.Equal(t, "XSDD02", options.SalesOrderBillType)
}

func TestParseOptionsRejectsUnsafeFieldKey(t *testing.T) {
	for _, field := range []string{`F_X' OR '1'='1`, "FBillNo;", "Name"} {
		_, err := ParseOptions("kingdee", `{"externalOrderNoField":"`+field+`"}`)
		require.Error(t, err, field)
		require.Contains(t, err.Error(), "externalOrderNoField")
	}
}

func TestParseOptionsRejectsTaxRateOutOfRange(t *testing.T) {
	for _, raw := range []string{`{"taxRate":-1}`, `{"taxRate":101}`} {
		_, err := ParseOptions("kingdee", raw)
		require.Error(t, err, raw)
	}
}

func TestParseOptionsLingxingLookback(t *testing.T) {
	options, err := ParseOptions("lingxing", "{}")
	require.NoError(t, err)
	require.Equal(t, 24, options.InitialLookbackHours)

	options, err = ParseOptions("lingxing", `{"initialLookbackHours":48}`)
	require.NoError(t, err)
	require.Equal(t, 48, options.InitialLookbackHours)

	options, err = ParseOptions("lingxing", `{"initialLookbackHours":0}`)
	require.NoError(t, err)
	require.Equal(t, 24, options.InitialLookbackHours)

	_, err = ParseOptions("lingxing", `{"initialLookbackHours":721}`)
	require.Error(t, err)
}

func TestParseOptionsRejectsCrossSystemFields(t *testing.T) {
	_, err := ParseOptions("lingxing", `{"externalOrderNoField":"F_X"}`)
	require.Error(t, err)
	_, err = ParseOptions("kingdee", `{"initialLookbackHours":5}`)
	require.Error(t, err)
	_, err = ParseOptions("lingxing", `{"authMode":"app"}`)
	require.Error(t, err)
}

func TestDailyCallLimitOption(t *testing.T) {
	options, err := ParseOptions("kingdee", `{}`)
	require.NoError(t, err)
	require.Equal(t, 100000, options.EffectiveDailyCallLimit())
	options, err = ParseOptions("kingdee", `{"dailyCallLimit":500}`)
	require.NoError(t, err)
	require.Equal(t, 500, options.EffectiveDailyCallLimit())
	_, err = ParseOptions("kingdee", `{"dailyCallLimit":-1}`)
	require.EqualError(t, err, "dailyCallLimit must not be negative")
	_, err = ParseOptions("lingxing", `{"dailyCallLimit":500}`)
	require.Error(t, err)
}

func TestParseOptionsBeisen(t *testing.T) {
	options, err := ParseOptions("beisen", `{"rootOrgId":900100000}`)
	require.NoError(t, err)
	require.EqualValues(t, 900100000, options.RootOrgID)
	require.Equal(t, []int{0, 2}, options.EmployTypes)
	options, err = ParseOptions("beisen", `{"rootOrgId":1,"employTypes":[1]}`)
	require.NoError(t, err)
	require.Equal(t, []int{1}, options.EmployTypes)
	for raw, message := range map[string]string{
		``:                                    "rootOrgId must be a positive number",
		`{}`:                                  "rootOrgId must be a positive number",
		`{"rootOrgId":-1}`:                    "rootOrgId must be a positive number",
		`{"rootOrgId":1,"employTypes":[-1]}`:  "employTypes must be different numbers of 0 or more",
		`{"rootOrgId":1,"employTypes":[2,2]}`: "employTypes must be different numbers of 0 or more",
	} {
		_, err := ParseOptions("beisen", raw)
		require.EqualError(t, err, message, raw)
	}
	for system, raw := range map[string]string{"kingdee": `{"rootOrgId":1}`, "lingxing": `{"employTypes":[0]}`, "beisen": `{"rootOrgId":1,"taxRate":1}`} {
		_, err := ParseOptions(system, raw)
		require.Error(t, err, system)
	}
}

func TestParseOptionsBeisenIDField(t *testing.T) {
	options, err := ParseOptions("kingdee", `{"beisenIdField":"F_ABC_BeisenId"}`)
	require.NoError(t, err)
	require.Equal(t, "F_ABC_BeisenId", options.BeisenIDField)
	for _, bad := range []string{"abc", "F;", "F_X.FNumber"} {
		_, err := ParseOptions("kingdee", `{"beisenIdField":"`+bad+`"}`)
		require.EqualError(t, err, "beisenIdField must start with F and contain only letters, digits and underscores", bad)
	}
	for _, system := range []string{"lingxing", "beisen"} {
		_, err := ParseOptions(system, `{"rootOrgId":1,"beisenIdField":"F_ABC"}`)
		require.Error(t, err, system)
	}
	_, err = ParseOptions("lingxing", `{"beisenIdField":"F_ABC"}`)
	require.Error(t, err)
}

func TestParseOptionsApprovalNoField(t *testing.T) {
	options, err := ParseOptions("kingdee", `{"approvalNoField":"F_ABC_FeishuNo"}`)
	require.NoError(t, err)
	require.Equal(t, "F_ABC_FeishuNo", options.ApprovalNoField)
	for _, bad := range []string{"x", "F-1", "F_X.FNumber"} {
		_, err := ParseOptions("kingdee", `{"approvalNoField":"`+bad+`"}`)
		require.EqualError(t, err, "approvalNoField must start with F and contain only letters, digits and underscores", bad)
	}
	for system, rest := range map[string]string{"lingxing": "", "beisen": `"rootOrgId":1,`, "feishu": ""} {
		_, err := ParseOptions(system, `{`+rest+`"approvalNoField":"F_ABC"}`)
		require.EqualError(t, err, "extraConfigJson contains invalid or unsupported options", system)
	}
}

func TestParseOptionsFeishu(t *testing.T) {
	for _, raw := range []string{"", "{}"} {
		_, err := ParseOptions("feishu", raw)
		require.NoError(t, err)
	}
	for _, raw := range []string{`{"lcid":1}`, `{"rootOrgId":1}`} {
		_, err := ParseOptions("feishu", raw)
		require.EqualError(t, err, "extraConfigJson contains invalid or unsupported options", raw)
	}
}
