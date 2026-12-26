package transport

import (
	"encoding/json"
	"errors"
	"io"
	"net/url"
	"regexp"
	"slices"
	"strings"
)

// Credentials is transient plaintext, never a database or API response model.
type Credentials struct {
	Username  string
	Password  string
	AppSecret string
}

// AuthOptions holds a connection's extraConfigJson: authentication options
// plus the business defaults the connectors need.
type AuthOptions struct {
	AuthMode             string   `json:"authMode,omitempty"`
	LCID                 int      `json:"lcid,omitempty"`
	ExternalOrderNoField string   `json:"externalOrderNoField,omitempty"`
	SalesOrderBillType   string   `json:"salesOrderBillType,omitempty"`
	SalerNumber          string   `json:"salerNumber,omitempty"`
	SaleDeptNumber       string   `json:"saleDeptNumber,omitempty"`
	TaxRate              *float64 `json:"taxRate,omitempty"`
	UseOrgNumber         string   `json:"useOrgNumber,omitempty"`
	InitialLookbackHours int      `json:"initialLookbackHours,omitempty"`
	DailyCallLimit       int      `json:"dailyCallLimit,omitempty"`
	BeisenIDField        string   `json:"beisenIdField,omitempty"`
	ApprovalNoField      string   `json:"approvalNoField,omitempty"`
	RootOrgID            int64    `json:"rootOrgId,omitempty"`
	EmployTypes          []int    `json:"employTypes,omitempty"`
}

const defaultDailyCallLimit = 100000

// EffectiveDailyCallLimit is the daily request count to warn about.
func (o AuthOptions) EffectiveDailyCallLimit() int {
	if o.DailyCallLimit == 0 {
		return defaultDailyCallLimit
	}
	return o.DailyCallLimit
}

// EffectiveTaxRate is the configured sales-order line tax rate, 0 when unset.
func (o AuthOptions) EffectiveTaxRate() float64 {
	if o.TaxRate == nil {
		return 0
	}
	return *o.TaxRate
}

var optionFields = map[string]map[string]bool{
	"kingdee":  {"authMode": true, "lcid": true, "externalOrderNoField": true, "salesOrderBillType": true, "salerNumber": true, "saleDeptNumber": true, "taxRate": true, "useOrgNumber": true, "dailyCallLimit": true, "beisenIdField": true, "approvalNoField": true},
	"lingxing": {"initialLookbackHours": true},
	"beisen":   {"rootOrgId": true, "employTypes": true},
}

var fieldKeyPattern = regexp.MustCompile(`^F[A-Za-z0-9_]{1,63}$`)

// ValidFieldKey reports whether key is a Kingdee field identifier that is safe
// to put into a filter.
func ValidFieldKey(key string) bool { return fieldKeyPattern.MatchString(key) }

func rejectUnsupportedOptionCasing(systemType, raw string) error {
	var fields map[string]json.RawMessage
	if err := json.Unmarshal([]byte(raw), &fields); err != nil {
		return errors.New("extraConfigJson contains invalid or unsupported authentication options")
	}
	allowed := optionFields[systemType]
	for field := range fields {
		if !allowed[field] {
			if systemType == "lingxing" && (field == "authMode" || field == "lcid") {
				return errors.New("lingxing does not support authMode or lcid options")
			}
			return errors.New("extraConfigJson contains invalid or unsupported options")
		}
	}
	return nil
}

func ParseOptions(systemType, raw string) (AuthOptions, error) {
	var options AuthOptions
	if strings.TrimSpace(raw) != "" {
		if !strings.HasPrefix(strings.TrimSpace(raw), "{") {
			return options, errors.New("extraConfigJson must be an object containing supported authentication options")
		}
		decoder := json.NewDecoder(strings.NewReader(raw))
		decoder.DisallowUnknownFields()
		if err := decoder.Decode(&options); err != nil {
			return options, errors.New("extraConfigJson contains invalid or unsupported authentication options")
		}
		if err := rejectUnsupportedOptionCasing(systemType, raw); err != nil {
			return options, err
		}
		if decoder.Decode(new(any)) != io.EOF {
			return options, errors.New("extraConfigJson must contain a single JSON object")
		}
	}
	if systemType == "lingxing" && (options.AuthMode != "" || options.LCID != 0) {
		return options, errors.New("lingxing does not support authMode or lcid options")
	}
	if options.AuthMode != "" && options.AuthMode != "app" && options.AuthMode != "password" {
		return options, errors.New("authMode must be app or password")
	}
	if options.LCID < 0 {
		return options, errors.New("lcid must be a positive locale identifier")
	}
	if options.LCID == 0 {
		options.LCID = 2052
	}
	if options.ExternalOrderNoField != "" && !ValidFieldKey(options.ExternalOrderNoField) {
		return options, errors.New("externalOrderNoField must start with F and contain only letters, digits and underscores")
	}
	if options.BeisenIDField != "" && !ValidFieldKey(options.BeisenIDField) {
		return options, errors.New("beisenIdField must start with F and contain only letters, digits and underscores")
	}
	if options.ApprovalNoField != "" && !ValidFieldKey(options.ApprovalNoField) {
		return options, errors.New("approvalNoField must start with F and contain only letters, digits and underscores")
	}
	if options.TaxRate != nil && (*options.TaxRate < 0 || *options.TaxRate > 100) {
		return options, errors.New("taxRate must be between 0 and 100")
	}
	if options.DailyCallLimit < 0 {
		return options, errors.New("dailyCallLimit must not be negative")
	}
	if options.InitialLookbackHours < 0 || options.InitialLookbackHours > 720 {
		return options, errors.New("initialLookbackHours must be between 1 and 720")
	}
	if systemType == "kingdee" && options.SalesOrderBillType == "" {
		options.SalesOrderBillType = "XSDD01_SYS"
	}
	if systemType == "lingxing" && options.InitialLookbackHours == 0 {
		options.InitialLookbackHours = 24
	}
	if systemType == "beisen" {
		if options.RootOrgID <= 0 {
			return options, errors.New("rootOrgId must be a positive number")
		}
		if len(options.EmployTypes) == 0 {
			options.EmployTypes = []int{0, 2} // internal staff and interns
		}
		for i, value := range options.EmployTypes {
			if value < 0 || slices.Contains(options.EmployTypes[:i], value) {
				return options, errors.New("employTypes must be different numbers of 0 or more")
			}
		}
	}
	return options, nil
}

func ValidateBaseURL(raw string) error {
	u, err := url.Parse(raw)
	if err != nil || u.Hostname() == "" || (u.Scheme != "https" && u.Scheme != "http") || u.User != nil || u.RawQuery != "" || u.ForceQuery || u.Fragment != "" || strings.Contains(raw, "#") {
		return errors.New("baseUrl must be an absolute HTTP(S) URL without credentials, query or fragment")
	}
	return nil
}
