package rdproject

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	model "github.com/flipped-aurora/gin-vue-admin/server/model/rdproject"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

var (
	labels = map[string]string{
		model.StatusDraft: "草稿", model.StatusApproving: "审批中", model.StatusActive: "进行中",
		model.StatusPaused: "暂停", model.StatusClosed: "结项",
		model.StageResearch: "研究", model.StageDevelopment: "开发",
		model.TreatmentExpense: "费用化", model.TreatmentCapital: "资本化",
	}
	nextStatus = map[string][]string{
		model.StatusDraft:     {model.StatusApproving, model.StatusActive},
		model.StatusApproving: {model.StatusDraft, model.StatusActive},
		model.StatusActive:    {model.StatusPaused, model.StatusClosed},
		model.StatusPaused:    {model.StatusActive, model.StatusClosed},
	}
	// counted are the lines that a project change must not contradict.
	counted = []string{model.LineSubmitted, model.LineConfirmed}
)

type ProjectView struct {
	model.Project
	ManagerName string `json:"managerName"`
	Status      string `json:"status"`
	Stage       string `json:"stage"`
	Treatment   string `json:"treatment"`
}

type MemberView struct {
	model.ProjectMember
	Name string `json:"name"`
}

type ProjectDetail struct {
	ProjectView
	Members []MemberView          `json:"members"`
	Phases  []model.ProjectPhase  `json:"phases"`
	Changes []model.ProjectChange `json:"changes"`
}

// Change explains why a project is changed.
type Change struct {
	ApprovalNo string `json:"approvalNo"`
	Reason     string `json:"reason"`
}

func (c *Change) check() error {
	if err := text(&c.ApprovalNo, "审批编号", 64, false); err != nil {
		return err
	}
	return text(&c.Reason, "变更原因", 500, true)
}

type ProjectInput struct {
	ID        uint   `json:"id"`
	Code      string `json:"code"` // cannot be changed later
	Name      string `json:"name"`
	ManagerNo string `json:"managerNo"`
	Scope     string `json:"scope"`
	Budget    int64  `json:"budget"`
	StartDate string `json:"startDate"`
	EndDate   string `json:"endDate"`
	Stage     string `json:"stage"` // only read when the project is created
	Change
}

func (in *ProjectInput) check() error {
	for _, err := range []error{
		text(&in.Name, "项目名称", 128, true),
		text(&in.ManagerNo, "项目经理", 64, true),
		text(&in.Scope, "项目范围", 5000, false),
		checkDate(in.StartDate, "开始日期"),
		checkDate(in.EndDate, "计划结束日期"),
	} {
		if err != nil {
			return err
		}
	}
	if in.EndDate < in.StartDate {
		return invalid("计划结束日期不能早于开始日期")
	}
	if in.Budget < 0 {
		return invalid("预算不能是负数")
	}
	return nil
}

// Projects returns all of them, newest first. There are at most some hundreds.
func (s *Service) Projects() ([]ProjectView, error) {
	var projects []model.Project
	if err := s.db.Order("id DESC").Find(&projects).Error; err != nil {
		return nil, err
	}
	return s.views(projects)
}

func (s *Service) views(projects []model.Project) ([]ProjectView, error) {
	phases, err := loadTimeline(s.db)
	if err != nil {
		return nil, err
	}
	people, err := s.people(s.db)
	if err != nil {
		return nil, err
	}
	today := s.today()
	views := []ProjectView{}
	for _, project := range projects {
		now := func(kind string) string {
			if value := phases.at(project.ID, kind, today); value != "" {
				return value
			}
			return phases[project.ID][kind][0].Value // starts later
		}
		views = append(views, ProjectView{
			Project: project, ManagerName: people[project.ManagerNo].Name,
			Status: now(model.PhaseStatus), Stage: now(model.PhaseStage), Treatment: now(model.PhaseTreatment),
		})
	}
	return views, nil
}

