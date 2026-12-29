// Package rdproject holds the tables of R&D projects and timesheets. Dates are
// "2006-01-02" texts in Beijing time and hours are whole half hours.
package rdproject

import "time"

const (
	PhaseStatus    = "status"
	PhaseStage     = "stage"
	PhaseTreatment = "treatment"

	StatusDraft     = "draft"
	StatusApproving = "approving"
	StatusActive    = "active"
	StatusPaused    = "paused"
	StatusClosed    = "closed"

	StageResearch    = "research"
	StageDevelopment = "development"

	TreatmentExpense = "expense"
	TreatmentCapital = "capital"

	CategoryProject = "project"
	CategoryCommon  = "common"
	CategoryNonRD   = "non_rd"

	LineDraft     = "draft"
	LineSubmitted = "submitted"
	LineConfirmed = "confirmed"
	LineReturned  = "returned"
)

// Person may fill in timesheets while enabled.
type Person struct {
	ID         uint      `gorm:"primarykey" json:"id"`
	EmployeeNo string    `gorm:"size:64;uniqueIndex;not null;comment:工号" json:"employeeNo"`
	Name       string    `gorm:"size:64;not null;comment:姓名" json:"name"`
	Department string    `gorm:"size:64;not null;comment:部门" json:"department"`
	Enabled    bool      `gorm:"not null;comment:是否可以填工时" json:"enabled"`
	UpdatedBy  uint      `gorm:"comment:操作人" json:"-"`
	UpdatedAt  time.Time `json:"updatedAt"`
}

func (Person) TableName() string { return "rd_people" }

// Setting has the single row 1. Every write locks it first, so writes of this
// module run one after another.
type Setting struct {
	ID                 uint      `gorm:"primarykey;autoIncrement:false" json:"-"`
	BenefitDepartments string    `gorm:"type:text;comment:受益部门，每行一个" json:"-"`
	UpdatedBy          uint      `json:"-"`
	UpdatedAt          time.Time `json:"-"`
}

func (Setting) TableName() string { return "rd_settings" }

type Project struct {
	ID         uint      `gorm:"primarykey" json:"id"`
	Code       string    `gorm:"size:64;uniqueIndex;not null;comment:项目编号" json:"code"`
	Name       string    `gorm:"size:128;not null;comment:项目名称" json:"name"`
	ManagerNo  string    `gorm:"size:64;index;not null;comment:项目经理工号" json:"managerNo"`
	Scope      string    `gorm:"type:text;comment:范围" json:"scope"`
	Budget     int64     `gorm:"not null;comment:预算（元）" json:"budget"`
	StartDate  string    `gorm:"size:10;not null;comment:开始日期" json:"startDate"`
	EndDate    string    `gorm:"size:10;not null;comment:计划结束日期" json:"endDate"`
	ApprovalNo string    `gorm:"size:64;comment:立项审批编号" json:"approvalNo"`
	CreatedAt  time.Time `json:"createdAt"`
	UpdatedAt  time.Time `json:"updatedAt"`
}

func (Project) TableName() string { return "rd_projects" }

type ProjectMember struct {
	ID         uint   `gorm:"primarykey" json:"-"`
	ProjectID  uint   `gorm:"uniqueIndex:idx_rd_member;not null" json:"-"`
	EmployeeNo string `gorm:"size:64;uniqueIndex:idx_rd_member;index;not null" json:"employeeNo"`
	StartDate  string `gorm:"size:10;not null;comment:加入日期" json:"startDate"`
	EndDate    string `gorm:"size:10;not null;comment:退出日期，空为未退出" json:"endDate"`
}

func (ProjectMember) TableName() string { return "rd_project_members" }

// ProjectPhase says that a project has this status, stage or treatment from
// EffectiveFrom until the next row of the same kind.
type ProjectPhase struct {
	ID            uint   `gorm:"primarykey" json:"-"`
	ProjectID     uint   `gorm:"uniqueIndex:idx_rd_phase;not null" json:"-"`
	Kind          string `gorm:"size:16;uniqueIndex:idx_rd_phase;not null" json:"kind"`
	EffectiveFrom string `gorm:"size:10;uniqueIndex:idx_rd_phase;not null" json:"effectiveFrom"`
	Value         string `gorm:"size:16;not null" json:"value"`
}

