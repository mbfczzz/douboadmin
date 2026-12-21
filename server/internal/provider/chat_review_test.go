package provider

import (
	"context"
	"doubo/server/internal/core"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

const draftForReview = "给你一版。\n```plan\n" + `{"kind":"video","title":"回家","duration":15,"prompt":"镜头1：椅背上搭着风衣。镜头2：她穿着同一件风衣推门进来。镜头3：两人落座。","shots":[{"scene":"椅背上搭着风衣"},{"scene":"她推门进来"},{"scene":"两人落座"}]}` + "\n```"
const fixChair = `{"fixes":[{"before":"椅背上搭着风衣","after":"椅背空着"}]}`

func TestAgentReviewFailuresLeaveValidatedReplyAlone(t *testing.T) {
	s := story(t)
	job := s.turn("帮我做个生活短剧，不要字幕。")
	baseline := markedPlan(t.Context(), s, job, draftForReview)
	if !strings.Contains(baseline, "【画面文字限制】") {
		t.Fatal(baseline)
	}
	for _, tc := range []struct {
		result string
		err    error
	}{
		{"{}", nil}, {"坏数据", nil}, {fixChair, context.DeadlineExceeded}, {fixChair, ErrAskTruncated},
		{"内部信息", errors.New("private error")},
		{`{"fixes":[{"before":"两人落座","after":"@图片3"}]}`, nil},
	} {
		n := 0
		got := finishAgentPlan(t.Context(), s, job, draftForReview, func(ctx context.Context, system, input string) (string, error) {
			n++
			if until, ok := ctx.Deadline(); !ok || time.Until(until) > 12*time.Second {
				t.Fatal("unbounded review")
			}
			if !strings.Contains(input, "不要字幕") || !strings.Contains(system, "审核师") {
				t.Fatal(input)
			}
			return tc.result, tc.err
		})
		if got != baseline || n != 1 {
			t.Fatal(n, got)
		}
	}
	never := func(context.Context, string, string) (string, error) {
		t.Fatal("review should not run")
		return "", nil
	}
	fast, cancel := context.WithTimeout(t.Context(), time.Second)
	defer cancel()
	if got := finishAgentPlan(fast, s, job, draftForReview, never); got != baseline {
		t.Fatal(got)
	}
	for _, text := range []string{"你好！", memoryPlan("一朵花"), strings.Replace(draftForReview, "两人落座。", "参考@图片9。", 1)} {
		if got := finishAgentPlan(t.Context(), s, job, text, never); got != markedPlan(t.Context(), s, job, text) {
			t.Fatal(got)
		}
	}
	if err := StopChat(t.Context(), s, job.ID, job.UserID); err != nil {
		t.Fatal(err)
	}
	if got := finishAgentPlan(t.Context(), s, job, draftForReview, never); got != baseline {
		t.Fatal(got)
	}
}

func TestAgentReviewUsesProjectNotesNotPrivateContext(t *testing.T) {
	s := story(t)
	for _, id := range []string{"actor", "oldpic"} {
		if _, err := s.Put(t.Context(), "picture_notes", core.Record{ID: id, Owner: "u", Data: core.Data(pictureNote{Status: "done", Kind: "人物照", Note: id + "人物说明"})}, 0); err != nil {
			t.Fatal(err)
		}
	}
	job := s.turn("按图片2做一条短剧")
	raw := strings.Replace(draftForReview, "镜头1：", "女主使用@图片2。镜头1：", 1)
	raw = strings.Replace(raw, "给你一版", "不要发送聊天头", 1)
	checked := false
	got := finishAgentPlan(t.Context(), s, job, raw, func(ctx context.Context, system, input string) (string, error) {
		checked = true
		if strings.Contains(input, "oldpic人物说明") || !strings.Contains(input, "actor人物说明") || strings.Contains(input, "不要发送聊天头") || strings.Contains(input, job.ID) {
			t.Fatal(input)
		}
		return fixChair, nil
	})
	if !checked || !strings.Contains(got, "椅背空着") || !strings.Contains(got, "@图片2") {
		t.Fatal(got)
	}
	job.Input.Prompt = "按这个做 https://media.example.org/?signature=private"
	if got := finishAgentPlan(t.Context(), s, job, raw, func(context.Context, string, string) (string, error) { t.Fatal("signed URL sent"); return "", nil }); !strings.Contains(got, "椅背上搭着风衣") {
		t.Fatal(got)
	}
}

func TestAgentReviewNarrowsBothPersonPromptsWithEvidence(t *testing.T) {
	s := story(t)
	addReferenceModel(t, s)
	raw := "```plan\n" + `{"kind":"video","prompt":"编辑@视频1。主播使用@图片1。","editVideo":"@视频1","faceReplacement":{"videoMode":"motion","faces":[{"role":"主播","image":"@图片1"}]}}` + "\n```"
	j := s.turn("替换@视频1中的人物，动的只有五官，别动其他地方，不要字幕")
	j.Input.AgentTurn = &core.AgentTurn{Editors: []string{"编辑模型"}, EditVideos: []string{"视频1"}}
	base := markedPlan(t.Context(), s, j, raw)
	if !strings.Contains(base, "不能出现原片服装") {
		t.Fatal(base)
	}
	run := func(evidence string) string {
		return finishAgentPlan(t.Context(), s, j, raw, func(_ context.Context, _, input string) (string, error) {
			if !strings.Contains(input, `"scopeOnly":true`) {
				t.Fatal(input)
			}
			return `{"scope":"keepLook","evidence":"` + evidence + `"}`, nil
		})
	}
	if got := run("脸部原话不存在"); got != base {
		t.Fatal(got)
	}
	got := run("动的只有五官")
	for _, want := range []string{"将@视频1中的主播替换为@图片1中的人物", "保留原片身形", "保留原片发型", "保留原片服装", core.RemoveCaptionLine} {
		if strings.Count(got, want) != 2 {
			t.Fatal(want, got)
		}
	}
	if !strings.Contains(got, `"editMode":true`) || strings.Contains(got, "不能出现原片服装") || strings.Contains(got, core.ReferenceTip) {
		t.Fatal(got)
	}
}

func TestDirectAgentReviewOneExtraCallNoExtraCharge(t *testing.T) {
	s, p, j, _ := directFixture(t, "", 200)
	j.Input.SessionID = "proj"
	j.Input.Prompt = "做一条生活短剧"
	if _, err := s.Put(t.Context(), "agent_sessions", core.Record{ID: "proj", Owner: j.UserID, Data: core.Data(core.AgentSession{Skill: "general"})}, 0); err != nil {
		t.Fatal(err)
	}
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Messages []struct{ Role, Content string }
			Model    string
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			t.Error(err)
		}
		text, usage := draftForReview, 100
		if calls.Add(1) > 1 {
			if r.URL.Path != "/chat/completions" || len(req.Messages) != 2 || req.Messages[0].Content != core.PlanReviewGuide || req.Model != "deepseek-chat" {
				t.Errorf("unexpected review %#v", req)
			}
			text, usage = fixChair, 900
		}
		_, _ = w.Write(core.Data(map[string]any{"choices": []any{map[string]any{"message": map[string]string{"content": text}}}, "usage": map[string]int{"prompt_tokens": usage, "completion_tokens": usage}}))
	}))
	defer srv.Close()
	p.Clients["deepseek"].BaseURL = srv.URL
	for range 2 {
		got, err := p.Generate(t.Context(), j)
		if err != nil || strings.Count(got, "椅背空着") != 2 || strings.Contains(got, "fixes") || calls.Load() != 2 {
			t.Fatal(calls.Load(), got, err)
		}
	}
	if _, bill := funds(t, s, j.ID); bill.InputTokens != 100 || bill.OutputTokens != 100 || bill.UsedUnits == nil {
		t.Fatal(bill)
	}
}