func (s *Service) Project(id uint) (ProjectDetail, error) {
	detail := ProjectDetail{Members: []MemberView{}, Phases: []model.ProjectPhase{}, Changes: []model.ProjectChange{}}
	project, err := findProject(s.db, id)
	if err != nil {
		return detail, err
	}
	views, err := s.views([]model.Project{project})
	if err != nil {
		return detail, err
	}
	detail.ProjectView = views[0]
	people, err := s.people(s.db)
	if err != nil {
		return detail, err
	}
	var members []model.ProjectMember
	if err := s.db.Where("project_id = ?", id).Order("employee_no").Find(&members).Error; err != nil {
		return detail, err
	}
	for _, member := range members {
		detail.Members = append(detail.Members, MemberView{ProjectMember: member, Name: people[member.EmployeeNo].Name})
	}
	if err := s.db.Where("project_id = ?", id).Order("kind, effective_from").Find(&detail.Phases).Error; err != nil {
		return detail, err
	}
	return detail, s.db.Where("project_id = ?", id).Order("id DESC").Find(&detail.Changes).Error
}

func findProject(tx *gorm.DB, id uint) (model.Project, error) {
	var project model.Project
	err := tx.First(&project, id).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		err = invalid("项目不存在，请刷新页面")
	}
	return project, err
}

func (s *Service) checkManager(tx *gorm.DB, employeeNo string) error {
	people, err := s.people(tx)
	if err == nil && !people[employeeNo].Enabled {
		err = invalid("项目经理要先加入“研发人员”并启用")
	}
	return err
}

func (s *Service) CreateProject(in ProjectInput, operator uint) (uint, error) {
	if err := text(&in.Code, "项目编号", 64, true); err != nil {
		return 0, err
	}
	if err := in.check(); err != nil {
		return 0, err
	}
	if err := text(&in.ApprovalNo, "审批编号", 64, false); err != nil {
		return 0, err
	}
	if in.Stage != model.StageResearch && in.Stage != model.StageDevelopment {
		return 0, invalid("请选择项目阶段")
	}
	project := model.Project{Code: in.Code, Name: in.Name, ManagerNo: in.ManagerNo, Scope: in.Scope, Budget: in.Budget, StartDate: in.StartDate, EndDate: in.EndDate, ApprovalNo: in.ApprovalNo}
	err := s.write(func(tx *gorm.DB) error {
		if err := s.checkManager(tx, in.ManagerNo); err != nil {
			return err
		}
		var same int64
		if err := tx.Model(&model.Project{}).Where("code = ?", in.Code).Count(&same).Error; err != nil {
			return err
		}
		if same > 0 {
			return invalid("项目编号 %s 已经存在", in.Code)
		}
		if err := tx.Create(&project).Error; err != nil {
			return err
		}
		phases := []model.ProjectPhase{}
		for kind, value := range map[string]string{model.PhaseStatus: model.StatusDraft, model.PhaseStage: in.Stage, model.PhaseTreatment: model.TreatmentExpense} {
			phases = append(phases, model.ProjectPhase{ProjectID: project.ID, Kind: kind, EffectiveFrom: in.StartDate, Value: value})
		}
		if err := tx.Create(&phases).Error; err != nil {
			return err
		}
		return tx.Create(&model.ProjectChange{ProjectID: project.ID, Kind: "create", After: in.Name, ApprovalNo: in.ApprovalNo, OperatorID: operator}).Error
	})
	return project.ID, err
}

// UpdateProject records one change per kind that differs. The start date is
// fixed, because the phases begin there.
func (s *Service) UpdateProject(in ProjectInput, operator uint) error {
	if err := in.check(); err != nil {
		return err
	}
	if err := in.Change.check(); err != nil {
		return err
	}
	return s.write(func(tx *gorm.DB) error {
		old, err := findProject(tx, in.ID)
		if err != nil {
			return err
		}
		if in.StartDate != old.StartDate {
			return invalid("开始日期不能修改")
		}
		if in.ManagerNo != old.ManagerNo {
			if err := s.checkManager(tx, in.ManagerNo); err != nil {
				return err
			}
		}
		changes := []model.ProjectChange{}
		for _, field := range []struct{ kind, before, after string }{
			{"name", old.Name, in.Name},
			{"manager", old.ManagerNo, in.ManagerNo},
			{"scope", old.Scope, in.Scope},
			{"budget", fmt.Sprintf("%d 元", old.Budget), fmt.Sprintf("%d 元", in.Budget)},
			{"schedule", old.EndDate, in.EndDate},
		} {
			if field.before != field.after {
				changes = append(changes, model.ProjectChange{ProjectID: old.ID, Kind: field.kind, Before: field.before, After: field.after, ApprovalNo: in.ApprovalNo, Reason: in.Reason, OperatorID: operator})
			}
		}
		if len(changes) == 0 {
			return invalid("内容没有变化")
		}
		if err := tx.Create(&changes).Error; err != nil {
			return err
		}
		return tx.Model(&old).Updates(map[string]any{"name": in.Name, "manager_no": in.ManagerNo, "scope": in.Scope, "budget": in.Budget, "end_date": in.EndDate}).Error
	})
}