func (ProjectPhase) TableName() string { return "rd_project_phases" }

// ProjectChange is never updated or deleted.
type ProjectChange struct {
	ID            uint      `gorm:"primarykey" json:"id"`
	ProjectID     uint      `gorm:"index;not null" json:"-"`
	Kind          string    `gorm:"size:16;not null;comment:变更类型" json:"kind"`
	Before        string    `gorm:"column:before_value;type:text" json:"before"`
	After         string    `gorm:"column:after_value;type:text" json:"after"`
	EffectiveFrom string    `gorm:"size:10" json:"effectiveFrom"`
	ApprovalNo    string    `gorm:"size:64" json:"approvalNo"`
	Reason        string    `gorm:"size:500" json:"reason"`
	OperatorID    uint      `json:"operatorId"`
	CreatedAt     time.Time `json:"createdAt"`
}

func (ProjectChange) TableName() string { return "rd_project_changes" }

type TimesheetLine struct {
	ID         uint   `gorm:"primarykey"`
	EmployeeNo string `gorm:"size:64;uniqueIndex:idx_rd_line;not null"`
	WorkDate   string `gorm:"size:10;uniqueIndex:idx_rd_line;index;not null"`
	Target     string `gorm:"size:80;uniqueIndex:idx_rd_line;not null;comment:去向"`
	Category   string `gorm:"size:16;not null"`
	ProjectID  uint   `gorm:"index;not null"`
	Benefit    string `gorm:"size:64;comment:受益部门"`
	HalfHours  int    `gorm:"not null;comment:半小时数"`
	Note       string `gorm:"size:200"`
	Status     string `gorm:"size:16;index;not null"`
	// Department is the one of the person when the line was submitted.
	Department   string `gorm:"size:64"`
	ReturnReason string `gorm:"size:200"`
	SubmittedAt  *time.Time
	DecidedAt    *time.Time
	DecidedBy    string `gorm:"size:80"`
	CreatedAt    time.Time
	UpdatedAt    time.Time
}

func (TimesheetLine) TableName() string { return "rd_timesheet_lines" }

// TimesheetEvent is never updated or deleted.
type TimesheetEvent struct {
	ID         uint   `gorm:"primarykey"`
	EmployeeNo string `gorm:"size:64;index:idx_rd_event;not null"`
	WeekStart  string `gorm:"size:10;index:idx_rd_event;not null"`
	Action     string `gorm:"size:16;not null"`
	Target     string `gorm:"size:80"`
	Detail     string `gorm:"type:text;comment:当时的工时"`
	Reason     string `gorm:"size:200"`
	Actor      string `gorm:"size:80;not null"`
	CreatedAt  time.Time
}

func (TimesheetEvent) TableName() string { return "rd_timesheet_events" }

type MonthLock struct {
	Month     string    `gorm:"primarykey;size:7" json:"month"`
	LockedBy  uint      `json:"-"`
	CreatedAt time.Time `json:"lockedAt"`
}

func (MonthLock) TableName() string { return "rd_month_locks" }

// Adjustment corrects a day of a locked month and counts in Month.
type Adjustment struct {
	ID         uint   `gorm:"primarykey"`
	Month      string `gorm:"size:7;index;not null;comment:记入的月份"`
	WorkDate   string `gorm:"size:10;index;not null;comment:原日期"`
	EmployeeNo string `gorm:"size:64;index;not null"`
	Target     string `gorm:"size:80;not null"`
	Category   string `gorm:"size:16;not null"`
	ProjectID  uint   `gorm:"index;not null"`
	Benefit    string `gorm:"size:64"`
	HalfHours  int    `gorm:"not null;comment:增减的半小时数"`
	Department string `gorm:"size:64"`
	Reason     string `gorm:"size:200;not null"`
	OperatorID uint
	CreatedAt  time.Time
}

func (Adjustment) TableName() string { return "rd_adjustments" }
