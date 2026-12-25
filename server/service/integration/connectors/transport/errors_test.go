package transport

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestDoClassifiesErrors(t *testing.T) {
	status := func(code int) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(code) }
	}
	hang := func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-r.Context().Done():
		case <-time.After(5 * time.Second):
		}
	}
	cases := []struct {
		name     string
		handler  http.HandlerFunc
		timeout  time.Duration
		cancel   time.Duration
		maxBytes int64
		baseURL  string
		read     Class
		write    Class
		text     string
	}{
		{name: "500", handler: status(500), read: ClassTransient, write: ClassUnknown, text: "remote_error: op endpoint returned HTTP 500"},
		{name: "502", handler: status(502), read: ClassTransient, write: ClassUnknown, text: "remote_error: op endpoint returned HTTP 502"},
		{name: "429", handler: status(429), read: ClassTransient, write: ClassTransient, text: "remote_error: op endpoint returned HTTP 429"},
		{name: "302", handler: status(302), read: ClassConnection, write: ClassConnection, text: "remote_error: op endpoint returned HTTP 302"},
		{name: "401", handler: status(401), read: ClassConnection, write: ClassConnection, text: "remote_error: op endpoint returned HTTP 401"},
		{name: "403", handler: status(403), read: ClassConnection, write: ClassConnection, text: "remote_error: op endpoint returned HTTP 403"},
		{name: "404", handler: status(404), read: ClassConnection, write: ClassConnection, text: "remote_error: op endpoint returned HTTP 404"},
		{name: "400", handler: status(400), read: ClassRejected, write: ClassRejected, text: "remote_error: op endpoint returned HTTP 400"},
		{name: "disconnect", handler: func(http.ResponseWriter, *http.Request) { panic(http.ErrAbortHandler) }, read: ClassTransient, write: ClassUnknown, text: "network_error: op request failed; check the address, network and TLS certificate"},
		{name: "timeout", handler: hang, timeout: 50 * time.Millisecond, read: ClassTransient, write: ClassUnknown, text: "network_timeout: op timed out"},
		{name: "cancel", handler: hang, cancel: 50 * time.Millisecond, read: ClassTransient, write: ClassUnknown, text: "request_canceled: op canceled"},
		{name: "oversize", handler: func(w http.ResponseWriter, r *http.Request) { fmt.Fprint(w, "01234567890") }, maxBytes: 10, read: ClassTransient, write: ClassUnknown, text: "invalid_response: op response exceeds size limit"},
		{name: "base url", handler: status(200), baseURL: "ftp://x", read: ClassConnection, write: ClassConnection, text: "baseUrl must be an absolute HTTP(S) URL without credentials, query or fragment"},
	}
	for _, tc := range cases {
		for _, write := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s write=%t", tc.name, write), func(t *testing.T) {
				server := httptest.NewServer(tc.handler)
				defer server.Close()
				ctx, cancel := context.WithCancel(context.Background())
				defer cancel()
				if tc.timeout > 0 {
					ctx, cancel = context.WithTimeout(ctx, tc.timeout)
					defer cancel()
				}
				if tc.cancel > 0 {
					time.AfterFunc(tc.cancel, cancel)
				}
				base := server.URL
				if tc.baseURL != "" {
					base = tc.baseURL
				}
				_, err := Do(ctx, server.Client(), Request{BaseURL: base, Endpoint: "x", Operation: "op", MaxBytes: tc.maxBytes, Write: write})
				require.EqualError(t, err, tc.text)
				want := tc.read
				if write {
					want = tc.write
				}
				require.Equal(t, want, ClassOf(err))
			})
		}
	}
}

func TestLoginErrorsKeepClassAndWording(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.Copy(io.Discard, r.Body) // lets the server notice the disconnect
		select {
		case <-r.Context().Done():
		case <-time.After(5 * time.Second):
		}
	}))
	defer server.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	_, err := Login(ctx, server.Client(), server.URL, "x", "application/json", strings.NewReader("{}"))
	require.EqualError(t, err, "network_timeout: authentication check timed out")
	require.Equal(t, ClassTransient, ClassOf(err))
}

func TestClassOfWrappedError(t *testing.T) {
	base := &Error{Class: ClassRejected, Code: 11, Err: errors.New("remote_error: no")}
	for _, err := range []error{base, fmt.Errorf("save: %w", base), errors.Join(errors.New("other"), base)} {
		require.Equal(t, ClassRejected, ClassOf(err))
		require.Equal(t, 11, CodeOf(err))
	}
	require.Equal(t, "remote_error: no", base.Error())
	require.Equal(t, Class(""), ClassOf(errors.New("plain")))
	require.Zero(t, CodeOf(errors.New("plain")))
	require.Equal(t, Class(""), ClassOf(nil))
	require.NoError(t, WithClass(ClassUnknown, nil))
}

func TestLoginRefusalIsConnectionError(t *testing.T) {
	for _, status := range []int{http.StatusBadRequest, http.StatusMethodNotAllowed} {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(status) }))
		_, err := Login(context.Background(), server.Client(), server.URL, "x", "application/json", strings.NewReader("{}"))
		server.Close()
		require.EqualError(t, err, fmt.Sprintf("remote_error: authentication endpoint returned HTTP %d", status))
		require.Equal(t, ClassConnection, ClassOf(err))
	}
}

func TestErrorCarriesHTTPStatus(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusUnauthorized) }))
	_, err := Do(context.Background(), server.Client(), Request{BaseURL: server.URL})
	require.Equal(t, 401, StatusOf(err))
	require.Equal(t, ClassConnection, ClassOf(err))
	_, err = Login(context.Background(), server.Client(), server.URL, "", "", nil)
	require.Equal(t, 401, StatusOf(err))
	server.Close()
	_, err = Do(context.Background(), server.Client(), Request{BaseURL: server.URL})
	require.Error(t, err)
	require.Zero(t, StatusOf(err))
	require.Zero(t, StatusOf(errors.New("x")))
}

func TestLoginKeepsTheStatusOfARejection(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusBadRequest) }))
	defer server.Close()
	_, err := Login(context.Background(), server.Client(), server.URL, "", "", nil)
	require.Equal(t, 400, StatusOf(err))
	require.Equal(t, ClassConnection, ClassOf(err))
}
