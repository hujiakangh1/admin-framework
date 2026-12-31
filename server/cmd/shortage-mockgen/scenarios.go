package main

import "github.com/flipped-aurora/gin-vue-admin/server/model/shortage"

// All days below count from the base date. The scenarios themselves are
// described with the hand-derived answers in service/shortage/testdata.

type part struct {
	code, name, spec, unit string
	lead                   int
	made                   bool
}

var parts = []part{
	{code: "WL-001", name: "十字盘头螺钉", spec: "M3×8 镀锌", unit: "个", lead: 7},
	{code: "WL-002", name: "说明书", spec: "A5 双面", unit: "份", lead: 5},
	{code: "WL-003", name: "PE 防尘袋", spec: "300×400", unit: "个", lead: 5},
	{code: "WL-004", name: "电源线", spec: "1.5 m", unit: "根", lead: 12},
	{code: "WL-005", name: "热熔胶", spec: "工业级", unit: "千克", lead: 7},
	{code: "WL-006", name: "风扇电机", spec: "AC 35W", unit: "个", lead: 20},
	{code: "WL-007", name: "扇叶", spec: "300 mm 五叶", unit: "个", lead: 10},
	{code: "WL-008", name: "调速板", spec: "三档", unit: "块", lead: 14},
	{code: "WL-009", name: "遥控器", spec: "红外 38K", unit: "个", lead: 12},
	{code: "WL-010", name: "红外接收头", spec: "38K 直插", unit: "个", lead: 10},
	{code: "WL-011", name: "LED 灯板", spec: "4000K 12W", unit: "块", lead: 15},
	{code: "WL-012", name: "灯罩", spec: "PC 磨砂", unit: "个", lead: 10},
	{code: "WL-013", name: "触摸控制板", spec: "三键", unit: "块", lead: 14},
	{code: "WL-014", name: "锂电池组", spec: "3.7V 4000mAh", unit: "组", lead: 15},
	{code: "WL-015", name: "充电管理板", spec: "Type-C 5V", unit: "块", lead: 14},
	{code: "WL-016", name: "雾化片", spec: "20 mm", unit: "片", lead: 12},
	{code: "WL-017", name: "水箱", spec: "2 L", unit: "个", lead: 10},
	{code: "WL-018", name: "水位传感器", spec: "干簧管", unit: "个", lead: 14},
	{code: "WL-019", name: "大容量水箱", spec: "5 L", unit: "个", lead: 12},
	{code: "WL-020", name: "静音水泵", spec: "DC 12V", unit: "个", lead: 20},
	{code: "WL-021", name: "蓝牙主板", spec: "BT 5.3", unit: "块", lead: 25},
	{code: "WL-022", name: "扬声器", spec: "45 mm 5W", unit: "个", lead: 15},
	{code: "WL-023", name: "音箱外壳", spec: "注塑", unit: "套", lead: 5, made: true},
	{code: "WL-024", name: "吸尘电机", spec: "DC 14.8V", unit: "个", lead: 25},
	{code: "WL-025", name: "滤芯", spec: "HEPA", unit: "个", lead: 10},
	{code: "WL-026", name: "尘杯", spec: "0.5 L", unit: "个", lead: 12},
	{code: "WL-027", name: "温控器", spec: "100℃ 断电", unit: "个", lead: 15},
	{code: "WL-028", name: "温度保险丝", spec: "10A 152℃", unit: "个", lead: 10},
	{code: "WL-029", name: "壶盖密封圈", spec: "食品级硅胶", unit: "个", lead: 8},
	{code: "WL-030", name: "PTC 发热体", spec: "1500W", unit: "个", lead: 18},
	{code: "WL-031", name: "倾倒开关", spec: "常开", unit: "个", lead: 10},
	{code: "WL-032", name: "暖风机外壳", spec: "阻燃 ABS", unit: "套", lead: 12},
	{code: "WL-033", name: "无刷电机", spec: "DC 24V", unit: "个", lead: 30},
	{code: "WL-034", name: "摇头齿轮", spec: "POM", unit: "个", lead: 12},
	{code: "WL-035", name: "铝合金底座", spec: "阳极氧化", unit: "个", lead: 15},
	{code: "WL-036", name: "充电线圈", spec: "15W", unit: "个", lead: 12},
	{code: "WL-037", name: "快充协议芯片", spec: "QFN-24", unit: "颗", lead: 28},
	{code: "WL-038", name: "硅胶防滑垫", spec: "80 mm", unit: "个", lead: 8},
}

type usage struct {
	material string
	qty      string
}

type product struct {
	code, name, spec string
	uses             []usage
}

