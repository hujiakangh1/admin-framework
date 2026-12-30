package rdproject

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	model "github.com/flipped-aurora/gin-vue-admin/server/model/rdproject"
	"github.com/flipped-aurora/gin-vue-admin/server/service/integration/connectors/transport"
	"github.com/glebarez/sqlite"
	"github.com/golang-jwt/jwt/v5"
	"github.com/stretchr/testify/require"
	"github.com/xuri/excelize/v2"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

var why = Change{ApprovalNo: "A-1", Reason: "测试"}

type fixture struct {
	*Service
	t       *testing.T
	project uint
}

// Today is Wednesday 2026-12-30. P1 is active from 2026-11-01, managed by M1,
// with the members E1 and M1.
func setup(t *testing.T) *fixture {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	require.NoError(t, err)
	pool, err := db.DB()
	require.NoError(t, err)
	pool.SetMaxOpenConns(1)
	t.Cleanup(func() { _ = pool.Close() })
	require.NoError(t, db.AutoMigrate(&model.Person{}, &model.Setting{}, &model.Project{}, &model.ProjectMember{}, &model.ProjectPhase{}, &model.ProjectChange{}, &model.TimesheetLine{}, &model.TimesheetEvent{}, &model.MonthLock{}, &model.Adjustment{}))
	f := &fixture{Service: NewService(db), t: t}
	f.on("2026-12-30")
	require.NoError(t, f.SavePeople([]PersonInput{{"E1", "员工一", "研发一部", true}, {"M1", "经理一", "研发一部", true}, {"M2", "经理二", "研发二部", true}}, 1))
	require.NoError(t, f.SaveBenefitDepartments([]string{"生产部"}, 1))
	f.project, err = f.CreateProject(ProjectInput{Code: "P1", Name: "项目一", ManagerNo: "M1", StartDate: "2026-11-01", EndDate: "2027-06-30", Stage: model.StageDevelopment}, 1)
	require.NoError(t, err)
	require.NoError(t, f.SetStatus(f.phase(model.StatusActive, "2026-11-01"), 1))
	require.NoError(t, f.SaveMembers(f.members("E1", "M1"), 1))
	return f
}

func (f *fixture) on(date string) {
	day, err := time.ParseInLocation(dateLayout, date, beijing)
	require.NoError(f.t, err)
	f.now = func() time.Time { return day.Add(10 * time.Hour) }
}

func (f *fixture) phase(value, from string) PhaseInput {
	return PhaseInput{ProjectID: f.project, Value: value, EffectiveFrom: from, Change: why}
}

func (f *fixture) members(numbers ...string) MembersInput {
	in := MembersInput{ProjectID: f.project, Change: why}
	for _, no := range numbers {
		in.Members = append(in.Members, model.ProjectMember{EmployeeNo: no, StartDate: "2026-11-01"})
	}
	return in
}

func (f *fixture) p1() string { return projectKey(f.project) }

func (f *fixture) save(no, monday string, submit bool, lines ...LineInput) error {
	return f.SaveWeek(f.who(no), WeekInput{Monday: monday, Lines: lines, Submit: submit})
}

func (f *fixture) who(no string) model.Person {
	var person model.Person
	require.NoError(f.t, f.db.First(&person, "employee_no = ?", no).Error)
	return person
}

func (f *fixture) lines(no, monday string) []LineView {
	week, err := f.Week(f.who(no), monday)
	require.NoError(f.t, err)
	return week.Lines
}

func (f *fixture) review(r Reviewer, action, status string) error {
	items, err := f.Reviews(r, status)
	require.NoError(f.t, err)
	in := ReviewInput{Action: action, Status: status, Reason: "写错了"}
	for _, item := range items {
		in.Items = append(in.Items, struct {
			EmployeeNo string  `json:"employeeNo"`
			Monday     string  `json:"monday"`
			Target     string  `json:"target"`
			Hours      float64 `json:"hours"`
		}{item.EmployeeNo, item.Monday, item.Target, item.Hours})
	}
	return f.Review(r, in)
}

