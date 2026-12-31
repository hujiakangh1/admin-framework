// Package agent answers questions about shortages. A language model chooses
// the queries and words the answer; the figures all come from the queries.
package agent

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"
)

const (
	requestTimeout = 60 * time.Second
	retryPause     = time.Second
	maxReplyBytes  = 1 << 20
)

// Model is a language model that can ask for tools. With mustAnswer it has to
// answer from what it already has.
type Model interface {
	Chat(ctx context.Context, messages []Message, tools []Definition, mustAnswer bool) (Message, error)
}

// Message is one message of a conversation with a model.
type Message struct {
	Role       string
	Content    string
	Reasoning  string // sent back unchanged; some services insist on it
	ToolCalls  []ToolCall
	ToolCallID string
}

type ToolCall struct {
	ID        string
	Name      string
	Arguments string
}

// Definition describes a tool to a model, with a JSON schema of its arguments.
type Definition struct {
	Name        string
	Description string
	Schema      json.RawMessage
}

type wireMessage struct {
	Role       string     `json:"role"`
	Content    string     `json:"content"`
	Reasoning  string     `json:"reasoning_content,omitempty"`
	ToolCalls  []wireCall `json:"tool_calls,omitempty"`
	ToolCallID string     `json:"tool_call_id,omitempty"`
}

type wireCall struct {
	ID       string       `json:"id"`
	Type     string       `json:"type"`
	Function wireFunction `json:"function"`
}

type wireFunction struct {
	Name      string `json:"name"`
	Arguments string `json:"arguments"`
}

type wireTool struct {
	Type     string         `json:"type"`
	Function wireDefinition `json:"function"`
}

type wireDefinition struct {
	Name        string          `json:"name"`
	Description string          `json:"description"`
	Parameters  json.RawMessage `json:"parameters"`
}

type wireRequest struct {
	Model      string        `json:"model"`
	Messages   []wireMessage `json:"messages"`
	Tools      []wireTool    `json:"tools,omitempty"`
	ToolChoice string        `json:"tool_choice,omitempty"`
}

type wireReply struct {
	Choices []struct {
		FinishReason string      `json:"finish_reason"`
		Message      wireMessage `json:"message"`
	} `json:"choices"`
}

// Client talks to a service with the OpenAI-compatible chat/completions
// interface. Its errors never hold the key or what the service replied.
type Client struct {
	endpoint string
	model    string
	key      string
	http     *http.Client
	timeout  time.Duration
	pause    time.Duration
}

// NewClient checks the address. The key may be empty for a local model.
func NewClient(baseURL, model, key string, client *http.Client) (*Client, error) {
	u, err := url.Parse(strings.TrimSpace(baseURL))
	if err != nil || u.Hostname() == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" ||
		u.Scheme != "https" && !(u.Scheme == "http" && isLocal(u.Hostname())) {
		return nil, errors.New("大模型地址不正确：须为 https 地址（本机可用 http），且不含账号和参数")
	}
	if strings.TrimSpace(model) == "" {
		return nil, errors.New("没有配置大模型名称")
	}
	c := http.Client{}
	if client != nil {
		c = *client
	}
	// A redirect could take the key and the data to another host.
	c.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	return &Client{
		endpoint: strings.TrimRight(u.String(), "/") + "/chat/completions",
		model:    strings.TrimSpace(model), key: strings.TrimSpace(key), http: &c, timeout: requestTimeout, pause: retryPause,
	}, nil
}

func isLocal(host string) bool {
	ip := net.ParseIP(host)
	return host == "localhost" || ip != nil && ip.IsLoopback()
}