var products = []product{
	{"CP-001", "桌面风扇", "标准款", []usage{{"WL-004", "1"}, {"WL-006", "1"}, {"WL-007", "1"}, {"WL-008", "1"}}},
	{"CP-002", "桌面风扇", "遥控款", []usage{{"WL-004", "1"}, {"WL-008", "1"}, {"WL-009", "1"}, {"WL-010", "1"}}},
	{"CP-003", "护眼台灯", "标准款", []usage{{"WL-004", "1"}, {"WL-011", "1"}, {"WL-012", "1"}, {"WL-013", "1"}}},
	{"CP-004", "护眼台灯", "充电款", []usage{{"WL-013", "1"}, {"WL-014", "1"}, {"WL-015", "1"}}},
	{"CP-005", "空气加湿器", "2 L", []usage{{"WL-004", "1"}, {"WL-016", "1"}, {"WL-017", "1"}, {"WL-018", "1"}}},
	{"CP-006", "空气加湿器", "5 L", []usage{{"WL-004", "1"}, {"WL-016", "1"}, {"WL-019", "1"}, {"WL-020", "1"}}},
	{"CP-007", "蓝牙音箱", "双喇叭", []usage{{"WL-021", "1"}, {"WL-022", "2"}, {"WL-023", "1"}}},
	{"CP-008", "便携吸尘器", "无线", []usage{{"WL-024", "1"}, {"WL-025", "1"}, {"WL-026", "1"}}},
	{"CP-009", "电热水壶", "1.7 L", []usage{{"WL-004", "1"}, {"WL-027", "1"}, {"WL-028", "1"}, {"WL-029", "1"}}},
	{"CP-010", "暖风机", "1500W", []usage{{"WL-004", "1"}, {"WL-028", "1"}, {"WL-030", "1"}, {"WL-031", "1"}, {"WL-032", "1"}}},
	{"CP-011", "空气循环扇", "摇头款", []usage{{"WL-004", "1"}, {"WL-033", "1"}, {"WL-034", "2"}, {"WL-035", "1"}}},
	{"CP-012", "桌面充电座", "15W", []usage{{"WL-036", "1"}, {"WL-037", "1"}, {"WL-038", "1"}}},
}

// commonUses go into every product.
var commonUses = []usage{{"WL-001", "8"}, {"WL-002", "1"}, {"WL-003", "1"}, {"WL-005", "0.015"}}

type order struct {
	number, product string
	qty             int64
	need            int
	status          shortage.OrderStatus
	picked          bool             // every line is issued, except as told by issued
	issued          map[string]int64 // by material
}

var orders = []order{
	{number: "0001", product: "CP-003", qty: 300, need: -8, status: shortage.Started, picked: true, issued: map[string]int64{"WL-013": 250}},
	{number: "0002", product: "CP-007", qty: 100, need: -9, status: shortage.Finished, picked: true},
	{number: "0003", product: "CP-005", qty: 120, need: -12, status: shortage.Finished, picked: true},
	{number: "0004", product: "CP-012", qty: 500, need: -4, status: shortage.Closed, picked: true, issued: map[string]int64{"WL-037": 380}},
	{number: "0005", product: "CP-008", qty: 100, need: -6, status: shortage.Started, picked: true},
	{number: "0006", product: "CP-002", qty: 80, need: -15, status: shortage.Closed, picked: true},
	{number: "0007", product: "CP-001", qty: 200, need: -2, status: shortage.Released, issued: map[string]int64{"WL-007": 200}},
	{number: "0008", product: "CP-002", qty: 150, need: 2, status: shortage.Released},
	{number: "0009", product: "CP-003", qty: 250, need: 4, status: shortage.Released},
	{number: "0010", product: "CP-005", qty: 180, need: 5, status: shortage.Released},
	{number: "0011", product: "CP-006", qty: 160, need: 5, status: shortage.Released},
	{number: "0012", product: "CP-012", qty: 400, need: 6, status: shortage.Started, issued: map[string]int64{"WL-036": 430}},
	{number: "0013", product: "CP-004", qty: 120, need: 7, status: shortage.Released},
	{number: "0014", product: "CP-007", qty: 100, need: 8, status: shortage.Released},
	{number: "0015", product: "CP-011", qty: 80, need: 9, status: shortage.Released},
	{number: "0016", product: "CP-009", qty: 240, need: 13, status: shortage.Planned},
	{number: "0017", product: "CP-010", qty: 120, need: 11, status: shortage.Planned},
	{number: "0018", product: "CP-008", qty: 90, need: 14, status: shortage.Planned},
	{number: "0019", product: "CP-011", qty: 100, need: 18, status: shortage.Planned},
	{number: "0020", product: "CP-010", qty: 60, need: 10, status: shortage.Canceled},
}

type stock struct {
	material string
	qty      int64
	status   shortage.StockStatus
	source   string
}

