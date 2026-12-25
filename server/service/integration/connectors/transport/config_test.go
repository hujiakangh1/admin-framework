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
