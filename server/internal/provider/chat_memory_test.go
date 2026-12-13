package provider

import (
	"context"
	"doubo/server/internal/core"
	"doubo/server/internal/store"
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"
)

type projectStory struct {
	t *testing.T
	*store.Memory
	session core.AgentSession
	now     time.Time
}

func story(t *testing.T) *projectStory {
	s := &projectStory{t: t, Memory: store.NewMemory(), now: time.Now().Add(-5 * time.Minute)}
	for _, asset := range []struct{ id, typ string }{{"old", "video"}, {"oldpic", "image"}, {"source", "video"}, {"actor", "image"}, {"music", "audio"}} {
		_, err := s.Put(t.Context(), "assets", core.Record{ID: asset.id, Owner: "u", Data: core.Data(map[string]string{"type": asset.typ + "/test"})}, 0)
		if err != nil {
			t.Fatal(err)
		}
		s.session.Assets = append(s.session.Assets, asset.id)
	}
	s.session.Skill = "general"
	if _, err := s.Put(t.Context(), "agent_sessions", core.Record{ID: "proj", Owner: "u", Data: core.Data(s.session)}, 0); err != nil {
		t.Fatal(err)
	}
	return s
}
func (s *projectStory) turn(prompt string, assets ...string) core.Job {
	s.now = s.now.Add(time.Second)
	j := core.NewJob("u", core.NewID(), core.JobInput{Kind: "chat", Prompt: prompt, Assets: assets, Purpose: "agent", SessionID: "proj"})
	j.CreatedAt = s.now
	return j
}
func (s *projectStory) save(j core.Job, answer string) {
	s.t.Helper()
	ctx := s.t.Context()
	if _, err := s.CreateJob(ctx, j); err != nil {
		s.t.Fatal(err)
	}
	c, err := s.Claim(ctx)
	if err != nil || c.ID != j.ID {
		s.t.Fatal(c, err)
	}
	if err = s.Finish(ctx, c, answer, ""); err != nil {
		s.t.Fatal(err)
	}
}
func (s *projectStory) request(j core.Job) string {
	s.t.Helper()
	body := map[string]any{"messages": []any{map[string]any{"role": "user", "content": j.Input.Prompt}}}
	if err := chatHistory(s.t.Context(), s, j, body, nil); err != nil {
		s.t.Fatal(err)
	}
	messages := body["messages"].([]any)
	return messages[len(messages)-1].(map[string]any)["content"].(string)
}
func memoryPlan(prompt string) string {
	return "```plan\n" + string(core.Data(map[string]any{"kind": "video", "title": "猫吃粮", "prompt": prompt, "duration": 15, "ratio": "9:16", "resolution": "720p"})) + "\n```"
}

func TestOldProjectRecoversOriginalAcrossHundredTurns(t *testing.T) {
	s := story(t)
	s.save(s.turn("分析这个视频，保留猫的白胡子。不要字幕", "source"), "猫在窗边进食")
	s.save(s.turn("调整开头，改为10秒，16:9，1080p"), "开头用近景")
	for i := range 116 {
		s.save(s.turn(fmt.Sprintf("第%d个无关问题", i)), "回答")
	}
	other := s.turn("另一个项目", "old")
	other.Input.SessionID = "outside"
	s.save(other, "不要串项目")
	j := s.turn("按调整后的方案做一条")
	for i := range 2 {
		request := s.request(j)
		for _, want := range []string{"创作记忆", "@视频2", "猫在窗边进食", "白胡子", "10秒", "16:9", "1080p", "不要字幕"} {
			if !strings.Contains(request, want) {
				t.Errorf("read %d missing %s: %s", i, want, request)
			}
		}
		if strings.Contains(request, "不要串项目") || strings.Contains(request, "@视频1") {
			t.Fatal(request)
		}
	}
	got := markedPlan(t.Context(), s, j, memoryPlan("窗边近景。"))
	for _, want := range []string{"@视频2", "【画面文字限制】", `"duration":10`, `"ratio":"16:9"`, `"resolution":"1080p"`} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %s: %s", want, got)
		}
	}
	if strings.Contains(got, "@视频1") {
		t.Fatal(got)
	}
	if got := markedPlan(t.Context(), s, j, memoryPlan("用@视频1")); strings.Contains(got, "```plan") {
		t.Fatal("wrong video accepted", got)
	}
	if got := markedPlan(t.Context(), s, s.turn("继续修改，不带原视频"), memoryPlan("只写画面")); strings.Contains(got, "@视频") {
		t.Fatal(got)
	}
	row, err := s.Get(t.Context(), memoryTable, "proj")
	if err != nil || row.Owner != "u" || row.Version != 1 {
		t.Fatal(row, err)
	}
	if row, err = s.Get(t.Context(), "agent_sessions", "proj"); err != nil || row.Version != 1 {
		t.Fatal("read changed session", row, err)
	}
}

