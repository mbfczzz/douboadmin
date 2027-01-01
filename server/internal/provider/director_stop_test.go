package provider

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"doubo/server/internal/core"
)

// The user stops a turn: what was written of an answer is kept and charged for,
// with what was sent for it; words from before a plan that was being put right
// are no answer, and the turn costs nothing.
func TestStoppingTheLoop(t *testing.T) {
	said := func(delta map[string]any) string {
		return "data: " + string(core.Data(map[string]any{"choices": []any{map[string]any{"delta": delta}}})) + "\n\n"
	}
	wrong := strings.TrimPrefix(strings.Replace(madeRight, "图片1", "图片9", 1), "make_plan ")
	for name, first := range map[string]bool{"in an answer": true, "while a plan is put right": false} {
		d := directedOf(t)
		j := d.ask("放风筝怎么拍", "oldpic")
		j.Input.Model, j.Input.AgentTurn = "chat", &core.AgentTurn{Card: true, Director: true}
		calls := 0
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			calls++
			w.Header().Set("Content-Type", "text/event-stream")
			_, _ = io.WriteString(w, said(map[string]any{"content": "放线要慢。"}))
			if calls == 1 && !first {
				_, _ = io.WriteString(w, said(map[string]any{"tool_calls": []any{map[string]any{"index": 0, "id": "a", "function": map[string]string{"name": "make_plan", "arguments": wrong}}}}))
				_, _ = fmt.Fprint(w, "data: {\"choices\":[],\"usage\":{\"prompt_tokens\":1000,\"completion_tokens\":100}}\n\ndata: [DONE]\n\n")
				return
			}
			w.(http.Flusher).Flush()
			for i := 0; i < 200 && first && Partial(r.Context(), d, j.ID) == ""; i++ {
				time.Sleep(5 * time.Millisecond)
			}
			if err := StopChat(r.Context(), d, j.ID, j.UserID); err != nil {
				t.Error(err)
			}
			<-r.Context().Done()
		}))
		d.chat.Clients["deepseek"].BaseURL = srv.URL
		got, err := d.chat.Generate(t.Context(), j)
		var e Execution
		row, _ := d.Get(t.Context(), "executions", j.ID)
		_ = json.Unmarshal(row.Data, &e)
		if first && (err != nil || got != "放线要慢。\n\n（已停止回复）" || e.InputTokens < 1000 || e.OutputTokens != 5 || calls != 1) {
			t.Errorf("%s: %q %v %+v", name, got, err, e)
		}
		if !first && (err == nil || err.Error() != "已停止回复" || e.Phase != "failed" || calls != 2) {
			t.Errorf("%s: %q %v %+v", name, got, err, e)
		}
		srv.Close()
	}
}