func refused(t *testing.T, err error, text string) {
	t.Helper()
	var shown Invalid
	require.ErrorAs(t, err, &shown)
	require.Contains(t, shown.Error(), text)
}

func TestSaveWeekRules(t *testing.T) {
	f := setup(t)
	const monday = "2026-12-28"
	line := func(date, target string, hours float64) LineInput {
		return LineInput{Date: date, Target: target, Hours: hours}
	}
	for _, c := range []struct {
		name, monday, text string
		lines              []LineInput
	}{
		{"not a monday", "2026-12-29", "不是周一", nil},
		{"quarter hour", monday, "0.5 小时", []LineInput{line("2026-12-28", f.p1(), 1.25)}},
		{"negative", monday, "负数", []LineInput{line("2026-12-28", f.p1(), -1)}},
		{"future", monday, "不能提前填", []LineInput{line("2026-12-31", f.p1(), 1)}},
		{"other week", monday, "不在这一周", []LineInput{line("2026-12-27", f.p1(), 1)}},
		{"too long", monday, "超过 24 小时", []LineInput{line("2026-12-28", f.p1(), 20), line("2026-12-28", "common", 4.5)}},
		{"twice", monday, "重复", []LineInput{line("2026-12-28", f.p1(), 1), line("2026-12-28", f.p1(), 1)}},
		{"unknown department", monday, "不可用", []LineInput{line("2026-12-28", "n:财务部", 1)}},
		{"unknown target", monday, "去向不正确", []LineInput{line("2026-12-28", "x", 1)}},
		{"other spelling", monday, "去向不正确", []LineInput{line("2026-12-28", "p:01", 1)}},
		{"unknown project", monday, "项目不存在", []LineInput{line("2026-12-28", "p:99", 1)}},
		{"nothing to submit", monday, "没有要提交", nil},
	} {
		t.Run(c.name, func(t *testing.T) { refused(t, f.save("E1", c.monday, true, c.lines...), c.text) })
	}
	refused(t, f.save("M2", monday, false, line("2026-12-28", f.p1(), 1)), "不是“P1 项目一”的成员")
	require.Empty(t, f.lines("E1", monday))

	require.NoError(t, f.save("E1", monday, false, line("2026-12-28", f.p1(), 7.5), line("2026-12-28", "n:生产部", 0.5), line("2026-12-29", "common", 8)))
	require.Len(t, f.lines("E1", monday), 3)
	require.NoError(t, f.save("E1", monday, false, line("2026-12-28", f.p1(), 6)))
	require.Equal(t, []LineView{{Date: "2026-12-28", Target: f.p1(), Label: "P1 项目一", Hours: 6, Status: model.LineDraft}}, f.lines("E1", monday))
}

func TestPausedDaysTakeNoHours(t *testing.T) {
	f := setup(t)
	require.NoError(t, f.SetStatus(f.phase(model.StatusPaused, "2026-12-29"), 1))
	refused(t, f.save("E1", "2026-12-28", false, LineInput{Date: "2026-12-29", Target: f.p1(), Hours: 1}), "不是进行中")
	require.NoError(t, f.save("E1", "2026-12-28", true, LineInput{Date: "2026-12-28", Target: f.p1(), Hours: 1}))
	week, err := f.Week(f.who("E1"), "")
	require.NoError(t, err)
	require.Equal(t, []string{"2026-12-28"}, week.Targets[0].Dates)

	require.NoError(t, f.SetStatus(f.phase(model.StatusActive, "2026-12-30"), 1))
	require.NoError(t, f.SetStatus(f.phase(model.StatusClosed, "2026-12-30"), 1))
	refused(t, f.SetStatus(f.phase(model.StatusActive, "2026-12-31"), 1), "不能从“结项”")
}

