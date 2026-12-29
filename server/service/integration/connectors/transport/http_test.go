package transport

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestDoSendsQueryAndCookiesAndReturnsCookies(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		require.Equal(t, "1", r.URL.Query().Get("a"))
		cookie, err := r.Cookie("kdservice-sessionid")
		require.NoError(t, err)
		require.Equal(t, "s1", cookie.Value)
		http.SetCookie(w, &http.Cookie{Name: "kdservice-sessionid", Value: "s2"})
		fmt.Fprint(w, "ok")
	}))
	defer server.Close()

	resp, err := Do(context.Background(), server.Client(), Request{
		Method:    http.MethodPost,
		BaseURL:   server.URL,
		Endpoint:  "svc",
		Query:     url.Values{"a": {"1"}},
		Cookies:   []*http.Cookie{{Name: "kdservice-sessionid", Value: "s1"}},
		Operation: "kingdee bill query",
	})
	require.NoError(t, err)
	require.Equal(t, "ok", string(resp.Body))
	require.Len(t, resp.Cookies, 1)
	require.Equal(t, "s2", resp.Cookies[0].Value)
}

func TestDoErrorNamesOperationAndHidesBody(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
		fmt.Fprint(w, "secret-token")
	}))
	defer server.Close()

	_, err := Do(context.Background(), server.Client(), Request{Method: http.MethodPost, BaseURL: server.URL, Endpoint: "x", Operation: "lingxing order list"})
	require.EqualError(t, err, "remote_error: lingxing order list endpoint returned HTTP 500")
}

func TestDoRespectsMaxBytes(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, "01234567890")
	}))
	defer server.Close()

	_, err := Do(context.Background(), server.Client(), Request{Method: http.MethodPost, BaseURL: server.URL, Endpoint: "x", MaxBytes: 10, Operation: "op"})
	require.Error(t, err)
	require.True(t, strings.HasPrefix(err.Error(), "invalid_response:"), err.Error())
	require.Contains(t, err.Error(), "exceeds size limit")
}

func TestDoRefusesRedirect(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/elsewhere", http.StatusFound)
	}))
	defer server.Close()

	_, err := Do(context.Background(), server.Client(), Request{Method: http.MethodPost, BaseURL: server.URL, Endpoint: "x", Operation: "op"})
	require.Error(t, err)
	require.True(t, strings.HasPrefix(err.Error(), "remote_error:"), err.Error())
	require.NotContains(t, err.Error(), server.URL)
}

func TestPostKeepsAuthenticationWording(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusBadGateway)
	}))
	defer server.Close()

	_, err := Post(context.Background(), server.Client(), server.URL, "x", "application/json", strings.NewReader("{}"))
	require.EqualError(t, err, "remote_error: authentication endpoint returned HTTP 502")
}

func TestTruncate(t *testing.T) {
	require.Equal(t, "一二…", Truncate("一二三四", 2))
	require.Equal(t, "a b", Truncate("a\nb", 10))
	require.Equal(t, "abc", Truncate(" abc ", 10))
}

func TestParseChinaTime(t *testing.T) {
	got, err := ParseChinaTime("2026-12-01 08:00:00")
	require.NoError(t, err)
	require.True(t, got.Equal(time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)))

	got, err = ParseChinaTime("2026-12-01T08:00:00.123")
	require.NoError(t, err)
	require.True(t, got.Equal(time.Date(2026, 12, 1, 0, 0, 0, 123000000, time.UTC)))

	_, err = ParseChinaTime("not a time")
	require.Error(t, err)
}

func TestDoSendsBearerToken(t *testing.T) {
	var got []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = append(got, r.Header.Get("Authorization"))
	}))
	defer server.Close()
	for _, token := range []string{"abc", ""} {
		_, err := Do(context.Background(), server.Client(), Request{BaseURL: server.URL, Bearer: token})
		require.NoError(t, err)
	}
	require.Equal(t, []string{"Bearer abc", ""}, got)
}

func refusingServer(t *testing.T, body string) *httptest.Server {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusForbidden)
		fmt.Fprint(w, body)
	}))
	t.Cleanup(server.Close)
	return server
}

func TestDoKeepsTheBodyOfARefusedRequest(t *testing.T) {
	const body = `{"code":1,"msg":"private"}`
	server := refusingServer(t, body)
	for _, keep := range []bool{true, false} {
		resp, err := Do(context.Background(), server.Client(), Request{BaseURL: server.URL, Operation: "x", ErrorBody: keep})
		require.EqualError(t, err, "remote_error: x endpoint returned HTTP 403")
		require.Equal(t, http.StatusForbidden, StatusOf(err))
		require.Equal(t, ClassConnection, ClassOf(err))
		if keep {
			require.Equal(t, body, string(resp.Body))
		} else {
			require.Empty(t, resp.Body)
		}
	}
}

func TestDoDropsAnOversizedErrorBody(t *testing.T) {
	server := refusingServer(t, "12345")
	resp, err := Do(context.Background(), server.Client(), Request{BaseURL: server.URL, Operation: "x", ErrorBody: true, MaxBytes: 4})
	require.EqualError(t, err, "remote_error: x endpoint returned HTTP 403")
	require.Empty(t, resp.Body)
}
