package approval

import (
	"context"
	"strings"
	"testing"
	"time"

	integrationModel "github.com/flipped-aurora/gin-vue-admin/server/model/integration"
	"github.com/flipped-aurora/gin-vue-admin/server/service/integration/connectors/feishu"
	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func testDB(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(&integrationModel.HubApprovalForm{}, &integrationModel.KingdeeLingxingMapping{}))
	return db
}

// preset returns the built-in document of a purpose and its configuration.
func preset(t *testing.T, purpose string) (Document, Config) {
	t.Helper()
	for _, document := range Documents() {
		if document.Purpose == purpose {
			return document, Config{EntryKey: document.EntryKey, Fields: document.Fields}
		}
	}
	t.Fatalf("no document for %s", purpose)
	return Document{}, Config{}
}

// index finds a header field, or an entry field when entry is set.
func (c Config) index(t *testing.T, key string, entry bool) int {
	t.Helper()
	for i, field := range c.Fields {
		if field.Key == key && field.Entry == entry {
			return i
		}
	}
	t.Fatalf("no field %s", key)
	return -1
}

func TestDocumentsAreValid(t *testing.T) {
	documents := Documents()
	require.Len(t, documents, 3)
	require.Equal(t, []string{"expense", "ER_ExpReimbursement", "FEntity"}, []string{documents[0].Purpose, documents[0].Form, documents[0].EntryKey})
	require.Equal(t, []string{"payment", "CN_PAYAPPLY", "FPAYAPPLYENTRY"}, []string{documents[1].Purpose, documents[1].Form, documents[1].EntryKey})
	require.Equal(t, []string{"contract", "SAL_SaleOrder", "FSaleOrderEntry"}, []string{documents[2].Purpose, documents[2].Form, documents[2].EntryKey})
	for _, document := range documents {
		require.NoError(t, Config{EntryKey: document.EntryKey, Fields: document.Fields}.Validate())
	}
	describe := func(fields []Field) []string {
		var lines []string
		for _, f := range fields {
			line := f.Title + " " + f.Key + " " + f.Kind + " " + f.Source + ":" + f.Value
			if f.Entry {
				line = "明细 " + line
			}
			if f.Required {
				line += " *"
			}
			lines = append(lines, line)
		}
		return lines
	}
	require.Equal(t, []string{
		"申请日期 FDate date approval:end_date *",
		"申请人 FProposerID.FSTAFFNUMBER employee approval:applicant *",
		"申请部门 FRequestDeptID.FNumber department applicant_department: *",
		"申请组织 FOrgID.FNumber code fixed: *",
		"费用承担组织 FExpenseOrgId.FNumber code fixed: *",
		"费用承担部门 FExpenseDeptID.FNumber department applicant_department: *",
		"付款组织 FPayOrgId.FNumber code fixed: *",
		"币别 FCurrencyID.FNumber code fixed:PRE001 *",
		"往来单位类型 FCONTACTUNITTYPE text fixed:BD_Empinfo *",
		"往来单位 FCONTACTUNIT.FNumber employee approval:applicant *",
		"申请付款 FRequestType text fixed:1 *",
		"事由 FCausa text widget: *",
		"明细 费用项目 FExpID.FNumber expense_item widget: *",
		"明细 费用金额 FExpenseAmount amount widget: *",
		"明细 申请报销金额 FExpSubmitAmount amount widget: *",
		"明细 申请付款金额 FReqSubmitAmount amount widget: *",
		"明细 备注 FRemark text :",
	}, describe(documents[0].Fields))
	require.Equal(t, []string{
		"单据类型 FBILLTYPEID.FNumber code fixed: *",
		"业务日期 FDATE date approval:end_date *",
		"往来单位类型 FCONTACTUNITTYPE text fixed:BD_Supplier *",
		"往来单位 FCONTACTUNIT.FNumber supplier widget: *",
		"收款单位类型 FRECTUNITTYPE text fixed:BD_Supplier *",
		"收款单位 FRECTUNIT.FNumber supplier widget: *",
		"币别 FCURRENCYID.FNumber code fixed:PRE001 *",
		"付款组织 FPAYORGID.FNumber code fixed: *",
		"结算组织 FSETTLEORGID.FNumber code fixed: *",
		"明细 结算方式 FSETTLETYPEID.FNumber code fixed: *",
		"明细 付款用途 FPAYPURPOSEID.FNumber code fixed: *",
		"明细 申请付款金额 FAPPLYAMOUNTFOR amount widget: *",
		"明细 对方银行账号 FEACHBANKACCOUNT text :",
		"明细 对方账户名称 FEACHCCOUNTNAME text :",
		"明细 对方开户行 FEACHBANKNAME text :",
		"明细 备注 FDescription text :",
	}, describe(documents[1].Fields))
	require.Equal(t, []string{
		"单据类型 FBillTypeID.FNUMBER code fixed:XSDD01_SYS *",
		"订单日期 FDate date approval:end_date *",
		"销售组织 FSaleOrgId.FNumber code fixed: *",
		"客户 FCustId.FNumber customer widget: *",
		"销售员 FSalerId.FNumber employee :",
		"销售部门 FSaleDeptId.FNumber department :",
		"结算币别 FSaleOrderFinance.FSettleCurrId.FNumber code fixed:PRE001 *",
		"价格含税 FSaleOrderFinance.FIsIncludedTax bool fixed:true *",
		"收款条件 FSaleOrderFinance.FRecConditionId.FNumber code :",
		"备注 FNote text :",
		"明细 物料 FMaterialId.FNumber material widget: *",
		"明细 数量 FQty quantity widget: *",
		"明细 含税单价 FTaxPrice price widget: *",
		"明细 税率% FEntryTaxRate rate widget: *",
		"明细 要货日期 FDeliveryDate date widget: *",
		"明细 结算组织 FSettleOrgIds.FNumber code fixed: *",
		"明细 备注 FEntryNote text :",
	}, describe(documents[2].Fields))

	documents[0].Fields[0].Key = "changed"
	require.Equal(t, "FDate", Documents()[0].Fields[0].Key)
}