func TestProjectChangesMustNotContradictHours(t *testing.T) {
	f := setup(t)
	require.NoError(t, f.save("E1", "2026-12-28", true, LineInput{Date: "2026-12-29", Target: f.p1(), Hours: 1}))
	refused(t, f.SetStatus(f.phase(model.StatusPaused, "2026-12-29"), 1), "已有 1 条提交的工时")
	refused(t, f.SaveMembers(f.members("M1"), 1), "已有提交的工时")
	left := f.members("E1", "M1")
	left.Members[0].EndDate = "2026-12-29"
	require.NoError(t, f.SaveMembers(left, 1))
	require.NoError(t, f.SetStatus(f.phase(model.StatusPaused, "2026-12-30"), 1))

	detail, err := f.Project(f.project)
	require.NoError(t, err)
	require.Equal(t, model.StatusPaused, detail.Status)
	require.Equal(t, "status", detail.Changes[0].Kind)
	require.Equal(t, []string{"进行中", "暂停"}, []string{detail.Changes[0].Before, detail.Changes[0].After})
	require.Contains(t, detail.Changes[1].Before, "E1（2026-11-01 ～ 至今）")
	require.Contains(t, detail.Changes[1].After, "E1（2026-11-01 ～ 2026-12-29）")
}

func TestTreatment(t *testing.T) {
	f := setup(t)
	refused(t, f.SetTreatment(f.phase(model.TreatmentCapital, "2026-11-30"), 1), "本月 1 日")
	require.NoError(t, f.SetTreatment(f.phase(model.TreatmentCapital, "2026-12-15"), 1))
	refused(t, f.SetStage(f.phase(model.StageResearch, "2026-12-10"), 1), "资本化")
	require.NoError(t, f.SetStage(f.phase(model.StageResearch, "2026-12-20"), 1))
	refused(t, f.SetTreatment(f.phase(model.TreatmentCapital, "2026-12-25"), 1), "只有开发阶段")
	require.NoError(t, f.SetStage(f.phase(model.StageDevelopment, "2026-12-28"), 1))
	phases, err := loadTimeline(f.db)
	require.NoError(t, err)
	for date, want := range map[string]string{"2026-10-31": "", "2026-12-14": "expense", "2026-12-15": "capital", "2026-12-19": "capital", "2026-12-20": "expense", "2026-12-30": "expense"} {
		require.Equal(t, want, phases.at(f.project, model.PhaseTreatment, date), date)
	}
	refused(t, f.SetTreatment(PhaseInput{ProjectID: f.project, Value: model.TreatmentCapital, EffectiveFrom: "2026-12-29"}, 1), "变更原因")
}

func TestCreateAndUpdateProject(t *testing.T) {
	f := setup(t)
	in := ProjectInput{Code: "P1", Name: "重复", ManagerNo: "M2", StartDate: "2026-12-01", EndDate: "2026-12-31", Stage: model.StageResearch}
	_, err := f.CreateProject(in, 1)
	refused(t, err, "已经存在")
	in.Code, in.ManagerNo = "P2", "E9"
	_, err = f.CreateProject(in, 1)
	refused(t, err, "项目经理要先加入")
	in.ManagerNo = "M2"
	id, err := f.CreateProject(in, 1)
	require.NoError(t, err)
	refused(t, f.SetStatus(PhaseInput{ProjectID: id, Value: model.StatusActive, EffectiveFrom: "2026-12-01", Change: Change{Reason: "启动"}}, 1), "审批编号")

	in.ID, in.Change = id, why
	refused(t, f.UpdateProject(in, 1), "没有变化")
	in.Name, in.Budget = "新名称", 5000
	require.NoError(t, f.UpdateProject(in, 1))
	detail, err := f.Project(id)
	require.NoError(t, err)
	require.Len(t, detail.Changes, 3)
	require.Equal(t, "5000 元", detail.Changes[0].After)
	projects, err := f.Projects()
	require.NoError(t, err)
	require.Equal(t, "新名称", projects[0].Name)
	require.Equal(t, "经理二", projects[0].ManagerName)
}

