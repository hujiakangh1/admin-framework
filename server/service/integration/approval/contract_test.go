package approval

import (
	"context"
	"encoding/json"
	"fmt"
	"testing"

	integrationModel "github.com/flipped-aurora/gin-vue-admin/server/model/integration"
	"github.com/flipped-aurora/gin-vue-admin/server/service/integration/connectors/feishu"
	"github.com/flipped-aurora/gin-vue-admin/server/service/integration/connectors/kingdee"
	"github.com/stretchr/testify/require"
)

const (
	orderDocument = "SAL_SaleOrder"
	creditCode    = "91310000MA1FL00000"
)

// contract is the contract preset with every field filled in.
func contract(t *testing.T) Config {
	t.Helper()
	_, config := preset(t, PurposeContract)
	config.DetailWidget, config.TotalWidget = "c4", "c2"
	config.WidgetNames = map[string]string{"c1": "客户", "c2": "合同金额", "c3": "交货日期", "c4": "产品明细", "c5": "产品", "c6": "数量", "c7": "单价", "c8": "税率"}
	for key, value := range map[string]string{"FSaleOrgId.FNumber": "100", "FCustId.FNumber": "c1"} {
		config.Fields[config.index(t, key, false)].Value = value
	}
	config.set(t, "FMaterialId.FNumber", SourceWidget, "c5")
	config.set(t, "FQty", SourceWidget, "c6")
	config.set(t, "FTaxPrice", SourceWidget, "c7")
	config.set(t, "FEntryTaxRate", SourceWidget, "c8")
	config.set(t, "FDeliveryDate", SourceWidget, "c3")
	config.set(t, "FSettleOrgIds.FNumber", SourceFixed, "100")
	require.Empty(t, config.Missing())
	return config
}

func product(material, quantity, price, rate string) string {
	return fmt.Sprintf(`[{"id":"c5","type":"input","value":%q},{"id":"c6","type":"number","value":%s},{"id":"c7","type":"amount","value":%s%s},{"id":"c8","type":"radioV2","value":%q}]`, material, quantity, price, cny, rate)
}

func contractWidgets(total string, rows ...string) []string {
	list := ""
	for i, row := range rows {
		if i > 0 {
			list += ","
		}
		list += row
	}
	return []string{
		`{"id":"c1","name":"客户","type":"input","value":"` + creditCode + `"}`,
		`{"id":"c2","name":"合同金额","type":"amount","value":` + total + cny + `}`,
		`{"id":"c3","name":"交货日期","type":"date","value":"2027-01-15T00:00:00+08:00"}`,
		`{"id":"c4","name":"产品明细","type":"fieldList","value":[` + list + `]}`,
	}
}

func convertContract(t *testing.T, config Config, in feishu.Instance) Result {
	t.Helper()
	require.NoError(t, config.Validate())
	base := newBase()
	base.codes[creditCode], base.codes["M001"], base.codes["M002"] = "C01", "M001", "M002"
	result, err := Convert(context.Background(), config, in, base)
	require.NoError(t, err)
	return result
}

func TestConvertContract(t *testing.T) {
	result := convertContract(t, contract(t), instance(t, contractWidgets("2260.50", product("M001", "2.5", "904.2", "13%"), product("M002", "1", "0", "6"))...))
	require.Empty(t, result.Problems)
	got, err := json.Marshal(result.Model)
	require.NoError(t, err)
	require.JSONEq(t, `{
		"FBillTypeID":{"FNUMBER":"XSDD01_SYS"},"FDate":"2026-12-25","FSaleOrgId":{"FNumber":"100"},"FCustId":{"FNumber":"C01"},
		"FSaleOrderFinance":{"FSettleCurrId":{"FNumber":"PRE001"},"FIsIncludedTax":true},
		"FSaleOrderEntry":[
			{"FMaterialId":{"FNumber":"M001"},"FQty":2.5,"FTaxPrice":904.2,"FEntryTaxRate":13,"FDeliveryDate":"2027-01-15","FSettleOrgIds":{"FNumber":"100"}},
			{"FMaterialId":{"FNumber":"M002"},"FQty":1,"FTaxPrice":0,"FEntryTaxRate":6,"FDeliveryDate":"2027-01-15","FSettleOrgIds":{"FNumber":"100"}}
		]}`, string(got))
}

