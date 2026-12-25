package hr

import (
	"cmp"
	"slices"

	"github.com/flipped-aurora/gin-vue-admin/server/service/integration/connectors/beisen"
)

// Values of Department.Problem.
const (
	Missing       = "missing"        // Beisen no longer returns it as a department
	ParentMissing = "parent_missing" // the way up to its company is broken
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
