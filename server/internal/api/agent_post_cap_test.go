package api

import (
	"bytes"
	"doubo/server/internal/core"
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"
)

// A chat turn carries what 后期 can do now only for a mini-program that can
// show such a plan, and only while AI混剪 is open: an older one, or a server
// that cannot render, keeps the Agent it had.
func TestPostPlansAreForMiniProgramsThatShowThem(t *testing.T) {
	for _, ready := range []bool{true, false} {
		a, user := mixFixture(t, ready)
		ctx := t.Context()
		chat := core.Model{ID: "chat", Key: "chat-fixture", Name: "对话", Kind: "chat", Published: true, Available: true}
		_, _ = a.Store.Put(ctx, "models", core.Record{ID: "chat", Data: core.Data(chat)}, 0)
		turn := func(key string, capabilities ...string) *core.AgentTurn {
			t.Helper()
			send := func(path string, body any) *httptest.ResponseRecorder {
				b, _ := json.Marshal(body)
				r := httptest.NewRequest("POST", path, bytes.NewReader(b))
				r.Header.Set(capabilityHeader, strings.Join(append([]string{capabilityAgentSkills}, capabilities...), ","))
				r.Header.Set("Authorization", "Bearer "+user)
				r.Header.Set("Idempotency-Key", key)
				w := httptest.NewRecorder()
				a.Handler().ServeHTTP(w, r)
				return w
			}
			var s sessionRow
			if w := send("/api/agent/sessions", map[string]string{"skill": "general"}); w.Code != 201 || json.Unmarshal(w.Body.Bytes(), &s) != nil {
				t.Fatal(key, w.Code, w.Body.String())
			}
			var job core.Job
			in := core.JobInput{Kind: "chat", Model: "chat", Prompt: "给这条视频加字幕", Assets: []string{}, SessionID: s.ID}
			if w := send("/api/jobs", in); w.Code != 202 || json.Unmarshal(w.Body.Bytes(), &job) != nil {
				t.Fatal(key, w.Code, w.Body.String())
			}
			stored, err := a.Store.Job(ctx, job.ID)
			if err != nil || stored.Input.AgentTurn == nil {
				t.Fatal(key, err)
			}
			return stored.Input.AgentTurn
		}
		if older := turn("older-client-1"); older.Film || older.Post != nil || older.Card {
			t.Fatalf("an older mini-program was given %+v", older)
		}
		if film := turn("film-client-1", capabilityAgentFilm); !film.Film || film.Post != nil {
			t.Fatalf("one that follows dramas only was given %+v", film)
		}
		newer := turn("newer-client-1", capabilityAgentFilm, capabilityAgentPost)
		if card := turn("card-client-1", capabilityAgentFilm, capabilityAgentPost, capabilityAgentCard); !card.Card || newer.Card {
			t.Fatal("which way is best is told to one whose card opens on it")
		}
		switch {
		case !newer.Film:
			t.Fatal("no dramas for the newest")
		case !ready && newer.Post != nil:
			t.Fatalf("后期 on a server that cannot render: %+v", newer.Post)
		case ready && (newer.Post == nil || strings.Join(newer.Post.Voices, ",") != "温柔女声,沉稳男声" || newer.Post.ReadMost <= 0 || newer.Post.Dub):
			t.Fatalf("what 后期 can do: %+v", newer.Post)
		}
	}
}