func TestContractTotal(t *testing.T) {
	for name, test := range map[string]struct {
		total string
		rows  []string
		want  []string
	}{
		"equal":              {"100", []string{product("M001", "3", "33.333333", "13")}, nil},
		"one cent more":      {"100.01", []string{product("M001", "1", "100", "13")}, nil},
		"one cent less":      {"99.99", []string{product("M001", "1", "100", "13")}, nil},
		"two cents more":     {"100.02", []string{product("M001", "1", "100", "13")}, []string{CodeTotalMismatch}},
		"two cents less":     {"99.98", []string{product("M001", "1", "100", "13")}, []string{CodeTotalMismatch}},
		"price before tax":   {"113", []string{product("M001", "1", "100", "13")}, []string{CodeTotalMismatch}},
		"a row is missing":   {"300", []string{product("M001", "1", "100", "13")}, []string{CodeTotalMismatch}},
		"no quantity":        {"0", []string{product("M001", "0", "100", "13")}, []string{CodeValueInvalid}},
		"negative quantity":  {"-100", []string{product("M001", "-1", "100", "13")}, []string{CodeValueInvalid}},
		"negative price":     {"-100", []string{product("M001", "1", "-100", "13")}, []string{CodeValueInvalid}},
		"rate as a fraction": {"100", []string{product("M001", "1", "100", "0.13")}, []string{CodeValueInvalid}},
		"rate in words":      {"100", []string{product("M001", "1", "100", "免税")}, []string{CodeValueInvalid}},
		"no tax":             {"100", []string{product("M001", "1", "100", "0%")}, nil},
		"huge":               {"100", []string{product("M001", "900000000000000", "900000000000000", "13")}, []string{CodeValueInvalid}},
	} {
		t.Run(name, func(t *testing.T) {
			result := convertContract(t, contract(t), instance(t, contractWidgets(test.total, test.rows...)...))
			require.Equal(t, test.want, problemCodes(result.Problems))
			if test.want != nil {
				require.Nil(t, result.Model)
			}
		})
	}
}

func TestContractRefusals(t *testing.T) {
	rows := product("M001", "1", "100", "13")
	in := instance(t, contractWidgets("100", rows)...)
	t.Run("another currency", func(t *testing.T) {
		usd := `[{"id":"c5","type":"input","value":"M001"},{"id":"c6","type":"number","value":1},{"id":"c7","type":"amount","value":100,"ext":{"currency":"USD"}},{"id":"c8","type":"radioV2","value":"13"}]`
		result := convertContract(t, contract(t), instance(t, contractWidgets("100", usd)...))
		require.Equal(t, []string{CodeCurrency}, problemCodes(result.Problems))
	})
	t.Run("an empty price that is not required", func(t *testing.T) {
		config := contract(t)
		config.Fields[config.index(t, "FTaxPrice", true)].Required = false
		empty := `[{"id":"c5","type":"input","value":"M001"},{"id":"c6","type":"number","value":1},{"id":"c8","type":"radioV2","value":"13"}]`
		result := convertContract(t, config, instance(t, contractWidgets("100", rows, empty)...))
		require.Equal(t, []string{CodeValueMissing}, problemCodes(result.Problems))
	})
	t.Run("the price of the main form", func(t *testing.T) {
		config := contract(t)
		config.set(t, "FTaxPrice", SourceWidget, "c2")
		require.Equal(t, []string{CodeAmountRepeated}, problemCodes(convertContract(t, config, in).Problems))
	})
	t.Run("no total to check", func(t *testing.T) {
		config := contract(t)
		config.TotalWidget = ""
		require.Equal(t, []string{titleTotal}, config.Missing())
		require.Equal(t, []string{CodeNotConfigured}, problemCodes(convertContract(t, config, in).Problems))
	})
	t.Run("a fixed rate", func(t *testing.T) {
		config := contract(t)
		config.set(t, "FEntryTaxRate", SourceFixed, "13%")
		result := convertContract(t, config, in)
		require.Empty(t, result.Problems)
		require.Equal(t, json.Number("13"), result.Model["FSaleOrderEntry"].([]map[string]any)[0]["FEntryTaxRate"])
	})
}