func (c *Client) Chat(ctx context.Context, messages []Message, tools []Definition, mustAnswer bool) (Message, error) {
	request := wireRequest{Model: c.model}
	for _, m := range messages {
		w := wireMessage{Role: m.Role, Content: m.Content, Reasoning: m.Reasoning, ToolCallID: m.ToolCallID}
		for _, call := range m.ToolCalls {
			w.ToolCalls = append(w.ToolCalls, wireCall{ID: call.ID, Type: "function", Function: wireFunction{Name: call.Name, Arguments: call.Arguments}})
		}
		request.Messages = append(request.Messages, w)
	}
	for _, d := range tools {
		request.Tools = append(request.Tools, wireTool{Type: "function", Function: wireDefinition{Name: d.Name, Description: d.Description, Parameters: d.Schema}})
	}
	if len(tools) > 0 {
		request.ToolChoice = "auto"
		if mustAnswer {
			request.ToolChoice = "none"
		}
	}
	body, err := json.Marshal(request)
	if err != nil {
		return Message{}, errors.New("无法生成大模型请求")
	}
	reply, busy, err := c.send(ctx, body)
	if busy {
		select {
		case <-ctx.Done():
			return Message{}, ctx.Err()
		case <-time.After(c.pause):
		}
		reply, _, err = c.send(ctx, body)
	}
	return reply, err
}

// send makes one request. busy tells that another try may work.
func (c *Client) send(parent context.Context, body []byte) (reply Message, busy bool, err error) {
	ctx, cancel := context.WithTimeout(parent, c.timeout)
	defer cancel()
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, c.endpoint, bytes.NewReader(body))
	if err != nil {
		return reply, false, errors.New("无法生成大模型请求")
	}
	request.Header.Set("Content-Type", "application/json")
	if c.key != "" {
		request.Header.Set("Authorization", "Bearer "+c.key)
	}
	response, err := c.http.Do(request)
	if err != nil {
		return reply, false, unreachable(parent, ctx)
	}
	defer response.Body.Close()
	switch status := response.StatusCode; {
	case status == http.StatusOK:
	case status == http.StatusUnauthorized || status == http.StatusForbidden:
		return reply, false, fmt.Errorf("大模型服务拒绝访问（%d），请检查密钥和权限", status)
	case status == http.StatusTooManyRequests || status >= 500:
		return reply, true, fmt.Errorf("大模型服务繁忙或出错（%d）", status)
	default:
		return reply, false, fmt.Errorf("大模型服务返回 %d，请检查地址和模型名", status)
	}
	raw, err := io.ReadAll(io.LimitReader(response.Body, maxReplyBytes+1))
	if err != nil {
		return reply, false, unreachable(parent, ctx)
	}
	if len(raw) > maxReplyBytes {
		return reply, false, errors.New("大模型返回的内容太大")
	}
	reply, err = read(raw)
	return reply, false, err
}

func unreachable(parent, ctx context.Context) error {
	switch {
	case parent.Err() != nil:
		return parent.Err()
	case ctx.Err() != nil:
		return errors.New("大模型响应超时")
	default:
		return errors.New("无法连接大模型服务")
	}
}

func read(raw []byte) (Message, error) {
	unreadable := errors.New("看不懂大模型返回的内容")
	var reply wireReply
	if json.Unmarshal(raw, &reply) != nil || len(reply.Choices) == 0 {
		return Message{}, unreadable
	}
	switch reply.Choices[0].FinishReason {
	case "length":
		return Message{}, errors.New("大模型的回答被截断")
	case "content_filter":
		return Message{}, errors.New("大模型拒绝回答")
	}
	got := reply.Choices[0].Message
	message := Message{Role: "assistant", Content: got.Content, Reasoning: got.Reasoning}
	for _, call := range got.ToolCalls {
		if call.ID == "" || call.Function.Name == "" {
			return Message{}, unreadable
		}
		message.ToolCalls = append(message.ToolCalls, ToolCall{ID: call.ID, Name: call.Function.Name, Arguments: call.Function.Arguments})
	}
	if len(message.ToolCalls) == 0 && strings.TrimSpace(message.Content) == "" {
		return Message{}, errors.New("大模型的回答是空的")
	}
	return message, nil
}
