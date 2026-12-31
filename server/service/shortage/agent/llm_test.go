package agent

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

const testKey = "test-key-value"

// modelServer replies with the given handlers in turn and keeps the requests.
type modelServer struct {
	*httptest.Server
	bodies []string
	auth   []string
}

func newModelServer(t *testing.T, replies ...func(w http.ResponseWriter, r *http.Request)) *modelServer {
	s := &modelServer{}
	s.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		n := len(s.bodies)
		s.bodies = append(s.bodies, string(raw))
		s.auth = append(s.auth, r.Header.Get("Authorization"))
		if r.URL.Path != "/v1/chat/completions" || n >= len(replies) {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		replies[n](w, r)
	}))
	t.Cleanup(s.Close)
	return s
}

func says(body string) func(http.ResponseWriter, *http.Request) {
	return func(w http.ResponseWriter, _ *http.Request) { _, _ = io.WriteString(w, body) }
}

func fails(status int) func(http.ResponseWriter, *http.Request) {
	return func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(status)
		_, _ = io.WriteString(w, `{"error":{"message":"private details"}}`)
	}
}

func newTestClient(t *testing.T, server *modelServer) *Client {
	t.Helper()
	client, err := NewClient(server.URL+"/v1/", "demo-model", testKey, nil)
	require.NoError(t, err)
	client.pause = time.Millisecond
	return client
}

var testTools = []Definition{{Name: "look", Description: "查询", Schema: json.RawMessage(`{"type":"object"}`)}}

func TestChatSendsAndReadsToolCalls(t *testing.T) {
	server := newModelServer(t,
		says(`{"choices":[{"finish_reason":"tool_calls","message":{"role":"assistant","content":null,"reasoning_content":"想","refusal":null,
			"tool_calls":[{"id":"c1","type":"function","function":{"name":"look","arguments":"{\"days\":14}"}}]}}]}`),
		says(`{"choices":[{"finish_reason":"stop","message":{"role":"assistant","content":"好"}}]}`))
	client := newTestClient(t, server)
	messages := []Message{{Role: "system", Content: "规则"}, {Role: "user", Content: "问题"}}
	reply, err := client.Chat(context.Background(), messages, testTools, false)
	require.NoError(t, err)
	require.Equal(t, []ToolCall{{ID: "c1", Name: "look", Arguments: `{"days":14}`}}, reply.ToolCalls)
	require.JSONEq(t, `{"model":"demo-model","tool_choice":"auto",
		"messages":[{"role":"system","content":"规则"},{"role":"user","content":"问题"}],
		"tools":[{"type":"function","function":{"name":"look","description":"查询","parameters":{"type":"object"}}}]}`, server.bodies[0])
	require.Equal(t, "Bearer "+testKey, server.auth[0])

	messages = append(messages, reply, Message{Role: "tool", ToolCallID: "c1", Content: `{"n":1}`})
	reply, err = client.Chat(context.Background(), messages, testTools, true)
	require.NoError(t, err)
	require.Equal(t, "好", reply.Content)
	var sent struct {
		ToolChoice string `json:"tool_choice"`
		Messages   []json.RawMessage
	}
	require.NoError(t, json.Unmarshal([]byte(server.bodies[1]), &sent))
	require.Equal(t, "none", sent.ToolChoice)
	require.JSONEq(t, `{"role":"assistant","content":"","reasoning_content":"想","tool_calls":[{"id":"c1","type":"function","function":{"name":"look","arguments":"{\"days\":14}"}}]}`, string(sent.Messages[2]))
	require.JSONEq(t, `{"role":"tool","tool_call_id":"c1","content":"{\"n\":1}"}`, string(sent.Messages[3]))
}

