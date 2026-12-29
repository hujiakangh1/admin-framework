package transport

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

const (
	defaultMaxBytes int64 = 1024 * 1024
	// BusinessMaxBytes caps order and master-data pages, which can exceed 1 MiB.
	BusinessMaxBytes int64 = 8 << 20
)

// Request describes one call to an external system. Operation names the call
// in error text, so errors never need the URL or the remote body.
type Request struct {
	Method      string
	BaseURL     string
	Endpoint    string
	Query       url.Values
	ContentType string
	Body        io.Reader
	Cookies     []*http.Cookie
	// Bearer is sent as the Authorization header when it is not empty.
	Bearer    string
	MaxBytes  int64
	Operation string
	// Write marks a request that may change remote data: once it is sent, a
	// lost reply leaves its outcome unknown.
	Write bool
	// ErrorBody also returns the body of a non-2xx reply, for systems that
	// explain a refusal there. It may hold private data: never show it as is.
	ErrorBody bool
}

type Response struct {
	Body    []byte
	Cookies []*http.Cookie
}

// Do never returns remote bodies or URL-bearing transport errors as error text.
// Every error carries a Class.
func Do(ctx context.Context, client *http.Client, r Request) (Response, error) {
	if err := ValidateBaseURL(r.BaseURL); err != nil {
		return Response{}, WithClass(ClassConnection, err)
	}
	lost := ClassTransient
	if r.Write {
		lost = ClassUnknown
	}
	op := r.Operation
	if op == "" {
		op = "authentication"
	}
	method := r.Method
	if method == "" {
		method = http.MethodPost
	}
	maxBytes := r.MaxBytes
	if maxBytes <= 0 {
		maxBytes = defaultMaxBytes
	}
	target := strings.TrimRight(r.BaseURL, "/") + "/" + strings.TrimLeft(r.Endpoint, "/")
	if len(r.Query) > 0 {
		target += "?" + r.Query.Encode()
	}
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, method, target, r.Body)
	if err != nil {
		return Response{}, WithClass(ClassConnection, fmt.Errorf("configuration_error: invalid %s request", op))
	}
	if r.ContentType != "" {
		req.Header.Set("Content-Type", r.ContentType)
	}
	req.Header.Set("Accept", "application/json")
	if r.Bearer != "" {
		req.Header.Set("Authorization", "Bearer "+r.Bearer)
	}
	for _, cookie := range r.Cookies {
		req.AddCookie(cookie)
	}
	safeClient := http.Client{Timeout: 30 * time.Second}
	if client != nil {
		safeClient = *client
	}
	// Even 307/308 redirects can replay the credential-bearing body.
	safeClient.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	response, err := safeClient.Do(req)
	if err != nil {
		if errors.Is(err, context.Canceled) {
			return Response{}, WithClass(lost, fmt.Errorf("request_canceled: %s canceled", op))
		}
		if errors.Is(err, context.DeadlineExceeded) {
			return Response{}, WithClass(lost, fmt.Errorf("network_timeout: %s timed out", op))
		}
		return Response{}, WithClass(lost, fmt.Errorf("network_error: %s request failed; check the address, network and TLS certificate", op))
	}
	defer response.Body.Close()
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		var refused Response
		if r.ErrorBody {
			if data, err := io.ReadAll(io.LimitReader(response.Body, maxBytes+1)); err == nil && int64(len(data)) <= maxBytes {
				refused.Body = data
			}
		}
		return refused, &Error{Class: statusClass(response.StatusCode, lost), Status: response.StatusCode, Err: fmt.Errorf("remote_error: %s endpoint returned HTTP %d", op, response.StatusCode)}
	}
	data, err := io.ReadAll(io.LimitReader(response.Body, maxBytes+1))
	if err != nil {
		return Response{}, WithClass(lost, fmt.Errorf("network_error: %s response could not be read", op))
	}
	if int64(len(data)) > maxBytes {
		return Response{}, WithClass(lost, fmt.Errorf("invalid_response: %s response exceeds size limit", op))
	}
	return Response{Body: data, Cookies: response.Cookies()}, nil
}

// statusClass classifies a non-2xx status; lost is the class of a reply that
// says nothing about whether the request took effect.
func statusClass(status int, lost Class) Class {
	switch {
	case status == http.StatusTooManyRequests:
		return ClassTransient
	case status == http.StatusRequestTimeout || status >= 500:
		return lost
	case status < 400, status == http.StatusUnauthorized, status == http.StatusForbidden, status == http.StatusNotFound:
		return ClassConnection
	default:
		return ClassRejected
	}
}

// Post is the authentication-check form of Do kept for existing callers.
func Post(ctx context.Context, client *http.Client, baseURL, endpoint, contentType string, body io.Reader) ([]byte, error) {
	resp, err := Login(ctx, client, baseURL, endpoint, contentType, body)
	return resp.Body, err
}

// Login posts an authentication request and also returns the session cookies.
// A refused login is a connection problem, not a problem of one document.
func Login(ctx context.Context, client *http.Client, baseURL, endpoint, contentType string, body io.Reader) (Response, error) {
	resp, err := Do(ctx, client, Request{Method: http.MethodPost, BaseURL: baseURL, Endpoint: endpoint, ContentType: contentType, Body: body, Operation: "authentication"})
	if err != nil {
		err = authWording(err)
		if ClassOf(err) == ClassRejected {
			err = &Error{Class: ClassConnection, Status: StatusOf(err), Err: err}
		}
		return Response{}, err
	}
	return resp, nil
}

// authWording keeps the long-standing authentication error texts and the class.
func authWording(err error) error {
	msg := err.Error()
	switch {
	case strings.HasPrefix(msg, "request_canceled:"):
		return WithClass(ClassOf(err), errors.New("request_canceled: authentication check canceled"))
	case strings.HasPrefix(msg, "network_timeout:"):
		return WithClass(ClassOf(err), errors.New("network_timeout: authentication check timed out"))
	case strings.HasPrefix(msg, "configuration_error: invalid authentication"):
		return WithClass(ClassOf(err), errors.New("configuration_error: invalid authentication request"))
	}
	return err
}

// Truncate shortens a remote business message for display: one line, at most
// n runes, never the raw response.
func Truncate(msg string, n int) string {
	msg = strings.Join(strings.Fields(msg), " ")
	runes := []rune(msg)
	if len(runes) <= n {
		return msg
	}
	return string(runes[:n]) + "…"
}

// ChinaTime is the zone both Kingdee and Lingxing use for unzoned timestamps.
var ChinaTime = time.FixedZone("CST", 8*3600)

const TimeLayout = "2006-01-02 15:04:05"

func ParseChinaTime(s string) (time.Time, error) {
	s = strings.TrimSpace(s)
	for _, layout := range []string{TimeLayout, "2006-01-02T15:04:05", "2006-01-02 15:04:05.999999999", "2006-01-02T15:04:05.999999999"} {
		if t, err := time.ParseInLocation(layout, s, ChinaTime); err == nil {
			return t, nil
		}
	}
	return time.Time{}, errors.New("invalid time value")
}
