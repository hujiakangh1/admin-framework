package beisen

import (
	"bytes"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"github.com/flipped-aurora/gin-vue-admin/server/service/integration/connectors/transport"
)

const activeStatus = "1"

// Code is a coded value that Beisen sends as a number, a string or null.
type Code string

func (c *Code) UnmarshalJSON(raw []byte) error {
	raw = bytes.TrimSpace(raw)
	if bytes.Equal(raw, []byte("null")) {
		*c = ""
		return nil
	}
	if len(raw) > 0 && raw[0] == '"' {
		var text string
		if err := json.Unmarshal(raw, &text); err != nil {
			return err
		}
		*c = Code(strings.TrimSpace(text))
		return nil
	}
	var number json.Number
	if json.Unmarshal(raw, &number) != nil {
		return errors.New("invalid coded value")
	}
	*c = Code(number.String())
	return nil
}

// Date is a day in China time. Null, empty and year 1 are the zero value.
type Date time.Time

var dateLayouts = []string{"2006-1-2", "2006-1-2T15:04:05", "2006-1-2 15:04:05"}

func (d *Date) UnmarshalJSON(raw []byte) error {
	var text *string
	if json.Unmarshal(raw, &text) != nil {
		return errors.New("invalid date value")
	}
	*d = Date{}
	if text == nil || strings.TrimSpace(*text) == "" {
		return nil
	}
	value := strings.TrimSpace(*text)
	parsed, err := time.Parse(time.RFC3339, value)
	for _, layout := range dateLayouts {
		if err == nil {
			break
		}
		parsed, err = time.ParseInLocation(layout, value, transport.ChinaTime)
	}
	if err != nil {
		return errors.New("invalid date value")
	}
	year, month, day := parsed.In(transport.ChinaTime).Date()
	if year > 1 {
		*d = Date(time.Date(year, month, day, 0, 0, 0, 0, transport.ChinaTime))
	}
	return nil
}

// Organization is a company or a department of the organization tree.
type Organization struct {
	OID           int64
	ParentOID     int64 // 0 when there is none
	Code          string
	Name          string
	BroadType     string // tells companies from departments
	BroadTypeText string
	Active        bool
	Virtual       bool
}

// Employment is one employment record of a person.
type Employment struct {
	UserID          int64
	DepartmentOID   int64
	JobNumber       string
	PositionOID     string
	Status          string
	StatusText      string
	EmployType      string
	EmployTypeText  string
	ServiceType     string
	ServiceTypeText string
	EntryDate       time.Time
	StartDate       time.Time
	LastWorkDate    time.Time
}

// Employee is a person with one employment record.
type Employee struct {
	Name string
	Employment
}

type Position struct {
	OID    string
	Code   string
	Name   string
	Active bool
}

// The wire types list only the fields this platform needs. Beisen can return
// ID numbers and home addresses, which must never be decoded.

type organizationData struct {
	OID        int64             `json:"oId"`
	ParentOID  int64             `json:"pOIdOrgAdmin"`
	Code       string            `json:"code"`
	Name       string            `json:"name"`
	BroadType  Code              `json:"broadType"`
	Status     Code              `json:"status"`
	Virtual    bool              `json:"isVirtualOrg"`
	Translated map[string]string `json:"translateProperties"`
}

func (o organizationData) organization() Organization {
	return Organization{
		OID: o.OID, ParentOID: o.ParentOID, Code: strings.TrimSpace(o.Code), Name: strings.TrimSpace(o.Name),
		BroadType: string(o.BroadType), BroadTypeText: o.Translated["BroadTypeText"], Active: o.Status == activeStatus, Virtual: o.Virtual,
	}
}

type employmentData struct {
	UserID        int64             `json:"userID"`
	DepartmentOID int64             `json:"oIdDepartment"`
	JobNumber     string            `json:"jobNumber"`
	PositionOID   string            `json:"oIdJobPosition"`
	Status        Code              `json:"employeeStatus"`
	EmployType    Code              `json:"employType"`
	ServiceType   Code              `json:"serviceType"`
	EntryDate     Date              `json:"entryDate"`
	StartDate     Date              `json:"startDate"`
	LastWorkDate  Date              `json:"lastWorkDate"`
	Translated    map[string]string `json:"translateProperties"`
}

func (e employmentData) employment() Employment {
	return Employment{
		UserID: e.UserID, DepartmentOID: e.DepartmentOID, JobNumber: strings.TrimSpace(e.JobNumber), PositionOID: strings.TrimSpace(e.PositionOID),
		Status: string(e.Status), StatusText: e.Translated["EmployeeStatusText"],
		EmployType: string(e.EmployType), EmployTypeText: e.Translated["EmployTypeText"],
		ServiceType: string(e.ServiceType), ServiceTypeText: e.Translated["ServiceTypeText"],
		EntryDate: time.Time(e.EntryDate), StartDate: time.Time(e.StartDate), LastWorkDate: time.Time(e.LastWorkDate),
	}
}

type positionData struct {
	OID    string `json:"oId"`
	Code   string `json:"code"`
	Name   string `json:"name"`
	Status Code   `json:"status"`
}