func TestRelayReviewsFreshChatOnceAndNeverResubmits(t *testing.T) {
	var calls atomic.Int32
	p, _ := fixture(t, func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		_, _ = w.Write(core.Data(map[string]any{"choices": []any{map[string]any{"message": map[string]string{"content": draftForReview}}}}))
	})
	ctx := t.Context()
	m := core.Model{Kind: "chat", Key: "via-relay", ID: "relay", Available: true, Published: true}
	_, _ = p.Store.Put(ctx, "models", core.Record{ID: m.ID, Data: core.Data(m)}, 0)
	_, _ = p.Store.Put(ctx, "agent_sessions", core.Record{ID: "proj", Owner: "u", Data: core.Data(core.AgentSession{Skill: "general"})}, 0)
	in := core.JobInput{Kind: "chat", Purpose: "agent", SessionID: "proj", Model: m.ID, Prompt: "拍短剧"}
	j := core.NewJob("u", "fresh", in)
	reviews := 0
	p.Review = func(context.Context, string, string) (string, error) { reviews++; return fixChair, nil }
	for range 2 {
		got, err := p.Generate(ctx, j)
		if err != nil || reviews != 1 || calls.Load() != 1 || strings.Count(got, "椅背空着") != 2 {
			t.Fatal(reviews, calls.Load(), got, err)
		}
	}
	resume := core.NewJob("u", "resume", in)
	_, _ = p.Store.Put(ctx, "executions", core.Record{ID: resume.ID, Data: core.Data(Execution{Phase: "output", Result: draftForReview})}, 0)
	if got, err := p.Generate(ctx, resume); err != nil || reviews != 1 || calls.Load() != 1 || got != draftForReview {
		t.Fatal(reviews, calls.Load(), got, err)
	}
}