func TestConfirmedPlanUsesProjectNumbersAndSurvivesRevisions(t *testing.T) {
	s := story(t)
	s.save(s.turn("15秒，保持原声", "source", "actor", "music"), memoryPlan("编辑@视频2。女主用@图片2，配乐@音频1。"))
	j := s.turn("编辑@视频1。女主用@图片1，配乐@音频1。精调原话", "actor", "source", "music")
	j.Input.Kind, j.Input.Purpose, j.Input.Duration, j.Input.Ratio, j.Input.Resolution = "video", "", 12, "16:9", "1080p"
	s.save(j, "asset:created")
	current := s.turn("只改开头")
	note := s.request(current)
	if !strings.Contains(note, "已确认生成") || !strings.Contains(note, "精调原话") || strings.Contains(note, "@图片1") || strings.Contains(note, "@视频1") {
		t.Fatal(note)
	}
	got := markedPlan(t.Context(), s, current, memoryPlan("开场在门边。"))
	for _, want := range []string{"编辑@视频2", "@图片2", "配乐@音频1", `"duration":12`, `"ratio":"16:9"`} {
		if !strings.Contains(got, want) {
			t.Fatal(want, got)
		}
	}
	s.save(current, got)
	next := s.turn("继续调整")
	if note := s.request(next); !strings.Contains(note, "当前草案") {
		t.Fatal(note)
	}
	if note := s.request(s.turn("按上次确认的版本修改")); !strings.Contains(note, "精调原话") {
		t.Fatal(note)
	}
	if got := s.request(s.turn("用这张图做一个产品视频", "oldpic")); strings.Contains(got, "创作记忆") {
		t.Fatal(got)
	}
}

type noCheckpoint struct{ store.Store }

func (s noCheckpoint) Get(ctx context.Context, ns, id string) (core.Record, error) {
	if ns == memoryTable {
		return core.Record{}, fmt.Errorf("old database")
	}
	return s.Store.Get(ctx, ns, id)
}

func TestMemoryRevisionsIsolationAndLegacyFallback(t *testing.T) {
	s := story(t)
	first := s.turn("分析视频，必须保留红围巾", "source")
	s.save(first, "红色场景")
	earlier := s.turn("按这个生成")
	_ = s.request(earlier)
	revised := s.turn("分析视频，必须保留绿帽子", "old")
	revised.Input.Revises = first.ID
	s.save(revised, "绿色场景")
	later := s.turn("按这个生成")
	if note := s.request(later); strings.Contains(note, "红围巾") || !strings.Contains(note, "绿帽子") {
		t.Fatal(note)
	}
	if note := s.request(earlier); strings.Contains(note, "绿帽子") || !strings.Contains(note, "红围巾") {
		t.Fatal(note)
	}
	row, _ := s.Get(t.Context(), memoryTable, "proj")
	var snapshot projectCheckpoint
	if json.Unmarshal(row.Data, &snapshot) != nil || snapshot.State.LastID != revised.ID {
		t.Fatal("older worker rolled back state")
	}
	names := map[string]string{"source": "视频2", "old": "视频1"}
	mem := projectMemory(t.Context(), noCheckpoint{s}, later, names)
	if !strings.Contains(mem.Note(later.Input, nil), "绿帽子") {
		t.Fatal(mem)
	}
	later.UserID = "other"
	if memory := projectMemory(t.Context(), s, later, names); memory.Note(later.Input, nil) != "" {
		t.Fatal(memory)
	}
}
