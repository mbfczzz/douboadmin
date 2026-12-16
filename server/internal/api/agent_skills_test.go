package api

import (
	"doubo/server/internal/core"
	"doubo/server/internal/hotvideo"
	"encoding/json"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
)

// All skills are of one kind, grouped by category, each with how to use it;
// a project selects at most one. Older mini-programs see only the four skills
// they know; a project begun from a skill pins it (and keeps a Skill those
// older ones can read).
func TestAgentSkillsArePinned(t *testing.T) {
	a, one, _ := setup(t)
	skills := func(caps string) []core.AgentSkill {
		r := httptest.NewRequest("GET", "/api/agent/skills", nil)
		r.Header.Set(capabilityHeader, caps)
		w := httptest.NewRecorder()
		a.Handler().ServeHTTP(w, r)
		var out []core.AgentSkill
		_ = json.Unmarshal(w.Body.Bytes(), &out)
		return out
	}
	if old := skills(capabilityVisitorBrowse); len(old) != 4 || old[0].ID != "product" || old[3].ID != "general" || old[0].FollowUps != nil || old[0].Examples != nil {
		t.Fatal("older clients: the four, as they knew them:", old)
	}
	all := skills(capabilityAgentSkills)
	categories := map[string]bool{}
	for _, s := range all {
		categories[s.Category] = true
		if s.Usage == "" {
			t.Fatal("no usage:", s.ID)
		}
		if !slices.Contains([]string{"视频", "图片", "视频或图片", "文字", "辅助"}, s.Output) {
			t.Fatal("what it makes is not said:", s.ID, s.Output)
		}
		if s.ID == "douyin" {
			t.Fatal("抖音 data off: no 账号拆解")
		}
		if s.ID == "teardown" && (s.Link || !strings.Contains(s.Usage, "上传")) {
			t.Fatal("抖音 off: 拆解反推 takes an upload", s)
		}
		if s.ID == "remake" && (s.Link || !strings.Contains(s.Usage, "上传")) {
			t.Fatal("抖音 off: 一键复刻 takes an upload", s)
		}
	}
	offered := map[string]bool{}
	for _, s := range core.AgentSkills {
		if !core.RetiredAgentSkills[s.ID] {
			offered[s.Category] = true
		}
		if core.RetiredAgentSkills[s.ID] && slices.ContainsFunc(all, func(o core.AgentSkill) bool { return o.ID == s.ID }) {
			t.Fatal("a retired skill offered:", s.ID)
		}
	}
	if len(all) < 15 || len(categories) != len(offered) {
		t.Fatal(len(all), categories)
	}
	// Browsed by the problem each solves, in AgentSkillCategories order.
	at := map[string]int{}
	for i, c := range core.AgentSkillCategories {
		at[c] = i
	}
	for i := 1; i < len(all); i++ {
		if at[all[i].Category] < at[all[i-1].Category] {
			t.Fatal("out of category order:", all[i-1].ID, all[i].ID)
		}
	}
	var s sessionRow
	r := httptest.NewRequest("POST", "/api/agent/sessions", strings.NewReader(`{"skill":"optimize"}`))
	r.Header.Set(capabilityHeader, capabilityVisitorBrowse+","+capabilityAgentSkills)
	r.Header.Set("Authorization", "Bearer "+one)
	created := httptest.NewRecorder()
	a.Handler().ServeHTTP(created, r)
	_ = json.Unmarshal(created.Body.Bytes(), &s)
	if s.Data.Skill != "general" || strings.Join(s.Data.Skills, ",") != "optimize" {
		t.Fatal("begun from 提示词优化:", s.Data)
	}
	put := func(body map[string]any) (int, string) {
		w := call(a, "PUT", "/api/agent/sessions/"+s.ID, one, "", body)
		return w.Code, w.Body.String()
	}
	for _, bad := range []map[string]any{
		{"version": s.Version, "skills": []string{"nope"}},
		{"version": s.Version, "skills": []string{"remake", "copy"}},
		{"version": s.Version, "skills": []string{"remake", "optimize", "copy"}},
		{"version": s.Version, "skills": []string{"optimize", "optimize"}},
		{"version": s.Version, "skills": []string{"optimize", "review", "copy", "hook"}},
	} {
		if code, body := put(bad); code != 400 {
			t.Fatal(bad, code, body)
		}
	}
	code, body := put(map[string]any{"version": s.Version, "skills": []string{"remake"}})
	var row sessionRow
	if code != 200 || json.Unmarshal([]byte(body), &row) != nil || strings.Join(row.Data.Skills, ",") != "remake" {
		t.Fatal(code, body)
	}
	text := core.AgentSkillsText(row.Data.Skills)
	for _, want := range []string{"【本项目固定的技能：一键复刻】", "已使用：一键复刻", "技能：一键复刻"} {
		if !strings.Contains(text, want) {
			t.Fatal(want, text)
		}
	}
	if code, body = put(map[string]any{"version": row.Version, "skills": []string{}}); code != 200 {
		t.Fatal("unpinning all:", code, body)
	}
	var back struct {
		Data core.AgentSession `json:"data"`
	}
	_ = json.Unmarshal(call(a, "GET", "/api/agent/sessions/"+s.ID, one, "", nil).Body.Bytes(), &back)
	if got := core.AgentPinned(back.Data); len(got) != 0 {
		t.Fatal("none pinned stays none (not the skill it began with):", back.Data)
	}
}