func TestChatRetriesOnceWhenTheServiceIsBusy(t *testing.T) {
	good := says(`{"choices":[{"message":{"content":"好"}}]}`)
	for _, status := range []int{429, 500, 503} {
		server := newModelServer(t, fails(status), good)
		reply, err := newTestClient(t, server).Chat(context.Background(), nil, nil, false)
		require.NoError(t, err)
		require.Equal(t, "好", reply.Content)
	}
	server := newModelServer(t, fails(503), fails(503), good)
	_, err := newTestClient(t, server).Chat(context.Background(), nil, nil, false)
	require.Error(t, err)
	require.Len(t, server.bodies, 2)

	server = newModelServer(t, fails(401), good)
	_, err = newTestClient(t, server).Chat(context.Background(), nil, nil, false)
	require.ErrorContains(t, err, "密钥")
	require.Len(t, server.bodies, 1)
}

func TestChatFailures(t *testing.T) {
	for name, one := range map[string]struct {
		reply func(http.ResponseWriter, *http.Request)
		says  string
	}{
		"not JSON":    {says("<html>private details</html>"), "看不懂"},
		"no choice":   {says(`{"choices":[]}`), "看不懂"},
		"empty":       {says(`{"choices":[{"message":{"content":" "}}]}`), "空"},
		"cut off":     {says(`{"choices":[{"finish_reason":"length","message":{"content":"半句"}}]}`), "截断"},
		"filtered":    {says(`{"choices":[{"finish_reason":"content_filter","message":{"content":"private"}}]}`), "拒绝"},
		"too large":   {says(`{"choices":[{"message":{"content":"` + strings.Repeat("长", maxReplyBytes/3+1) + `"}}]}`), "太大"},
		"unknown":     {fails(404), "404"},
		"bad request": {fails(400), "400"},
		"redirect": {func(w http.ResponseWriter, r *http.Request) {
			http.Redirect(w, r, "https://example.test/", http.StatusTemporaryRedirect)
		}, "307"},
		"forbidden":    {fails(403), "密钥"},
		"unnamed tool": {says(`{"choices":[{"message":{"tool_calls":[{"id":"c1","function":{"name":"","arguments":"{}"}}]}}]}`), "看不懂"},
	} {
		t.Run(name, func(t *testing.T) {
			_, err := newTestClient(t, newModelServer(t, one.reply)).Chat(context.Background(), nil, nil, false)
			require.ErrorContains(t, err, one.says)
			require.NotContains(t, err.Error(), "private")
			require.NotContains(t, err.Error(), testKey)
		})
	}
}

func TestChatStopsInTime(t *testing.T) {
	slow := func(_ http.ResponseWriter, r *http.Request) {
		select {
		case <-r.Context().Done():
		case <-time.After(2 * time.Second):
		}
	}
	client := newTestClient(t, newModelServer(t, slow, slow))
	client.timeout = 20 * time.Millisecond
	started := time.Now()
	_, err := client.Chat(context.Background(), nil, nil, false)
	require.ErrorContains(t, err, "超时")
	require.Less(t, time.Since(started), time.Second)

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err = client.Chat(ctx, nil, nil, false)
	require.ErrorIs(t, err, context.Canceled)
}

func TestNewClient(t *testing.T) {
	for _, url := range []string{"https://llm.example.test/v1", "http://127.0.0.1:11434/v1", "http://localhost:8000/v1"} {
		_, err := NewClient(url, "m", "", nil)
		require.NoError(t, err, url)
	}
	// A key must not cross the network in the clear.
	for _, url := range []string{"", "llm.example.test", "http://llm.example.test/v1", "ftp://127.0.0.1", "https://user:pass@llm.example.test", "https://llm.example.test/?key=1"} {
		_, err := NewClient(url, "m", testKey, nil)
		require.Error(t, err, url)
		require.NotContains(t, err.Error(), testKey)
	}
	_, err := NewClient("https://llm.example.test/v1", "", "", nil)
	require.Error(t, err)
}

func TestNoAuthorizationWithoutAKey(t *testing.T) {
	server := newModelServer(t, says(`{"choices":[{"message":{"content":"好"}}]}`))
	client, err := NewClient(server.URL+"/v1", "m", "", nil)
	require.NoError(t, err)
	_, err = client.Chat(context.Background(), nil, nil, false)
	require.NoError(t, err)
	require.Empty(t, server.auth[0])
}