func TestReview(t *testing.T) {
	f := setup(t)
	const monday = "2026-12-28"
	hours := LineInput{Date: monday, Target: f.p1(), Hours: 4}
	require.NoError(t, f.save("E1", monday, true, hours, LineInput{Date: monday, Target: "common", Hours: 2}))
	require.NoError(t, f.save("M1", monday, true, hours))
	changed := hours
	changed.Hours = 5
	refused(t, f.save("E1", monday, false, changed), "已提交或已锁定")
	require.NoError(t, f.save("E1", monday, false)) // submitted hours stay

	manager, admin := Reviewer{EmployeeNo: "M1"}, Reviewer{Admin: 1}
	items, err := f.Reviews(manager, model.LineSubmitted)
	require.NoError(t, err)
	require.Len(t, items, 1) // not their own and not the common hours
	require.Equal(t, "E1", items[0].EmployeeNo)
	other, err := f.Reviews(Reviewer{EmployeeNo: "M2"}, model.LineSubmitted)
	require.NoError(t, err)
	require.Empty(t, other)

	forged := ReviewInput{Action: "confirm", Status: model.LineSubmitted}
	add := func(no, target string, hours float64) ReviewInput {
		in := forged
		in.Items = append(in.Items, struct {
			EmployeeNo string  `json:"employeeNo"`
			Monday     string  `json:"monday"`
			Target     string  `json:"target"`
			Hours      float64 `json:"hours"`
		}{no, monday, target, hours})
		return in
	}
	refused(t, f.Review(manager, add("M1", f.p1(), 4)), "不能处理")
	refused(t, f.Review(manager, add("E1", "common", 2)), "不能处理")
	refused(t, f.Review(Reviewer{EmployeeNo: "M2"}, add("E1", f.p1(), 4)), "不能处理")
	refused(t, f.Review(manager, add("E1", f.p1(), 3)), "已有变化")

	require.NoError(t, f.review(manager, "confirm", model.LineSubmitted))
	require.NoError(t, f.review(manager, "return", model.LineConfirmed))
	var event model.TimesheetEvent
	require.NoError(t, f.db.Last(&event).Error)
	require.Equal(t, "2026-12-28 "+f.p1()+" 4 小时", event.Detail)
	require.Equal(t, "M1", event.Actor)
	require.Equal(t, "写错了", f.lines("E1", monday)[0].Reason)
	require.NoError(t, f.save("E1", monday, true, changed))
	require.NoError(t, f.review(admin, "confirm", model.LineSubmitted))
	progress, err := f.Progress("")
	require.NoError(t, err)
	require.Equal(t, []PersonWeek{
		{EmployeeNo: "E1", Name: "员工一", Department: "研发一部", Confirmed: 7},
		{EmployeeNo: "M1", Name: "经理一", Department: "研发一部", Confirmed: 4},
		{EmployeeNo: "M2", Name: "经理二", Department: "研发二部"},
	}, progress)
}

