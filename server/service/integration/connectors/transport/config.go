package transport

import (
	"encoding/json"
	"errors"
	"io"
	"net/url"
	"strings"
)

// Credentials is transient plaintext, never a database or API response model.
type Credentials struct {
	Username  string
	Password  string
	AppSecret string
}

type AuthOptions struct {
	AuthMode string `json:"authMode,omitempty"`
	LCID     int    `json:"lcid,omitempty"`
}

func rejectUnsupportedOptionCasing(raw string) error {
	var fields map[string]json.RawMessage
	if err := json.Unmarshal([]byte(raw), &fields); err != nil {
		return errors.New("extraConfigJson contains invalid or unsupported authentication options")
	}
	for field := range fields {
		if field != "authMode" && field != "lcid" {
			return errors.New("extraConfigJson contains invalid or unsupported authentication options")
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
		if err := rejectUnsupportedOptionCasing(raw); err != nil {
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
	return options, nil
}

func ValidateBaseURL(raw string) error {
	u, err := url.Parse(raw)
	if err != nil || u.Hostname() == "" || (u.Scheme != "https" && u.Scheme != "http") || u.User != nil || u.RawQuery != "" || u.ForceQuery || u.Fragment != "" || strings.Contains(raw, "#") {
		return errors.New("baseUrl must be an absolute HTTP(S) URL without credentials, query or fragment")
	}
	return nil
}