type MembersInput struct {
	ProjectID uint                  `json:"projectId"`
	Members   []model.ProjectMember `json:"members"`
	Change
}

// SaveMembers replaces the members of a project.
func (s *Service) SaveMembers(in MembersInput, operator uint) error {
	if err := in.Change.check(); err != nil {
		return err
	}
	if len(in.Members) > 500 {
		return invalid("一个项目最多 500 名成员")
	}
	return s.write(func(tx *gorm.DB) error {
		project, err := findProject(tx, in.ProjectID)
		if err != nil {
			return err
		}
		people, err := s.people(tx)
		if err != nil {
			return err
		}
		next := map[string]model.ProjectMember{}
		for i := range in.Members {
			member := &in.Members[i]
			member.ProjectID = project.ID
			if _, ok := people[member.EmployeeNo]; !ok {
				return invalid("工号 %s 不在“研发人员”里", member.EmployeeNo)
			}
			if _, ok := next[member.EmployeeNo]; ok {
				return invalid("成员 %s 重复", member.EmployeeNo)
			}
			if err := checkDate(member.StartDate, "加入日期"); err != nil {
				return err
			}
			if member.EndDate != "" {
				if err := checkDate(member.EndDate, "退出日期"); err != nil {
					return err
				}
				if member.EndDate < member.StartDate {
					return invalid("成员 %s 的退出日期不能早于加入日期", member.EmployeeNo)
				}
			}
			next[member.EmployeeNo] = *member
		}
		var lines []model.TimesheetLine
		if err := tx.Where("project_id = ? AND status IN ?", project.ID, counted).Order("work_date").Find(&lines).Error; err != nil {
			return err
		}
		for _, line := range lines {
			if !isMember(next[line.EmployeeNo], line.WorkDate) {
				return invalid("成员 %s 在 %s 已有提交的工时，不能把这一天排除在外", line.EmployeeNo, line.WorkDate)
			}
		}
		var old []model.ProjectMember
		if err := tx.Where("project_id = ?", project.ID).Find(&old).Error; err != nil {
			return err
		}
		before, after := membersText(old), membersText(in.Members)
		if before == after {
			return invalid("内容没有变化")
		}
		if err := tx.Where("project_id = ?", project.ID).Delete(&model.ProjectMember{}).Error; err != nil {
			return err
		}
		if len(in.Members) > 0 {
			if err := tx.Create(&in.Members).Error; err != nil {
				return err
			}
		}
		return tx.Create(&model.ProjectChange{ProjectID: project.ID, Kind: "members", Before: before, After: after, ApprovalNo: in.ApprovalNo, Reason: in.Reason, OperatorID: operator}).Error
	})
}

func isMember(member model.ProjectMember, date string) bool {
	return member.EmployeeNo != "" && member.StartDate <= date && (member.EndDate == "" || date <= member.EndDate)
}

func membersText(members []model.ProjectMember) string {
	lines := make([]string, 0, len(members))
	for _, member := range members {
		end := member.EndDate
		if end == "" {
			end = "至今"
		}
		lines = append(lines, fmt.Sprintf("%s（%s ～ %s）", member.EmployeeNo, member.StartDate, end))
	}
	slices.Sort(lines)
	return strings.Join(lines, "\n")
}

type PhaseInput struct {
	ProjectID     uint   `json:"projectId"`
	Value         string `json:"value"`
	EffectiveFrom string `json:"effectiveFrom"`
	Change
}

func (s *Service) SetStatus(in PhaseInput, operator uint) error {
	return s.setPhase(in, model.PhaseStatus, operator, func(tx *gorm.DB, project model.Project, phases timeline) error {
		current := phases.latest(project.ID, model.PhaseStatus).Value
		if !slices.Contains(nextStatus[current], in.Value) {
			return invalid("项目不能从“%s”改为“%s”", labels[current], labels[in.Value])
		}
		if in.Value == model.StatusActive {
			if in.ApprovalNo == "" && project.ApprovalNo == "" {
				return invalid("改为“进行中”要填写审批编号")
			}
			if project.ApprovalNo == "" {
				return tx.Model(&project).Update("approval_no", in.ApprovalNo).Error
			}
			return nil
		}
		var lines int64
		if err := tx.Model(&model.TimesheetLine{}).Where("project_id = ? AND work_date >= ? AND status IN ?", project.ID, in.EffectiveFrom, counted).Count(&lines).Error; err != nil {
			return err
		}
		if lines > 0 {
			return invalid("%s 及以后已有 %d 条提交的工时，请改生效日，或先退回这些工时", in.EffectiveFrom, lines)
		}
		return nil
	})
}