func TestConfigValidate(t *testing.T) {
	const reason = "FCausa"
	for name, test := range map[string]struct {
		key    string
		entry  bool
		change func(c *Config, f *Field)
		want   []string // parts of the error, none when it is valid
	}{
		"unchanged":                {reason, false, func(*Config, *Field) {}, nil},
		"key without F":            {reason, false, func(_ *Config, f *Field) { f.Key = "Causa" }, []string{"事由", "标识不正确"}},
		"key with a dash":          {reason, false, func(_ *Config, f *Field) { f.Key = "F-Causa" }, []string{"事由", "标识不正确"}},
		"key with a wrong part":    {"FOrgID.FNumber", false, func(_ *Config, f *Field) { f.Key = "FOrgID.Number" }, []string{"申请组织", "标识不正确"}},
		"key with three parts":     {"FOrgID.FNumber", false, func(_ *Config, f *Field) { f.Key = "FOrgID.FA.FNumber" }, []string{"申请组织", "标识不正确"}},
		"dot in a text":            {reason, false, func(_ *Config, f *Field) { f.Key = "FCausa.FNumber" }, []string{"事由", "不带点号"}},
		"no dot in base data":      {"FProposerID.FSTAFFNUMBER", false, func(_ *Config, f *Field) { f.Key = "FProposerID" }, []string{"申请人", "点号"}},
		"no title":                 {reason, false, func(_ *Config, f *Field) { f.Title = " " }, []string{"FCausa", "名称"}},
		"same key":                 {reason, false, func(_ *Config, f *Field) { f.Key = "FDate" }, []string{"事由", "重复"}},
		"same key in another case": {reason, false, func(_ *Config, f *Field) { f.Key = "FDATE" }, []string{"事由", "重复"}},
		"same base data": {"FExpenseOrgId.FNumber", false, func(_ *Config, f *Field) {
			f.Key = "FOrgID.FName"
		}, []string{"费用承担组织", "重复"}},
		"same key in header and entry": {reason, false, func(_ *Config, f *Field) { f.Key = "FRemark" }, nil},
		"header field like the entry":  {reason, false, func(_ *Config, f *Field) { f.Key = "FENTITY" }, []string{"事由", "重复"}},
		"internal ID":                  {reason, false, func(_ *Config, f *Field) { f.Key = "Fid" }, []string{"事由", "不能填写"}},
		"document number":              {reason, false, func(_ *Config, f *Field) { f.Key = "FBILLNO" }, []string{"事由", "不能填写"}},
		"entry ID":                     {"FRemark", true, func(_ *Config, f *Field) { f.Key = "FEntryID" }, []string{"备注", "不能填写"}},
		"unknown kind":                 {reason, false, func(_ *Config, f *Field) { f.Kind = "x" }, []string{"事由", "类型"}},
		"unknown source":               {reason, false, func(_ *Config, f *Field) { f.Source = "x" }, []string{"事由", "来源"}},
		"source of another kind":       {"FExpenseAmount", true, func(_ *Config, f *Field) { f.Source, f.Value = SourceFixed, "1" }, []string{"费用金额", "来源"}},
		"wrong approval value":         {"FDate", false, func(_ *Config, f *Field) { f.Value = InfoSerial }, []string{"申请日期", "来源"}},
		"serial number as text":        {reason, false, func(_ *Config, f *Field) { f.Source, f.Value = SourceApproval, InfoSerial }, nil},
		"value without a source":       {reason, false, func(_ *Config, f *Field) { f.Source, f.Value = SourceNone, "x" }, []string{"事由", "来源"}},
		"department with a value":      {"FRequestDeptID.FNumber", false, func(_ *Config, f *Field) { f.Value = "x" }, []string{"申请部门", "来源"}},
		"boolean":                      {reason, false, func(_ *Config, f *Field) { f.Kind, f.Source, f.Value = KindBool, SourceFixed, "true" }, nil},
		"wrong boolean":                {reason, false, func(_ *Config, f *Field) { f.Kind, f.Source, f.Value = KindBool, SourceFixed, "yes" }, []string{"事由", "true"}},
		"required but not chosen":      {reason, false, func(_ *Config, f *Field) { f.Source = SourceNone }, nil},
		"wrong entry key":              {reason, false, func(c *Config, _ *Field) { c.EntryKey = "Entity" }, []string{"明细", "标识不正确"}},
		"only a total":                 {reason, false, func(c *Config, _ *Field) { c.TotalWidget = "w1" }, nil},
		"no entry fields": {reason, false, func(c *Config, _ *Field) {
			c.Fields = c.Fields[:c.index(t, "FExpID.FNumber", true)]
		}, []string{"明细"}},
	} {
		t.Run(name, func(t *testing.T) {
			_, config := preset(t, PurposeExpense)
			test.change(&config, &config.Fields[config.index(t, test.key, test.entry)])
			err := config.Validate()
			if test.want == nil {
				require.NoError(t, err)
				return
			}
			require.ErrorIs(t, err, ErrInvalidForm)
			for _, part := range test.want {
				require.ErrorContains(t, err, part)
			}
		})
	}
}

