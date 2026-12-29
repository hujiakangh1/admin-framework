// Package approval turns approved Feishu requests into Kingdee documents. Its
// flows save new documents; nothing here submits, changes or deletes one, and a
// trial only reads.
package approval

import integrationModel "github.com/flipped-aurora/gin-vue-admin/server/model/integration"

// Purposes of an approval form. Each one creates another Kingdee document.
const (
	PurposeExpense  = "expense"
	PurposePayment  = "payment"
	PurposeContract = "contract"
)

// Kinds of Kingdee fields. The kinds of base data that have mappings share the
// name of the mapping type.
const (
	KindText        = "text"
	KindDate        = "date"
	KindAmount      = "amount"
	KindQuantity    = "quantity"
	KindPrice       = "price" // of one unit, with tax
	KindRate        = "rate"  // in percent
	KindBool        = "bool"
	KindCode        = "code" // base data with a fixed code
	KindEmployee    = "employee"
	KindDepartment  = integrationModel.MappingTypeDepartment
	KindExpenseItem = integrationModel.MappingTypeExpenseItem
	KindSupplier    = integrationModel.MappingTypeSupplier
	KindCustomer    = integrationModel.MappingTypeCustomer
	KindMaterial    = integrationModel.MappingTypeMaterial
)

// Sources of a value.
const (
	SourceNone       = "" // the field is left out
	SourceWidget     = "widget"
	SourceApproval   = "approval"
	SourceDepartment = "applicant_department"
	SourceFixed      = "fixed"
)

// Values of a field whose source is SourceApproval.
const (
	InfoApplicant = "applicant"
	InfoSerial    = "serial"
	InfoEndDate   = "end_date"
)

// WidgetTypes lists the Feishu fields that each kind can read.
var WidgetTypes = map[string][]string{
	KindText:        {"input", "textarea", "radio", "radioV2", "checkbox", "checkboxV2", "date", "number", "amount", "formula", "address"},
	KindDate:        {"date"},
	KindAmount:      {"amount", "number", "formula"},
	KindQuantity:    {"number", "formula"},
	KindPrice:       {"amount", "number", "formula"},
	KindRate:        {"number", "formula", "radio", "radioV2"},
	KindEmployee:    {"contact"},
	KindDepartment:  {"department"},
	KindExpenseItem: {"input", "radio", "radioV2", "checkbox", "checkboxV2"},
	KindSupplier:    {"input", "radio", "radioV2", "checkbox", "checkboxV2"},
	KindCustomer:    {"input", "radio", "radioV2", "checkbox", "checkboxV2"},
	KindMaterial:    {"input", "radio", "radioV2", "checkbox", "checkboxV2"},
}

// kindRules says which sources a kind has besides SourceNone. A kind of base
// data is written as {"FNumber": code}, so its key has a dot.
var kindRules = map[string]struct {
	baseData bool
	sources  []string
	info     string // the only approval value of this kind
}{
	KindText:        {sources: []string{SourceWidget, SourceApproval, SourceFixed}, info: InfoSerial},
	KindDate:        {sources: []string{SourceWidget, SourceApproval}, info: InfoEndDate},
	KindAmount:      {sources: []string{SourceWidget}},
	KindQuantity:    {sources: []string{SourceWidget}},
	KindPrice:       {sources: []string{SourceWidget}},
	KindRate:        {sources: []string{SourceWidget, SourceFixed}},
	KindBool:        {sources: []string{SourceFixed}},
	KindCode:        {baseData: true, sources: []string{SourceFixed}},
	KindEmployee:    {baseData: true, sources: []string{SourceApproval, SourceWidget}, info: InfoApplicant},
	KindDepartment:  {baseData: true, sources: []string{SourceDepartment, SourceWidget}},
	KindExpenseItem: {baseData: true, sources: []string{SourceWidget}},
	KindSupplier:    {baseData: true, sources: []string{SourceWidget}},
	KindCustomer:    {baseData: true, sources: []string{SourceWidget}},
	KindMaterial:    {baseData: true, sources: []string{SourceWidget}},
}

// Document is what a new form of one purpose starts with.
type Document struct {
	Purpose  string  `json:"purpose"`
	Title    string  `json:"title"`
	Form     string  `json:"form"`
	EntryKey string  `json:"entryKey"`
	Fields   []Field `json:"fields"`
}