func (s *Service) SetStage(in PhaseInput, operator uint) error {
	return s.setPhase(in, model.PhaseStage, operator, func(tx *gorm.DB, project model.Project, phases timeline) error {
		if in.Value != model.StageResearch && in.Value != model.StageDevelopment {
			return invalid("请选择项目阶段")
		}
		treatment := phases.latest(project.ID, model.PhaseTreatment)
		if in.Value != model.StageResearch || treatment.Value != model.TreatmentCapital {
			return nil
		}
		// Research is always expensed, and must not turn back by itself later.
		if in.EffectiveFrom < treatment.EffectiveFrom {
			return invalid("项目从 %s 起资本化，研究阶段的生效日不能更早", treatment.EffectiveFrom)
		}
		auto := in
		auto.Reason = "改为研究阶段，自动费用化"
		return savePhase(tx, auto, model.PhaseTreatment, model.TreatmentCapital, model.TreatmentExpense, operator)
	})
}

// SetTreatment is the decision of finance.
func (s *Service) SetTreatment(in PhaseInput, operator uint) error {
	return s.setPhase(in, model.PhaseTreatment, operator, func(_ *gorm.DB, project model.Project, phases timeline) error {
		switch in.Value {
		case model.TreatmentExpense:
			return nil
		case model.TreatmentCapital:
		default:
			return invalid("请选择核算方式")
		}
		if in.EffectiveFrom < s.today()[:7]+"-01" {
			return invalid("以前月份已费用化的支出不能改为资本化，生效日最早为本月 1 日")
		}
		if phases.at(project.ID, model.PhaseStage, in.EffectiveFrom) != model.StageDevelopment || phases.latest(project.ID, model.PhaseStage).Value != model.StageDevelopment {
			return invalid("只有开发阶段才能资本化")
		}
		return nil
	})
}

func (s *Service) setPhase(in PhaseInput, kind string, operator uint, check func(*gorm.DB, model.Project, timeline) error) error {
	if err := checkDate(in.EffectiveFrom, "生效日"); err != nil {
		return err
	}
	if err := in.Change.check(); err != nil {
		return err
	}
	return s.write(func(tx *gorm.DB) error {
		project, err := findProject(tx, in.ProjectID)
		if err != nil {
			return err
		}
		phases, err := loadTimeline(tx, project.ID)
		if err != nil {
			return err
		}
		latest := phases.latest(project.ID, kind)
		switch locked, err := isLocked(tx, in.EffectiveFrom); {
		case err != nil:
			return err
		case locked:
			return invalid("%s 已锁定，生效日要在之后的月份", in.EffectiveFrom[:7])
		case in.EffectiveFrom < latest.EffectiveFrom:
			return invalid("生效日不能早于上一次变更的 %s", latest.EffectiveFrom)
		case in.Value == latest.Value:
			return invalid("内容没有变化")
		}
		if err := check(tx, project, phases); err != nil {
			return err
		}
		return savePhase(tx, in, kind, latest.Value, in.Value, operator)
	})
}

func savePhase(tx *gorm.DB, in PhaseInput, kind, before, after string, operator uint) error {
	row := model.ProjectPhase{ProjectID: in.ProjectID, Kind: kind, EffectiveFrom: in.EffectiveFrom, Value: after}
	if err := tx.Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "project_id"}, {Name: "kind"}, {Name: "effective_from"}},
		DoUpdates: clause.AssignmentColumns([]string{"value"}),
	}).Create(&row).Error; err != nil {
		return err
	}
	return tx.Create(&model.ProjectChange{ProjectID: in.ProjectID, Kind: kind, Before: labels[before], After: labels[after], EffectiveFrom: in.EffectiveFrom, ApprovalNo: in.ApprovalNo, Reason: in.Reason, OperatorID: operator}).Error
}