func TestSaveForm(t *testing.T) {
	db := testDB(t)
	_, config := preset(t, PurposeExpense)
	config.DetailWidget, config.WidgetNames = "w4", map[string]string{"w4": "费用明细"}
	form := Form{Config: config}
	form.Purpose, form.ApprovalCode, form.Name = PurposeExpense, " A-1 ", " 日常报销 "

	saved, err := SaveForm(db, form, 7)
	require.NoError(t, err)
	require.NotZero(t, saved.ID)
	require.Equal(t, []any{"A-1", "日常报销", uint(7)}, []any{saved.ApprovalCode, saved.Name, saved.UpdatedBy})

	saved.Config.TotalWidget = "w2"
	saved.HubApprovalForm.Config = "ignored"
	updated, err := SaveForm(db, saved, 8)
	require.NoError(t, err)
	require.Equal(t, saved.ID, updated.ID)
	list, err := ListForms(db)
	require.NoError(t, err)
	require.Len(t, list, 1)
	require.Equal(t, saved.Config, list[0].Config)
	require.EqualValues(t, 8, list[0].UpdatedBy)
	require.WithinDuration(t, saved.CreatedAt, list[0].CreatedAt, 0)

	for name, test := range map[string]struct {
		change func(f *Form)
		want   string
	}{
		"empty code":      {func(f *Form) { f.ApprovalCode = " " }, "审批定义代码"},
		"long code":       {func(f *Form) { f.ApprovalCode = strings.Repeat("A", 65) }, "审批定义代码"},
		"code with space": {func(f *Form) { f.ApprovalCode = "A 2" }, "审批定义代码"},
		"code with slash": {func(f *Form) { f.ApprovalCode = "A/2" }, "审批定义代码"},
		"same code":       {func(*Form) {}, "这个审批定义代码已经配置过"},
		"wrong purpose":   {func(f *Form) { f.ApprovalCode, f.Purpose = "A-2", "x" }, "用途"},
		"wrong config":    {func(f *Form) { f.ApprovalCode, f.Config.EntryKey = "A-2", "" }, "明细"},
		"long name":       {func(f *Form) { f.ApprovalCode, f.Name = "A-2", strings.Repeat("名", 256) }, "表单名称"},
	} {
		bad := form
		test.change(&bad)
		_, err = SaveForm(db, bad, 7)
		require.ErrorIs(t, err, ErrInvalidForm, name)
		require.ErrorContains(t, err, test.want, name)
	}
	missing := form
	missing.ID, missing.ApprovalCode = 99, "A-9"
	_, err = SaveForm(db, missing, 7)
	require.ErrorIs(t, err, gorm.ErrRecordNotFound)

	other := form
	other.ApprovalCode = "A-0"
	other, err = SaveForm(db, other, 7)
	require.NoError(t, err)
	other.ApprovalCode = "A-1"
	_, err = SaveForm(db, other, 7)
	require.ErrorContains(t, err, "这个审批定义代码已经配置过")
	list, err = ListForms(db)
	require.NoError(t, err)
	require.Equal(t, []string{"A-1", "A-0"}, []string{list[0].ApprovalCode, list[1].ApprovalCode})
}