var stocks = []stock{
	{"WL-001", 20000, shortage.Usable, ""},
	{"WL-002", 2500, shortage.Usable, ""},
	{"WL-003", 2500, shortage.Usable, ""},
	{"WL-004", 2500, shortage.Usable, ""},
	{"WL-005", 40, shortage.Usable, ""},
	{"WL-006", 40, shortage.Usable, ""},
	{"WL-006", 180, shortage.Inspecting, "IQC-DEMO-0001"},
	{"WL-007", 15, shortage.Usable, ""},
	{"WL-008", 200, shortage.Usable, ""},
	{"WL-009", 30, shortage.Usable, ""},
	{"WL-011", 60, shortage.Usable, ""},
	{"WL-012", 250, shortage.Usable, ""},
	{"WL-013", 180, shortage.Usable, ""},
	{"WL-013", 120, shortage.Usable, ""},
	{"WL-015", 20, shortage.Usable, ""},
	{"WL-016", 200, shortage.Usable, ""},
	{"WL-017", 100, shortage.Inspecting, "IQC-DEMO-0002"},
	{"WL-017", 90, shortage.Inspecting, "IQC-DEMO-0003"},
	{"WL-020", 100, shortage.Usable, ""},
	{"WL-021", 5, shortage.Inspecting, "IQC-DEMO-0004"},
	{"WL-022", 50, shortage.Usable, ""},
	{"WL-022", 160, shortage.Frozen, "FZ-DEMO-0001"},
	{"WL-023", 30, shortage.Usable, ""},
	{"WL-025", 130, shortage.Usable, ""},
	{"WL-026", 25, shortage.Usable, ""},
	{"WL-027", 90, shortage.Usable, ""},
	{"WL-028", 260, shortage.Usable, ""},
	{"WL-031", 150, shortage.Usable, ""},
	{"WL-032", 80, shortage.Frozen, "FZ-DEMO-0002"},
	{"WL-033", 80, shortage.Usable, ""},
	{"WL-034", 190, shortage.Usable, ""},
	{"WL-035", 30, shortage.Usable, ""},
	{"WL-037", 400, shortage.Usable, ""},
}

type purchase struct {
	number, material string
	qty, open        int64
	expected         int
	status           shortage.PurchaseStatus
}

var purchases = []purchase{
	{"0001", "WL-024", 90, 50, 16, shortage.PurchaseClosed},
	{"0002", "WL-019", 60, 60, 4, shortage.Open},
	{"0003", "WL-011", 100, 100, 2, shortage.Open},
	{"0004", "WL-027", 200, 200, -3, shortage.Open},
	{"0005", "WL-014", 200, 200, 12, shortage.Open},
	{"0006", "WL-032", 20, 20, 14, shortage.Open},
	{"0007", "WL-009", 180, 150, 3, shortage.Open},
	{"0008", "WL-035", 50, 50, 9, shortage.Open},
	{"0009", "WL-021", 60, 60, 10, shortage.Open},
	{"0010", "WL-011", 120, 120, 8, shortage.Open},
	{"0011", "WL-030", 150, 150, 18, shortage.Open},
	{"0012", "WL-021", 40, 40, 15, shortage.Open},
	{"0013", "WL-001", 10000, 10000, 10, shortage.Open},
	{"0014", "WL-035", 100, 100, 15, shortage.Open},
	{"0015", "WL-003", 1000, 1000, 6, shortage.Open},
}

type plan struct {
	number, material string
	kind             shortage.MaterialKind
	qty, converted   int64
	suggested        int
}

var plans = []plan{
	{"0001", "WL-023", shortage.Made, 70, 0, 7},
	{"0002", "WL-018", shortage.Purchased, 180, 0, 4},
	{"0003", "WL-025", shortage.Purchased, 200, 0, 25},
	{"0004", "WL-015", shortage.Purchased, 100, 0, 6},
	{"0005", "WL-034", shortage.Purchased, 170, 0, 17},
	{"0006", "WL-019", shortage.Purchased, 160, 60, 4},
	{"0007", "WL-033", shortage.Purchased, 150, 0, 17},
}

type change struct {
	number, product, material string
	action                    shortage.ChangeAction
	effective                 int
}

var changes = []change{
	{"0001", "CP-001", "WL-006", shortage.Modified, -10},
	{"0002", "CP-002", "WL-010", shortage.Added, -5},
	{"0003", "CP-010", "WL-030", shortage.Added, 0},
	{"0003", "CP-010", "WL-031", shortage.Added, 0},
	{"0004", "CP-005", "WL-018", shortage.Added, -3},
	{"0005", "CP-012", "WL-038", shortage.Added, 20},
}

// delays are the days that past receipts took longer than the lead time,
// oldest first. Materials that are not listed get one of usualDelays.
var delays = map[string][]int{
	"WL-010": {}, "WL-018": {}, "WL-023": {}, "WL-029": {}, "WL-030": {}, "WL-038": {},
	"WL-014": {0, 4, 6, 5},
	"WL-020": {-1, 3, 2, 5},
	"WL-024": {0, 5, 7, 6},
	"WL-026": {5, 3},
	"WL-031": {-1},
	"WL-033": {-2, 4, 8, 6},
}

var usualDelays = [][]int{{0, -1, 1, 0}, {1, 0, 2, 1}, {-1, 2, 0, 1}, {0, 0, -2, 0}, {2, 2, -1, 1}}
