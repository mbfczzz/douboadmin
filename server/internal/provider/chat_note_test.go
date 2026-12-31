package provider

import (
	"context"
	"doubo/server/internal/core"
	"doubo/server/internal/store"
	"strings"
	"testing"
	"time"
)

// The account note goes with an Agent project turn's message (text or text
// and pictures): never into the system prompt or the earlier turns, so the
// cached prefix stays the same and an old note is never sent again. AI 写脚本
// (no project, no purpose) and other chat get none.
func TestTheAccountNoteGoesWithThisTurnOnly(t *testing.T) {
	s, ctx := store.NewMemory(), t.Context()
	_, _ = s.Put(ctx, "agent_sessions", core.Record{ID: "proj", Owner: "u", Data: core.Data(core.AgentSession{Skill: "store"})}, 0)
	old := core.NewJob("u", core.NewID(), core.JobInput{Kind: "chat", Prompt: "第一版方案", Purpose: "agent", SessionID: "proj", Assets: []string{}})
	old.CreatedAt = time.Now().UTC().Add(-time.Hour)
	_, _ = s.CreateJob(ctx, old)
	c, _ := s.Claim(ctx)
	_ = s.Finish(ctx, c, "回复", "")
	AgentNote = func(_ context.Context, j core.Job) string { return "【账户】可用积分：5 积分。" + j.UserID }
	defer func() { AgentNote = nil }()
	turn := func(purpose, session string, content any) []any {
		j := core.NewJob("u", "now", core.JobInput{Kind: "chat", Prompt: "为什么失败", Purpose: purpose, SessionID: session})
		body := map[string]any{"messages": []any{map[string]any{"role": "user", "content": content}}}
		if err := chatHistory(ctx, s, j, body, nil); err != nil {
			t.Fatal(err)
		}
		return body["messages"].([]any)
	}
	msgs := turn("agent", "proj", "为什么失败")
	last := msgs[len(msgs)-1].(map[string]any)["content"].(string)
	if !strings.HasPrefix(last, "【账户】可用积分：5 积分。u") || !strings.HasSuffix(last, "【用户这次说】\n为什么失败") {
		t.Fatal(last)
	}
	for _, m := range msgs[:len(msgs)-1] {
		if strings.Contains(m.(map[string]string)["content"], "【账户】") {
			t.Fatal("the note left this turn", m)
		}
	}
	pictures := turn("agent", "proj", []any{map[string]string{"type": "text", "text": "看图"}, map[string]any{"type": "image_url"}})
	parts := pictures[len(pictures)-1].(map[string]any)["content"].([]any)
	if text := parts[0].(map[string]string)["text"]; !strings.HasPrefix(text, "【账户】") || !strings.HasSuffix(text, "看图") || len(parts) != 2 {
		t.Fatal(parts)
	}
	for _, other := range [][]any{turn("", "", "写一个探店脚本"), turn("copywriting", "", "写文案")} {
		if content := other[len(other)-1].(map[string]any)["content"].(string); strings.Contains(content, "【账户】") {
			t.Fatal("a turn outside the Agent got the note", content)
		}
	}
}

// The lines of a film that was made are not to be kept in the next one.
func TestTheNextFilmIsNotToldOfTheLastLines(t *testing.T) {
	for _, q := range []string{"再做一条，讲过年礼盒的，还是这个人", "下一条做羊肉卷礼盒，过年卖", "大家看，今天的茶园可真热闹！跑步的朋友们早早就到了，精神头十足，咱们备好了热茶，跑完来一杯。"} {
		s := story(t)
		turn := func(q string, assets ...string) core.Job {
			j := s.turn(q, assets...)
			j.Input.AgentTurn = &core.AgentTurn{Card: true, Post: &core.PostTools{}}
			return j
		}
		const plan = "主角参考@图片2。\n镜头1：女士开口说：“一杯热茶，窗外飘雪。”\n镜头2：女士开口说：“人忙了一年，也该坐下来歇一歇。”"
		s.save(turn("口播文案：一杯热茶，窗外飘雪。人忙了一年，也该坐下来歇一歇。", "actor"), memoryPlan(plan))
		film := s.turn(strings.Replace(plan, "@图片2", "@图片1", 1), "actor") // a job numbers its files by itself
		film.Input.Kind, film.Input.Purpose, film.Input.Duration = "video", "", 15
		film.Input.Mode, film.Input.Model = "omni_ref", "m"
		s.save(film, "https://x/y.mp4")
		if note := s.request(projectTurn(t.Context(), s, turn(q), true)); strings.Contains(note, "用户前面给过的台词仍要") {
			t.Errorf("%s: the model is told to keep the last film's lines", q)
		}
	}
}