// unset takes the source away from a header field.
func (c Config) unset(t *testing.T, key string) {
	t.Helper()
	field := &c.Fields[c.index(t, key, false)]
	field.Source, field.Value = SourceNone, ""
}

// ready fills in everything that the expense preset requires.
func ready(t *testing.T) Config {
	t.Helper()
	config := expense(t)
	require.Empty(t, config.Missing())
	return config
}

func saveReady(t *testing.T, db *gorm.DB, code string) Form {
	t.Helper()
	form := Form{Config: ready(t)}
	form.Purpose, form.ApprovalCode, form.Name = PurposeExpense, code, "日常报销"
	saved, err := SaveForm(db, form, 7)
	require.NoError(t, err)
	return saved
}

func TestSetEnabled(t *testing.T) {
	db := testDB(t)
	form := saveReady(t, db, "A-1")
	require.False(t, form.Enabled)
	require.Nil(t, form.StartAt)
	now := time.Date(2026, 12, 26, 9, 30, 0, 123456789, time.FixedZone("", 8*3600))
	later, earlier := now.AddDate(0, 0, 3), now.AddDate(0, 0, -3)

	for i, step := range []struct {
		enabled bool
		startAt *time.Time
		want    time.Time
	}{
		{true, nil, now},      // the first time: from now on
		{true, &later, later}, // may lie ahead
		{false, &now, later},  // switching off keeps it
		{true, nil, later},    // and so does switching on again
		{false, nil, later},   //
		{true, &earlier, earlier},
	} {
		saved, err := SetEnabled(db, EnableRequest{ID: form.ID, Enabled: step.enabled, StartAt: step.startAt}, 9, now)
		require.NoError(t, err, i)
		require.Equal(t, form.Config, saved.Config, i)
		list, err := ListForms(db)
		require.NoError(t, err)
		for _, row := range []Form{saved, list[0]} {
			require.Equal(t, step.enabled, row.Enabled, i)
			require.True(t, row.StartAt.Equal(step.want.Truncate(time.Millisecond)), "%d: %s", i, row.StartAt)
			require.EqualValues(t, 9, row.UpdatedBy, i)
		}
	}
	_, err := SetEnabled(db, EnableRequest{ID: 99, Enabled: true}, 9, now)
	require.ErrorIs(t, err, gorm.ErrRecordNotFound)
}

