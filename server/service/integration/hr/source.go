package hr

import (
	"cmp"
	"slices"
	"time"

	"github.com/flipped-aurora/gin-vue-admin/server/service/integration/connectors/beisen"
)

// Values of Problem.
const (
	Missing       = "missing"        // Beisen does not return it (as a department)
	ParentMissing = "parent_missing" // the way up to its company is broken
	StatusUnknown = "status_unknown" // not known as at work nor as having left
	LeaveDate     = "leave_date"     // left without a last day of work
)

// Department is what a task stores about one Beisen department.
type Department struct {
	OID       int64  `json:"oid"`
	Code      string `json:"code"`
	Name      string `json:"name"`
	ParentOID int64  `json:"parentOid"` // the next real department above, 0 for none
	// Companies are the codes of the companies above, nearest first.
	Companies []string `json:"companies"`
	Active    bool     `json:"active"`
	Problem   string   `json:"problem,omitempty"`
}

// Position is what a task stores about one Beisen position in one department.
type Position struct {
	DepartmentOID int64  `json:"departmentOid"`
	PositionOID   string `json:"positionOid"`
	Name          string `json:"name"`
	Active        bool   `json:"active"`
	Problem       string `json:"problem,omitempty"`
}

// Employee is what a task stores about one person. Of those who are not at work
// any more it keeps no more than the ID.
type Employee struct {
	UserID        int64  `json:"userId"`
	Number        string `json:"number,omitempty"`
	Name          string `json:"name,omitempty"`
	DepartmentOID int64  `json:"departmentOid,omitempty"` // 0 outside every department
	PositionOID   string `json:"positionOid,omitempty"`
	StartDate     string `json:"startDate,omitempty"` // of the current employment
	Active        bool   `json:"active"`
	// These two become due some time after the last day of work.
	AccountDue bool   `json:"accountDue,omitempty"`
	ArchiveDue bool   `json:"archiveDue,omitempty"`
	Problem    string `json:"problem,omitempty"`
	Status     string `json:"status,omitempty"` // only for StatusUnknown
}

// Departments lists the departments, parents before their children. Companies
// and virtual organizations are left out; children of a virtual organization
// move up.
func Departments(organizations []beisen.Organization, companyTypes []string) []Department {
	byID := make(map[int64]beisen.Organization, len(organizations))
	for _, o := range organizations {
		byID[o.OID] = o
	}
	isCompany := func(o beisen.Organization) bool { return slices.Contains(companyTypes, o.BroadType) }

	var departments []Department
	depth := map[int64]int{}
	for _, o := range organizations {
		if isCompany(o) || o.Virtual {
			continue
		}
		d := Department{OID: o.OID, Code: o.Code, Name: o.Name, Active: o.Active}
		inCompany := false
		seen := map[int64]bool{o.OID: true}
		for id := o.ParentOID; id != 0; {
			parent, found := byID[id]
			if !found || seen[id] {
				if !inCompany {
					d.Problem, d.ParentOID = ParentMissing, 0
				}
				break
			}
			seen[id] = true
			switch {
			case isCompany(parent):
				inCompany = true
				if parent.Code != "" {
					d.Companies = append(d.Companies, parent.Code)
				}
			case !parent.Virtual:
				depth[o.OID]++
				if !inCompany && d.ParentOID == 0 {
					d.ParentOID = parent.OID
				}
			}
			id = parent.ParentOID
		}
		departments = append(departments, d)
	}
	slices.SortStableFunc(departments, func(a, b Department) int { return cmp.Compare(depth[a.OID], depth[b.OID]) })
	return departments
}

// departmentFinder returns a function that tells which real department an
// organization counts for: a virtual one for the department above it. It
// returns 0 outside every department.
func departmentFinder(organizations []beisen.Organization, companyTypes []string) func(oid int64) int64 {
	byID := make(map[int64]beisen.Organization, len(organizations))
	for _, o := range organizations {
		byID[o.OID] = o
	}
	return func(oid int64) int64 {
		for range len(organizations) { // ends a circle
			o, found := byID[oid]
			switch {
			case !found || slices.Contains(companyTypes, o.BroadType):
				return 0
			case !o.Virtual:
				return oid
			}
			oid = o.ParentOID
		}
		return 0
	}
}

// AtWork turns the people at work into what a task stores about them.
func AtWork(organizations []beisen.Organization, people []beisen.Employee, companyTypes []string) []Employee {
	departmentOf := departmentFinder(organizations, companyTypes)
	employees := make([]Employee, 0, len(people))
	for _, person := range people {
		e := Employee{
			UserID: person.UserID, Number: person.JobNumber, Name: person.Name, Active: true,
			DepartmentOID: departmentOf(person.DepartmentOID), PositionOID: person.PositionOID,
		}
		if !person.StartDate.IsZero() {
			e.StartDate = person.StartDate.Format(time.DateOnly)
		}
		employees = append(employees, e)
	}
	return employees
}

// UsedPositions lists the positions that somebody holds, without their names.
// Whoever is in a virtual organization counts for the department above it.
// People without a position or outside every department add nothing.
func UsedPositions(organizations []beisen.Organization, employees []beisen.Employee, companyTypes []string) []Position {
	departmentOf := departmentFinder(organizations, companyTypes)
	var positions []Position
	seen := map[Position]bool{}
	for _, e := range employees {
		p := Position{DepartmentOID: departmentOf(e.DepartmentOID), PositionOID: e.PositionOID, Active: true}
		if p.DepartmentOID == 0 || p.PositionOID == "" || seen[p] {
			continue
		}
		seen[p] = true
		positions = append(positions, p)
	}
	return positions
}
