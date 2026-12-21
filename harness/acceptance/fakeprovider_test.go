package acceptance

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"strconv"
	"sync"
	"testing"
	"time"
)

// step is one scripted answer of the fake model provider: a call to the shell tool, or plain text.
type step struct {
	shell string // a command to run through the `shell` tool; empty for a text answer
	text  string
	// tool and args: a call to another tool than shell, with its JSON arguments
	tool string
	args string
}

// fakeProvider is a local OpenAI-compatible (Chat Completions, streamed) model provider that replays a scripted
// list of answers in order and keeps every request body it received.
type fakeProvider struct {
	URL string // base URL to give the agent, ending in /v1

	srv      *httptest.Server
	mu       sync.Mutex
	script   []step
	next     int
	requests []map[string]any
}

// startFakeProvider serves script on 127.0.0.1 until the test ends. A request without a `tools` array (the
// session-title request of OpenCode) gets a short text and does not consume a step.
func startFakeProvider(t *testing.T, script []step) *fakeProvider {
	t.Helper()
	p := &fakeProvider{script: script}
	p.srv = httptest.NewServer(http.HandlerFunc(p.serve))
	t.Cleanup(p.srv.Close)
	p.URL = p.srv.URL + "/v1"
	return p
}

// Requests returns the bodies of the chat requests that carry a `tools` array (the agent's turns, not its
// session-title request) received so far, in order.
func (p *fakeProvider) Requests() []map[string]any {
	p.mu.Lock()
	defer p.mu.Unlock()
	var out []map[string]any
	for _, r := range p.requests {
		if tools, _ := r["tools"].([]any); len(tools) > 0 {
			out = append(out, r)
		}
	}
	return out
}

func (p *fakeProvider) serve(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"object":"list","data":[{"id":"m","object":"model"}]}`)
		return
	}
	raw, _ := io.ReadAll(r.Body)
	var body map[string]any
	_ = json.Unmarshal(raw, &body)

	p.mu.Lock()
	p.requests = append(p.requests, body)
	st := step{text: "done"}
	if tools, _ := body["tools"].([]any); len(tools) == 0 {
		st = step{text: "Title"}
	} else {
		i := p.next
		p.next++
		if i < len(p.script) {
			st = p.script[i]
		}
	}
	id := p.next
	p.mu.Unlock()

	chunk := func(delta map[string]any, finish any) map[string]any {
		return map[string]any{"id": "c1", "object": "chat.completion.chunk", "created": 1, "model": "m",
			"choices": []any{map[string]any{"index": 0, "delta": delta, "finish_reason": finish}}}
	}
	var chunks []any
	if st.shell != "" || st.tool != "" {
		name, args := "shell", []byte(nil)
		if st.shell != "" {
			args, _ = json.Marshal(map[string]string{"command": st.shell})
		} else {
			name, args = st.tool, []byte(st.args)
		}
		chunks = []any{
			chunk(map[string]any{"role": "assistant", "content": nil, "tool_calls": []any{map[string]any{
				"index": 0, "id": "call_" + strconv.Itoa(id), "type": "function",
				"function": map[string]any{"name": name, "arguments": string(args)}}}}, nil),
			chunk(map[string]any{}, "tool_calls"),
		}
	} else {
		chunks = []any{chunk(map[string]any{"role": "assistant", "content": st.text}, nil), chunk(map[string]any{}, "stop")}
	}
	chunks = append(chunks, map[string]any{"id": "c1", "object": "chat.completion.chunk", "created": 1, "model": "m",
		"choices": []any{}, "usage": map[string]int{"prompt_tokens": 1, "completion_tokens": 1, "total_tokens": 2}})

	w.Header().Set("Content-Type", "text/event-stream")
	for _, c := range chunks {
		b, _ := json.Marshal(c)
		_, _ = w.Write([]byte("data: " + string(b) + "\n\n"))
	}
	_, _ = w.Write([]byte("data: [DONE]\n\n"))
}

// toolResults returns the content of every `tool` message of a request, in order.
func toolResults(req map[string]any) []string {
	var out []string
	msgs, _ := req["messages"].([]any)
	for _, m := range msgs {
		msg, _ := m.(map[string]any)
		if msg["role"] != "tool" {
			continue
		}
		switch c := msg["content"].(type) {
		case string:
			out = append(out, c)
		default:
			b, _ := json.Marshal(c)
			out = append(out, string(b))
		}
	}
	return out
}

// providerModeEnv, when set to a listen address, makes the test binary serve a fake provider instead of running
// tests: it is how a launcher starts the provider as a process of its own, inside a barrier.
const providerModeEnv = "ACCEPTANCE_FAKE_PROVIDER_ADDR"

// providerShellEnv is the shell command the provider process makes the model run.
const providerShellEnv = "ACCEPTANCE_FAKE_PROVIDER_SHELL"

// serveFakeProviderProcess serves until it is killed.
func serveFakeProviderProcess(addr string) int {
	p := &fakeProvider{script: []step{{shell: os.Getenv(providerShellEnv)}, {text: "done"}}}
	l, err := (&net.ListenConfig{}).Listen(context.Background(), "tcp", addr)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	_ = (&http.Server{Handler: http.HandlerFunc(p.serve), ReadHeaderTimeout: 10 * time.Second}).Serve(l)
	return 1
}