func TestSetEnabledNeedsEveryRequiredField(t *testing.T) {
	db := testDB(t)
	form := saveReady(t, db, "A-1")
	form.Config.Fields[form.Config.index(t, "FOrgID.FNumber", false)].Value = " "
	form.Config.set(t, "FExpID.FNumber", SourceNone, "")
	form, err := SaveForm(db, form, 7)
	require.NoError(t, err)
	_, err = SetEnabled(db, EnableRequest{ID: form.ID, Enabled: true}, 9, time.Now())
	require.ErrorIs(t, err, ErrInvalidForm)
	require.ErrorContains(t, err, "必填字段还没有配置：申请组织、费用项目")
	list, err := ListForms(db)
	require.NoError(t, err)
	require.False(t, list[0].Enabled)
	require.Nil(t, list[0].StartAt)
	_, err = SetEnabled(db, EnableRequest{ID: form.ID}, 9, time.Now())
	require.NoError(t, err, "an unfinished form can be switched off")
}

func TestSaveFormKeepsTheSwitch(t *testing.T) {
	db := testDB(t)
	form := saveReady(t, db, "A-1")
	start := time.Date(2026, 12, 26, 0, 0, 0, 0, time.UTC)
	_, err := SetEnabled(db, EnableRequest{ID: form.ID, Enabled: true, StartAt: &start}, 9, start)
	require.NoError(t, err)

	// form still says that it is off.
	form.Name = "新名称"
	saved, err := SaveForm(db, form, 7)
	require.NoError(t, err)
	require.True(t, saved.Enabled)
	require.True(t, saved.StartAt.Equal(start))
	other := form
	other.ID, other.ApprovalCode, other.Enabled, other.StartAt = 0, "A-2", true, &start
	other, err = SaveForm(db, other, 7)
	require.NoError(t, err)
	require.False(t, other.Enabled)
	require.Nil(t, other.StartAt)

	refused := func(want string, change func(*Form)) {
		t.Helper()
		bad := form
		bad.Config = ready(t)
		change(&bad)
		_, err := SaveForm(db, bad, 7)
		require.ErrorIs(t, err, ErrInvalidForm)
		require.ErrorContains(t, err, want)
	}
	unfinished := func(f *Form) { f.Config.unset(t, "FCausa") }
	refused("必填字段还没有配置：事由", unfinished)
	_, err = SetEnabled(db, EnableRequest{ID: form.ID}, 9, start)
	require.NoError(t, err)
	refused("启用过的表单不能改用途，请新建一张", func(f *Form) { f.Purpose = PurposePayment })
	refused("启用过的表单不能改审批定义代码，请新建一张", func(f *Form) { f.ApprovalCode = "A-3" })
	form.Config = ready(t)
	unfinished(&form)
	_, err = SaveForm(db, form, 7)
	require.NoError(t, err, "a form that is off may be unfinished")
	list, err := ListForms(db)
	require.NoError(t, err)
	require.Len(t, list, 2)
}

// The page may only switch on what the conversion would accept.
func TestMissingMatchesConvert(t *testing.T) {
	for _, purpose := range []string{PurposeExpense, PurposePayment, PurposeContract} {
		_, config := preset(t, purpose)
		result, err := Convert(context.Background(), config, feishu.Instance{}, newBase())
		require.NoError(t, err)
		var reported []string
		for _, problem := range result.Problems {
			if problem.Code == CodeNotConfigured {
				reported = append(reported, strings.TrimSuffix(strings.TrimPrefix(problem.Message, "“"), "”必填，还没有配置"))
			}
		}
		require.NotEmpty(t, reported)
		require.Equal(t, reported, config.Missing(), purpose)
	}
}

func TestNoApprovalForms(t *testing.T) {
	list, err := ListForms(testDB(t))
	require.NoError(t, err)
	require.NotNil(t, list)
	require.Empty(t, list)
}