func TestStopDuringAgentReviewKeepsCheckedDraft(t *testing.T) {
	s := story(t)
	job := s.turn("拍一个生活短剧")
	fired := false
	got := finishAgentPlan(t.Context(), s, job, draftForReview, func(ctx context.Context, _, _ string) (string, error) {
		fired = true
		if err := StopChat(t.Context(), s, job.ID, job.UserID); err != nil {
			t.Fatal(err)
		}
		select {
		case <-ctx.Done():
		case <-time.After(2 * time.Second):
			t.Fatal("review not cancelled")
		}
		return fixChair, nil
	})
	if !fired || got != draftForReview {
		t.Fatal(fired, got)
	}
}

func TestReviewHonorsImageAndVideoPromptLimits(t *testing.T) {
	ctx := t.Context()
	s := story(t)
	for _, kind := range []string{"image", "video"} {
		const visual = "椅背上搭着风衣。女子穿风衣走近。"
		m := core.Model{ID: kind, Kind: kind, Key: "private-" + kind, Published: true, Available: true}
		m.Settings.MaxPromptChars = len([]rune(visual))
		if _, err := s.Put(ctx, "models", core.Record{ID: m.ID, Data: core.Data(m)}, 0); err != nil {
			t.Fatal(err)
		}
		raw := "```plan\n" + string(core.Data(map[string]string{"kind": kind, "prompt": visual})) + "\n```"
		job := s.turn("帮我修复穿帮并出方案")
		var reviewed bool
		got := finishAgentPlan(ctx, s, job, raw, func(_ context.Context, _, input string) (string, error) {
			reviewed = true
			var r core.PlanReview
			if json.Unmarshal([]byte(input), &r) != nil || r.PromptLimit != m.Settings.MaxPromptChars || strings.Contains(input, m.Key) {
				t.Fatal(input)
			}
			return `{"fixes":[{"before":"椅背上搭着风衣","after":"椅背的上方没有任何多余的衣物"}]}`, nil
		})
		if !reviewed || got != raw {
			t.Fatal(kind, reviewed, got)
		}
	}
}

func TestReviewNoInlineMediaOrSignedLinks(t *testing.T) {
	s := story(t)
	for _, q := range []string{"参考 data:image/png;base64,QUJDRA== 拍短剧", "素材在 //cdn.example.org/a?X-Amz-Signature=private", "按这个视频拍 data:video/mp4;base64,QUJD"} {
		job := s.turn(q)
		got := finishAgentPlan(t.Context(), s, job, draftForReview, func(context.Context, string, string) (string, error) {
			t.Error("extra review received a media payload or signed link")
			return "{}", nil
		})
		if got != markedPlan(t.Context(), s, job, draftForReview) {
			t.Fatal(got)
		}
	}
}