func TestMonthLockAdjustmentAndExport(t *testing.T) {
	f := setup(t)
	const monday = "2026-12-28" // the week ends in January
	require.NoError(t, f.SetTreatment(f.phase(model.TreatmentCapital, "2026-12-29"), 1))
	project := func(date string, hours float64) LineInput { return LineInput{Date: date, Target: f.p1(), Hours: hours} }
	require.NoError(t, f.save("E1", monday, true, LineInput{Date: monday, Target: f.p1(), Hours: 4, Note: "=1+1"}, project("2026-12-29", 6)))
	refused(t, f.LockMonth("2026-12", 1), "还没有结束")
	f.on("2027-01-02")
	refused(t, f.LockMonth("2026-12", 1), "2 条工时待确认")
	require.NoError(t, f.review(Reviewer{Admin: 1}, "confirm", model.LineSubmitted))
	// The person moves; the hours stay with the old department.
	require.NoError(t, f.SavePeople([]PersonInput{{"E1", "员工一", "研发二部", true}}, 1))

	month, err := f.Month("2026-12")
	require.NoError(t, err)
	require.Equal(t, 10.0, month.Confirmed)
	require.Equal(t, []string{"M1 经理一", "M2 经理二"}, month.Missing)
	adjust := AdjustmentInput{Month: "2027-01", WorkDate: monday, EmployeeNo: "E1", Target: f.p1(), Hours: -1, Reason: "多填"}
	refused(t, f.Adjust(adjust, 1), "还没有锁定")
	require.NoError(t, f.LockMonth("2026-12", 1))
	refused(t, f.LockMonth("2026-12", 1), "已经锁定")

	refused(t, f.save("E1", monday, false, project("2026-12-30", 1)), "已锁定")
	require.NoError(t, f.save("E1", monday, true, project(monday, 4).with("=1+1"), project("2027-01-01", 8)))
	confirmed, err := f.Reviews(Reviewer{Admin: 1}, model.LineConfirmed)
	require.NoError(t, err)
	require.Empty(t, confirmed)
	refused(t, f.SetStatus(f.phase(model.StatusPaused, "2026-12-31"), 1), "已锁定")

	require.NoError(t, f.Adjust(adjust, 1))
	adjust.Hours = -3.5
	refused(t, f.Adjust(adjust, 1), "已确认的 3 小时")
	adjust.Hours, adjust.Month = 1, "2026-12"
	refused(t, f.Adjust(adjust, 1), "已锁定")
	adjust.Hours, adjust.Month = 21.5, "2027-01"
	refused(t, f.Adjust(adjust, 1), "超过 24 小时")

	data, name, err := f.Export("2026-12")
	require.NoError(t, err)
	require.Equal(t, "研发工时-2026-12.xlsx", name)
	file, err := excelize.OpenReader(bytes.NewReader(data))
	require.NoError(t, err)
	rows, err := file.GetRows("明细")
	require.NoError(t, err)
	require.Equal(t, [][]string{
		{"E1", "员工一", "研发一部", monday, "项目", "P1", "项目一", "", "开发", "费用化", "4", "工时", "=1+1"},
		{"E1", "员工一", "研发一部", "2026-12-29", "项目", "P1", "项目一", "", "开发", "资本化", "6", "工时"},
	}, rows[1:])
	formula, err := file.GetCellFormula("明细", "M2")
	require.NoError(t, err)
	require.Empty(t, formula)
	summary, err := file.GetRows("汇总")
	require.NoError(t, err)
	require.Len(t, summary, 4)
	require.Equal(t, "10", summary[3][6])

	data, name, err = f.Export("2027-01") // the submitted hours are not in it
	require.NoError(t, err)
	require.Equal(t, "研发工时-2027-01-未锁定.xlsx", name)
	file, err = excelize.OpenReader(bytes.NewReader(data))
	require.NoError(t, err)
	rows, err = file.GetRows("明细")
	require.NoError(t, err)
	require.Equal(t, [][]string{{"E1", "员工一", "研发一部", monday, "项目", "P1", "项目一", "", "开发", "费用化", "-1", "调整", "多填"}}, rows[1:])
}

func (in LineInput) with(note string) LineInput { in.Note = note; return in }

func TestMondayOf(t *testing.T) {
	for date, want := range map[string]string{"2026-12-28": "2026-12-28", "2027-01-03": "2026-12-28", "2027-01-04": "2027-01-04"} {
		require.Equal(t, want, mondayOf(date))
	}
}

type fakeFeishu struct {
	number string
	err    error
}

