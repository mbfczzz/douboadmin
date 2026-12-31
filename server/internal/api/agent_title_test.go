package api

import (
	"doubo/server/internal/core"
	"encoding/json"
	"strings"
	"testing"
)

// The page names a project after its first plan. A name that WeChat refuses then
// is none the user gave: the project gets a plain one instead of an error, which
// the page met again on every visit.
func TestAProjectNamedByItsPlanIsNeverRefused(t *testing.T) {
	a, one, _ := secFixture(t)
	ctx := t.Context()
	var s sessionRow
	if w := call(a, "POST", "/api/agent/sessions", one, "", map[string]string{"skill": "product"}); w.Code != 201 || json.Unmarshal(w.Body.Bytes(), &s) != nil {
		t.Fatal(w.Code, w.Body.String())
	}
	path := "/api/agent/sessions/" + s.ID
	name := map[string]any{"version": s.Version, "title": "违规词换女主"}
	if w := call(a, "PUT", path, one, "", name); w.Code != 400 || !strings.Contains(w.Body.String(), unsafeText) {
		t.Fatal("a name of the user's own", w.Code, w.Body.String())
	}
	j := core.NewJob("user-a", "plan", core.JobInput{Kind: "chat", Purpose: "agent", SessionID: s.ID, Prompt: "换人", Assets: []string{}})
	if _, err := a.Store.CreateJob(ctx, j); err != nil {
		t.Fatal(err)
	}
	c, _ := a.Store.Claim(ctx)
	if err := a.Store.Finish(ctx, c, "好的。\n```plan\n{\"title\":\"违规词换女主\",\"prompt\":\"镜头1：她坐着。\"}\n```", ""); err != nil {
		t.Fatal(err)
	}
	w := call(a, "PUT", path, one, "", name)
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &s) != nil || !strings.HasPrefix(s.Data.Title, "创作 ") {
		t.Fatal(w.Code, w.Body.String())
	}
}
