package api

import (
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"

	"doubo/server/internal/core"
	"doubo/server/internal/settings"
)

// The operator switches the Agent's loop on for nobody, for some or for all.
// It is settled when a message is priced and sent, and stays with the job.
func TestTheLoopIsSwitchedOnByUser(t *testing.T) {
	u := newTalk(t)
	u.put("models", "priced", core.Model{ID: "priced", Key: "deepseek:priced", Name: "按量", Kind: "chat", Published: true, Available: true, Settings: core.ModelSettings{TokenInputPrice: 0.01, TokenOutputPrice: 0.04}})
	if _, err := u.a.Billing.Adjust(t.Context(), "user-a", "director-credit", "admin", "test", 1000000); err != nil {
		t.Fatal(err)
	}
	u.upload("p", "girl2", "image")
	u.put("users", "user-a", map[string]any{"phone": "13800000000", "name": "u"})
	send := func(path, caps string) (core.Job, int64) {
		t.Helper()
		u.sent++
		units := int64(1 << 40)
		body, _ := json.Marshal(core.JobInput{Kind: "chat", Model: "priced", Prompt: "做一条放风筝的视频", Assets: []string{}, SessionID: "p", ExpectedCostUnits: &units})
		r := httptest.NewRequest("POST", path, strings.NewReader(string(body)))
		r.Header.Set(capabilityHeader, caps)
		r.Header.Set("Authorization", "Bearer "+u.token)
		r.Header.Set("Idempotency-Key", "director-"+strings.Repeat("x", u.sent+8))
		w := httptest.NewRecorder()
		u.a.Handler().ServeHTTP(w, r)
		if w.Code >= 300 {
			t.Fatal(path, w.Code, w.Body.String())
		}
		var got struct {
			ID    string `json:"id"`
			Units int64  `json:"units"`
		}
		_ = json.Unmarshal(w.Body.Bytes(), &got)
		if got.ID == "" {
			return core.Job{}, got.Units
		}
		j, err := u.a.Store.Job(t.Context(), got.ID)
		if err != nil {
			t.Fatal(err)
		}
		return j, j.CostUnits
	}
	_, before := send("/api/jobs/quote", newestApp)
	for name, c := range map[string]struct {
		set  settings.Values
		caps string
		on   bool
	}{
		"nobody yet":             {settings.Values{}, newestApp, false},
		"somebody else":          {settings.Values{"AGENT_DIRECTOR": "some", "AGENT_DIRECTOR_USERS": "13900000000"}, newestApp, false},
		"by phone":               {settings.Values{"AGENT_DIRECTOR": "some", "AGENT_DIRECTOR_USERS": "13900000000， 13800000000"}, newestApp, true},
		"as people write it":     {settings.Values{"AGENT_DIRECTOR": "some", "AGENT_DIRECTOR_USERS": "139 0000 0000\n+86 138-0000-0000"}, newestApp, true},
		"by id":                  {settings.Values{"AGENT_DIRECTOR": "some", "AGENT_DIRECTOR_USERS": "user-a"}, newestApp, true},
		"everybody":              {settings.Values{"AGENT_DIRECTOR": "all"}, newestApp, true},
		"the list without some":  {settings.Values{"AGENT_DIRECTOR": "off", "AGENT_DIRECTOR_USERS": "user-a"}, newestApp, false},
		"an app without a card":  {settings.Values{"AGENT_DIRECTOR": "all"}, releasedApp, false},
		"an app before all this": {settings.Values{"AGENT_DIRECTOR": "all"}, "", false},
	} {
		u.a.Director = settings.DirectorOf(c.set)
		_, quoted := send("/api/jobs/quote", c.caps)
		j, held := send("/api/jobs", c.caps)
		if quoted != held {
			t.Errorf("%s: quoted %d, held %d", name, quoted, held)
		}
		if turn := j.Input.AgentTurn; turn == nil || turn.Director != c.on || turn.DirectorThinks != map[bool]string{true: "low", false: ""}[c.on] || turn.DirectorReads != c.on {
			t.Errorf("%s: %+v", name, turn)
		}
		if c.on && quoted <= before || !c.on && quoted != before {
			t.Errorf("%s: held %d, before %d", name, quoted, before)
		}
	}
	// A model behind the relay takes no tools: its turns are quoted as they always were.
	u.put("models", "relayed", core.Model{ID: "relayed", Key: "gpt-relay", Name: "中转", Kind: "chat", Published: true, Available: true, Settings: core.ModelSettings{TokenInputPrice: 0.01, TokenOutputPrice: 0.04}})
	in := core.JobInput{Kind: "chat", Model: "relayed", SessionID: "p", AgentTurn: &core.AgentTurn{}}
	u.a.Director = settings.DirectorOf(settings.Values{"AGENT_DIRECTOR": "all"})
	if u.a.directs(t.Context(), "user-a", &in); in.AgentTurn.Director {
		t.Error("a relayed model was marked")
	}
	in.Model = "priced"
	if u.a.directs(t.Context(), "user-a", &in); !in.AgentTurn.Director {
		t.Error("a direct model was not")
	}
	in.About = "work"
	if u.a.directs(t.Context(), "user-a", &in); in.AgentTurn.Director || in.AgentTurn.DirectorThinks != "" || in.AgentTurn.DirectorReads {
		t.Error("what was tapped on a work was marked")
	}
	if d := settings.DirectorOf(settings.Values{"AGENT_DIRECTOR": "all", "AGENT_DIRECTOR_THINK": "off", "AGENT_DIRECTOR_READ": "off"}); d.Thinks != "" || d.Reads {
		t.Error(d)
	}
}