func (f fakeFeishu) LoginURL(redirectURI, state string) string { return redirectURI + "?" + state }
func (f fakeFeishu) LoginOpenID(context.Context, string, string) (string, error) {
	return "ou_1", f.err
}
func (f fakeFeishu) EmployeeNumber(context.Context, string) (string, error) { return f.number, nil }

func TestLoginProblemNamesTheCode(t *testing.T) {
	refusal := func(code int) error { return &transport.Error{Code: code, Err: errors.New("secret details")} }
	require.Equal(t, "飞书登录没有完成，请把错误码 20002 告诉 IT", LoginProblem(refusal(20002)))
	require.Contains(t, LoginProblem(refusal(41050)), "通讯录权限范围不包含你")
	require.Contains(t, LoginProblem(errors.New("dial tcp 10.0.0.1")), "暂时连不上飞书")
	require.NotContains(t, LoginProblem(errors.New("dial tcp 10.0.0.1")), "10.0.0.1")
}

func TestLogin(t *testing.T) {
	f := setup(t)
	const back = "https://admin.example.com/timesheet"
	login := func(number string) *Login {
		l, err := NewLogin(f.Service, fakeFeishu{number: number}, "admin-key")
		require.NoError(t, err)
		return l
	}
	for _, address := range []string{"https://admin.example.com/login", "javascript:alert(1)", "/timesheet", back + "?a=1", "https://u@admin.example.com/timesheet"} {
		_, err := login("E1").URL(address, "0123456789abcdef")
		refused(t, err, "登录地址不正确")
	}
	_, err := login("E1").URL(back, "short")
	refused(t, err, "登录参数")
	for number, text := range map[string]string{"": "没有读到你的工号", "E9": "不在研发人员名单"} {
		_, err := login(number).SignIn(context.Background(), "c", back)
		refused(t, err, text)
	}

	l := login(" E1 ")
	token, err := l.SignIn(context.Background(), "c", back)
	require.NoError(t, err)
	person, err := l.Person(token)
	require.NoError(t, err)
	require.Equal(t, "E1", person.EmployeeNo)

	// Neither key accepts a token of the other.
	_, err = jwt.Parse(token, func(*jwt.Token) (any, error) { return []byte("admin-key"), nil }, jwt.WithTimeFunc(f.now))
	require.ErrorIs(t, err, jwt.ErrTokenSignatureInvalid)
	forged, err := jwt.NewWithClaims(jwt.SigningMethodHS256, jwt.MapClaims{"sub": "E1", "aud": loginAudience, "exp": f.now().Add(time.Hour).Unix()}).SignedString([]byte("admin-key"))
	require.NoError(t, err)
	_, err = l.Person(forged)
	require.ErrorIs(t, err, ErrSignedOut)

	require.NoError(t, f.SavePeople([]PersonInput{{"E1", "员工一", "研发一部", false}}, 1))
	_, err = l.Person(token)
	require.ErrorIs(t, err, ErrSignedOut)
	require.NoError(t, f.SavePeople([]PersonInput{{"E1", "员工一", "研发一部", true}}, 1))
	start := f.now()
	f.now = func() time.Time { return start.Add(loginLife + time.Minute) }
	_, err = l.Person(token)
	require.ErrorIs(t, err, ErrSignedOut)
	_, err = NewLogin(f.Service, nil, "")
	require.Error(t, err)
}

func TestSavePeopleIsAllOrNothing(t *testing.T) {
	f := setup(t)
	refused(t, f.SavePeople([]PersonInput{{"E5", "员工五", "研发一部", true}, {"E6", "", "研发一部", true}}, 1), "第 2 人：请填写姓名")
	refused(t, f.SavePeople([]PersonInput{{"E5", "员工五", "研发一部", true}, {"E5", "员工五", "研发一部", true}}, 1), "重复")
	people, err := f.People()
	require.NoError(t, err)
	require.Len(t, people, 3, fmt.Sprint(people))
}