// Documents returns the presets. Their field names have not been checked
// against a real Kingdee account, so every form can change them.
func Documents() []Document {
	return []Document{
		{
			Purpose: PurposeExpense, Title: "报销 → 费用报销单", Form: "ER_ExpReimbursement", EntryKey: "FEntity",
			Fields: []Field{
				header("申请日期", "FDate", KindDate, SourceApproval, InfoEndDate),
				header("申请人", "FProposerID.FSTAFFNUMBER", KindEmployee, SourceApproval, InfoApplicant),
				header("申请部门", "FRequestDeptID.FNumber", KindDepartment, SourceDepartment, ""),
				header("申请组织", "FOrgID.FNumber", KindCode, SourceFixed, ""),
				header("费用承担组织", "FExpenseOrgId.FNumber", KindCode, SourceFixed, ""),
				header("费用承担部门", "FExpenseDeptID.FNumber", KindDepartment, SourceDepartment, ""),
				header("付款组织", "FPayOrgId.FNumber", KindCode, SourceFixed, ""),
				header("币别", "FCurrencyID.FNumber", KindCode, SourceFixed, "PRE001"),
				header("往来单位类型", "FCONTACTUNITTYPE", KindText, SourceFixed, "BD_Empinfo"),
				header("往来单位", "FCONTACTUNIT.FNumber", KindEmployee, SourceApproval, InfoApplicant),
				header("申请付款", "FRequestType", KindText, SourceFixed, "1"),
				header("事由", "FCausa", KindText, SourceWidget, ""),
				entry("费用项目", "FExpID.FNumber", KindExpenseItem, SourceWidget),
				entry("费用金额", "FExpenseAmount", KindAmount, SourceWidget),
				entry("申请报销金额", "FExpSubmitAmount", KindAmount, SourceWidget),
				entry("申请付款金额", "FReqSubmitAmount", KindAmount, SourceWidget),
				optionalText("备注", "FRemark"),
			},
		},
		{
			Purpose: PurposePayment, Title: "付款 → 付款申请单", Form: "CN_PAYAPPLY", EntryKey: "FPAYAPPLYENTRY",
			Fields: []Field{
				header("单据类型", "FBILLTYPEID.FNumber", KindCode, SourceFixed, ""),
				header("业务日期", "FDATE", KindDate, SourceApproval, InfoEndDate),
				header("往来单位类型", "FCONTACTUNITTYPE", KindText, SourceFixed, "BD_Supplier"),
				header("往来单位", "FCONTACTUNIT.FNumber", KindSupplier, SourceWidget, ""),
				header("收款单位类型", "FRECTUNITTYPE", KindText, SourceFixed, "BD_Supplier"),
				header("收款单位", "FRECTUNIT.FNumber", KindSupplier, SourceWidget, ""),
				header("币别", "FCURRENCYID.FNumber", KindCode, SourceFixed, "PRE001"),
				header("付款组织", "FPAYORGID.FNumber", KindCode, SourceFixed, ""),
				header("结算组织", "FSETTLEORGID.FNumber", KindCode, SourceFixed, ""),
				entry("结算方式", "FSETTLETYPEID.FNumber", KindCode, SourceFixed),
				entry("付款用途", "FPAYPURPOSEID.FNumber", KindCode, SourceFixed),
				entry("申请付款金额", "FAPPLYAMOUNTFOR", KindAmount, SourceWidget),
				optionalText("对方银行账号", "FEACHBANKACCOUNT"),
				optionalText("对方账户名称", "FEACHCCOUNTNAME"),
				optionalText("对方开户行", "FEACHBANKNAME"),
				optionalText("备注", "FDescription"),
			},
		},
		{
			Purpose: PurposeContract, Title: "销售合同 → 销售订单", Form: "SAL_SaleOrder", EntryKey: "FSaleOrderEntry",
			Fields: []Field{
				header("单据类型", "FBillTypeID.FNUMBER", KindCode, SourceFixed, "XSDD01_SYS"),
				header("订单日期", "FDate", KindDate, SourceApproval, InfoEndDate),
				header("销售组织", "FSaleOrgId.FNumber", KindCode, SourceFixed, ""),
				header("客户", "FCustId.FNumber", KindCustomer, SourceWidget, ""),
				{Title: "销售员", Key: "FSalerId.FNumber", Kind: KindEmployee},
				{Title: "销售部门", Key: "FSaleDeptId.FNumber", Kind: KindDepartment},
				header("结算币别", "FSaleOrderFinance.FSettleCurrId.FNumber", KindCode, SourceFixed, "PRE001"),
				header("价格含税", "FSaleOrderFinance.FIsIncludedTax", KindBool, SourceFixed, "true"),
				{Title: "收款条件", Key: "FSaleOrderFinance.FRecConditionId.FNumber", Kind: KindCode},
				{Title: "备注", Key: "FNote", Kind: KindText},
				entry("物料", "FMaterialId.FNumber", KindMaterial, SourceWidget),
				entry("数量", "FQty", KindQuantity, SourceWidget),
				entry("含税单价", "FTaxPrice", KindPrice, SourceWidget),
				entry("税率%", "FEntryTaxRate", KindRate, SourceWidget),
				entry("要货日期", "FDeliveryDate", KindDate, SourceWidget),
				entry("结算组织", "FSettleOrgIds.FNumber", KindCode, SourceFixed),
				optionalText("备注", "FEntryNote"),
			},
		},
	}
}

func header(title, key, kind, source, value string) Field {
	return Field{Title: title, Key: key, Kind: kind, Required: true, Source: source, Value: value}
}

func entry(title, key, kind, source string) Field {
	return Field{Title: title, Key: key, Kind: kind, Entry: true, Required: true, Source: source}
}

// optionalText is an entry field that is not filled unless somebody chooses to.
func optionalText(title, key string) Field {
	return Field{Title: title, Key: key, Kind: KindText, Entry: true}
}