func TestLegacyMultiSkillProjectOnlyUsesLastAvailableSelection(t *testing.T) {
	a, one, _ := setup(t)
	s := core.AgentSession{Skill: "general", Skills: []string{"remake", "copy", "douyin"}, Assets: []string{}}
	_, err := a.Store.Put(t.Context(), "agent_sessions", core.Record{ID: "legacy", Owner: "user-a", Data: core.Data(s)}, 0)
	if err != nil {
		t.Fatal(err)
	}
	var list []sessionRow
	var detail sessionRow
	if err := json.Unmarshal(call(a, "GET", "/api/agent/sessions", one, "", nil).Body.Bytes(), &list); err != nil || len(list) != 1 {
		t.Fatal(err, list)
	}
	if err := json.Unmarshal(call(a, "GET", "/api/agent/sessions/legacy", one, "", nil).Body.Bytes(), &detail); err != nil {
		t.Fatal(err)
	}
	in := core.JobInput{Kind: "chat", SessionID: "legacy"}
	if err := a.checkSession(t.Context(), "user-a", &in); err != nil {
		t.Fatal(err)
	}
	for _, got := range [][]string{list[0].Data.Skills, detail.Data.Skills, in.AgentTurn.Skills} {
		if !slices.Equal(got, []string{"copy"}) {
			t.Fatal(got)
		}
	}
	stored, err := a.Store.Get(t.Context(), "agent_sessions", "legacy")
	if err != nil || !strings.Contains(string(stored.Data), "remake") {
		t.Fatal("reading the project changed its stored selection", err)
	}
}

// A project from before pinning uses its one skill; 自由创作 is none.
func TestAgentPinnedFromBefore(t *testing.T) {
	if got := core.AgentPinned(core.AgentSession{Skill: "store"}); strings.Join(got, ",") != "store" {
		t.Fatal(got)
	}
	if got := core.AgentPinned(core.AgentSession{Skill: "general"}); len(got) != 0 {
		t.Fatal(got)
	}
	if got := core.AgentPinned(core.AgentSession{Skill: "store", Skills: []string{}}); len(got) != 0 {
		t.Fatal("unpinned all stays none", got)
	}
}

func TestTurnKeepsOnlyServerConfirmedPins(t *testing.T) {
	a, one, _ := setup(t)
	r := httptest.NewRequest("POST", "/api/agent/sessions", strings.NewReader(`{"skill":"general"}`))
	r.Header.Set(capabilityHeader, capabilityAgentSkills)
	r.Header.Set("Authorization", "Bearer "+one)
	w := httptest.NewRecorder()
	a.Handler().ServeHTTP(w, r)
	var row sessionRow
	if json.Unmarshal(w.Body.Bytes(), &row) != nil || row.ID == "" || row.Data.Skills == nil || len(row.Data.Skills) != 0 {
		t.Fatal("new free projects need modern empty pins", w.Body.String())
	}
	in := core.JobInput{Kind: "chat", SessionID: row.ID, AgentTurn: &core.AgentTurn{Skills: []string{"douyin"}}}
	if err := a.checkSession(t.Context(), "user-a", &in); err != nil || in.AgentTurn == nil || len(in.AgentTurn.Skills) != 0 {
		t.Fatal("client skills must not override server", err, in.AgentTurn)
	}
	var queued core.JobInput
	if err := json.Unmarshal(core.Data(in), &queued); err != nil || queued.AgentTurn.Skills == nil {
		t.Fatal("empty pins lost in job storage", err)
	}
	a.Hot = &hotvideo.Service{Client: &hotvideo.Client{BaseURL: "http://localhost", Key: "fixture"}}
	// 账号拆解 is retired: never newly pinned, an older project keeps it.
	if change := call(a, "PUT", "/api/agent/sessions/"+row.ID, one, "", map[string]any{"version": row.Version, "skills": []string{"douyin"}}); change.Code != 400 {
		t.Fatal("a retired skill newly pinned", change.Code, change.Body.String())
	}
	stored, _ := a.Store.Get(t.Context(), "agent_sessions", row.ID)
	var older core.AgentSession
	_ = json.Unmarshal(stored.Data, &older)
	older.Skills = []string{"douyin"}
	if _, err := a.Store.Put(t.Context(), "agent_sessions", core.Record{ID: row.ID, Owner: stored.Owner, Data: core.Data(older)}, stored.Version); err != nil {
		t.Fatal(err)
	}
	queued.Prompt = "分析这个账号 https://v.douyin.com/abc/"
	j := core.NewJob("user-a", "turn", queued)
	if len(j.Input.AgentTurn.Skills) != 0 {
		t.Fatal("later pin affected the earlier request")
	}
	if err := a.checkSession(t.Context(), "user-a", &j.Input); err != nil || !slices.Equal(j.Input.AgentTurn.Skills, []string{"douyin"}) {
		t.Fatal(err, j.Input.AgentTurn)
	}
	a.Hot = nil // no outbound request. The note still reports that the service is unavailable.
	if a.douyinNote(t.Context(), j) == "" {
		t.Fatal("account skill should now run")
	}
}

// An older mini-program's new project works as before: its one skill, no
// pinning (so no 「已使用」 line in replies it would show as text).
func TestOlderClientsProjectsAreNotPinned(t *testing.T) {
	a, one, _ := setup(t)
	r := httptest.NewRequest("POST", "/api/agent/sessions", strings.NewReader(`{"skill":"product"}`))
	r.Header.Set(capabilityHeader, capabilityVisitorBrowse)
	r.Header.Set("Authorization", "Bearer "+one)
	w := httptest.NewRecorder()
	a.Handler().ServeHTTP(w, r)
	var s sessionRow
	if w.Code != 201 || json.Unmarshal(w.Body.Bytes(), &s) != nil || s.Data.Skill != "product" || s.Data.Skills != nil {
		t.Fatal(w.Code, w.Body.String())
	}
	if got := core.AgentPinned(s.Data); strings.Join(got, ",") != "product" {
		t.Fatal(got)
	}
}
