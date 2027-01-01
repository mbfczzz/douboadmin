package llm

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// A call comes in pieces, with the reasoning before it. Both go back with the
// tool's answer as the two providers want them.
func TestAToolCallIsPutTogetherAndAnswered(t *testing.T) {
	var asked map[string]any
	parts := sse(`{"choices":[{"delta":{"reasoning_content":"先看"}}]}`, `{"choices":[{"delta":{"reasoning_content":"时长。","encrypted_content":"c2VhbA=="}}]}`,
		`{"choices":[{"delta":{"tool_calls":[{"index":0,"id":"a","type":"function","function":{"name":"make_plan","arguments":""}}]}}]}`,
		`{"choices":[{"delta":{"tool_calls":[{"index":0,"function":{"arguments":"{\"duration\":"}}]}}]}`,
		`{"choices":[{"delta":{"tool_calls":[{"index":0,"function":{"arguments":"15}"}},{"index":1,"id":"b","function":{"name":"hand_over","arguments":"{}"}}]},"finish_reason":"tool_calls"}]}`,
		`{"choices":[],"usage":{"prompt_tokens":12,"completion_tokens":5}}`, "[DONE]")
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewDecoder(r.Body).Decode(&asked)
		parts(w, r)
	}))
	defer srv.Close()
	named := []string{}
	got, err := (&Client{BaseURL: srv.URL, Key: "k"}).Chat(t.Context(), Request{Model: "deepseek-flash", Think: "low", Tools: []Tool{{Name: "make_plan", Description: "d", Parameters: map[string]any{"type": "object"}}},
		OnCall: func(name string) { named = append(named, name) }})
	if err != nil || got.Text != "" || len(got.Calls) != 2 || got.Calls[0] != (ToolCall{"a", "make_plan", `{"duration":15}`}) || got.Calls[1].Name != "hand_over" || got.Usage.Output != 5 || len(named) != 2 {
		t.Fatalf("%+v %v %v", got, err, named)
	}
	if asked["reasoning_effort"] != "low" || asked["thinking"].(map[string]any)["type"] != "enabled" || asked["tools"].([]any)[0].(map[string]any)["type"] != "function" {
		t.Fatal(asked)
	}
	back := got.Message()
	if back["reasoning_content"] != "先看时长。" || back["encrypted_content"] != "c2VhbA==" || len(back["tool_calls"].([]map[string]any)) != 2 {
		t.Fatal(back)
	}
	if answer := got.Calls[0].Result("好"); answer["tool_call_id"] != "a" || answer["role"] != "tool" {
		t.Fatal(answer)
	}
	// It was asked to reason and gave none: DeepSeek still wants the field.
	if m := (Reply{Text: "好", thinks: true}).Message(); m["reasoning_content"] != "" {
		t.Fatal(m)
	}
}

// 方舟's guide joins the name of a call from pieces; others send it whole, or
// again with every piece.
func TestTheNameOfACallMayComeInPieces(t *testing.T) {
	for name, pieces := range map[string][]string{"in pieces": {"make", "_plan", ""}, "again": {"make_plan", "make_plan", ""}} {
		events := []string{}
		for _, one := range pieces {
			events = append(events, `{"choices":[{"delta":{"tool_calls":[{"index":0,"id":"a","function":{"name":"`+one+`","arguments":""}}]}}]}`)
		}
		srv := httptest.NewServer(sse(append(events, "[DONE]")...))
		got, err := (&Client{BaseURL: srv.URL, Key: "k"}).Chat(t.Context(), Request{Model: "doubao-seed-2-1-lite"})
		if srv.Close(); err != nil || len(got.Calls) != 1 || got.Calls[0].Name != "make_plan" {
			t.Errorf("%s: %+v %v", name, got.Calls, err)
		}
	}
}

// A provider that gives up in the middle has not finished a plan; and what
// 豆包 may write, its reasoning counted, has a name of its own there.
func TestHalfAPlanIsNone(t *testing.T) {
	var asked map[string]any
	parts := sse(`{"choices":[{"delta":{"content":"好"},"finish_reason":"insufficient_system_resource"}]}`, "[DONE]")
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		asked = nil
		_ = json.NewDecoder(r.Body).Decode(&asked)
		parts(w, r)
	}))
	defer srv.Close()
	c, tools := &Client{BaseURL: srv.URL, Key: "k"}, []Tool{{Name: "make_plan", Parameters: map[string]any{"type": "object"}}}
	if _, err := c.Chat(t.Context(), Request{Model: "deepseek-flash", MaxTokens: 9, Think: "low", Tools: tools}); err == nil || asked["max_tokens"] != 9.0 {
		t.Fatal(err, asked)
	}
	if got, err := c.Chat(t.Context(), Request{Model: "doubao-seed-2-1-lite", MaxTokens: 9, Think: "low"}); err != nil || got.Text != "好" || asked["max_completion_tokens"] != 9.0 || asked["max_tokens"] != nil {
		t.Fatal(got, err, asked)
	}
}

func TestAnAnswerInOnePieceCanCallTools(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"choices":[{"message":{"content":null,"tool_calls":[{"id":"a","function":{"name":"x","arguments":"{}"}},{"id":"b","function":{"name":"y","arguments":"{}"}}]}}]}`))
	}))
	defer srv.Close()
	got, err := (&Client{BaseURL: srv.URL, Key: "k"}).Chat(t.Context(), Request{Model: "m"})
	if err != nil || len(got.Calls) != 2 || got.Calls[1].Name != "y" {
		t.Fatalf("%+v %v", got, err)
	}
}

// Two calls whose pieces come by turns are two calls, and what nobody here reads
// fails no reply for the shape that it has.
func TestPiecesByTurnsAndOddShapes(t *testing.T) {
	stream := func(events ...string) Reply {
		t.Helper()
		got, err := readStream(strings.NewReader("data: "+strings.Join(append(events, "[DONE]"), "\n\ndata: ")+"\n\n"), nil, nil)
		if err != nil {
			t.Fatal(err)
		}
		return got
	}
	piece := func(index, name, arguments string) string {
		return `{"choices":[{"delta":{"tool_calls":[{"index":` + index + `,"function":{"name":"` + name + `","arguments":"` + arguments + `"}}]}}]}`
	}
	if got := stream(piece("0", "edit_plan", "{"), piece("1", "edit_plan", "["), piece("0", "", "}"), piece("1", "", "]")); len(got.Calls) != 2 || got.Calls[0].Arguments != "{}" || got.Calls[1].Arguments != "[]" {
		t.Error(got.Calls)
	}
	for _, odd := range []string{`"reasoning_content":{"a":1}`, `"encrypted_content":["x"]`, `"tool_calls":{}`, `"tool_calls":[{"index":"0"}]`, `"tool_calls":[{"function":{"arguments":{}}}]`, `"reasoning_content":null,"tool_calls":null`} {
		if got := stream(`{"choices":[{"delta":{"content":"好的。",` + odd + `}}]}`); got.Text != "好的。" {
			t.Error(odd, got.Text)
		}
	}
}