func TestContractConfig(t *testing.T) {
	for name, test := range map[string]struct {
		change func(c *Config)
		want   string
	}{
		"rate as a fraction":     {func(c *Config) { c.set(t, "FEntryTaxRate", SourceFixed, "0.13") }, "百分数"},
		"group without a field":  {func(c *Config) { c.Fields[c.index(t, "FNote", false)].Key = groupKey }, groupKey},
		"group in the entry":     {func(c *Config) { c.Fields[c.index(t, "FEntryNote", true)].Key = groupKey + ".FNote" }, groupKey},
		"same field of a group":  {func(c *Config) { c.Fields[c.index(t, "FNote", false)].Key = groupKey + ".FIsIncludedTax" }, "重复"},
		"price without quantity": {func(c *Config) { c.Fields[c.index(t, "FQty", true)].Kind = KindAmount }, "数量和含税单价"},
		"price in the header":    {func(c *Config) { c.Fields[c.index(t, "FTaxPrice", true)].Entry = false }, "明细"},
	} {
		t.Run(name, func(t *testing.T) {
			config := contract(t)
			test.change(&config)
			require.ErrorContains(t, config.Validate(), test.want)
		})
	}
	_, unpriced := preset(t, PurposeExpense)
	form := Form{Config: unpriced}
	form.Purpose, form.ApprovalCode = PurposeContract, "C-1"
	_, err := SaveForm(testDB(t), form, 1)
	require.ErrorContains(t, err, "数量和含税单价")
}

func TestCustomerAndMaterialByCode(t *testing.T) {
	db := testDB(t)
	addMapping(t, db, "customer", "甲公司", "C09", true)
	// The queried columns are ID, number, matched field, forbidden, audited.
	target := &fakeKingdee{rows: map[string][][]any{
		"BD_Customer": {named("C01", creditCode, "A", "C"), named("C01", creditCode, "A", "C"), named("C02", creditCode, "B", "C")},
		"BD_MATERIAL": {named("M001", "M001", "A", "C")},
	}}
	code, problem := lookUp(t, db, target, KindCustomer, "甲公司")
	require.Nil(t, problem)
	require.Equal(t, "C09", code)
	require.Empty(t, target.queries)

	code, problem = lookUp(t, db, target, KindCustomer, "91310000ma1fl00000")
	require.Nil(t, problem)
	require.Equal(t, "C01", code)
	require.Equal(t, creditCodeField+" = "+kingdee.Quote(creditCode), target.queries[0].FilterString)

	code, problem = lookUp(t, db, target, KindMaterial, "M001")
	require.Nil(t, problem)
	require.Equal(t, "M001", code)
	require.Equal(t, "FNumber = "+kingdee.Quote("M001"), target.queries[1].FilterString)

	_, problem = lookUp(t, db, target, KindCustomer, "乙公司")
	require.Equal(t, CodeMappingMissing, problem.Code)
	require.Contains(t, problem.Message, "类型 客户，来源系统 飞书，来源编码 乙公司")

	target.rows["BD_Customer"] = append(target.rows["BD_Customer"], named("C03", creditCode, "A", "C"))
	_, problem = lookUp(t, db, target, KindCustomer, creditCode)
	require.Equal(t, CodeTargetRepeated, problem.Code)
}

func TestCreateContract(t *testing.T) {
	f := newFlowFixture(t)
	f.books.change(func() {
		f.books.rows["BD_Customer"] = `[["1","C01","` + creditCode + `","A","C"]]`
	})
	f.addForm(PurposeContract, "C-1", "销售合同", contract(t))
	f.addRequest(&request{form: "C-1", code: "I9", serial: "S-I9", ended: flowStart.AddDate(0, 0, 1), widgets: contractWidgets("200", product("M001", "2", "100", "13%"))})
	f.enqueue(2, task{ApprovalCode: "C-1", InstanceCode: "I9"}, 1)
	f.round()
	waiting := f.task("I9")
	require.Equal(t, integrationModel.HubStatusManual, waiting.Status, "the material is not in Kingdee")
	require.Equal(t, CodeMappingMissing, waiting.LastErrorCode)
	require.Empty(t, f.documents(orderDocument))

	f.books.change(func() { f.books.rows["BD_MATERIAL"] = `[["1","M001","M001","A","C"]]` })
	f.retry(waiting.ID)
	f.round()
	saved := f.requireSucceeded(f.task("I9"), orderDocument)
	require.Equal(t, false, f.books.saves[0]["IsAutoSubmitAndAudit"])
	f.requireSameAsTrial(saved, "C-1", "I9", "FSaleOrderEntry")
}
