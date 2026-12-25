package provider

import (
	"doubo/server/internal/core"
	"doubo/server/internal/store"
	"strings"
	"testing"
)

// 视频转白模 in the Agent: a turn that asks for it is answered in words that
// lead to its page (an older mini-program is given the prompt for 编辑模式),
// and is never read as swapping a person for a photo; no other turn hears of
// it, and a 白模 video used as the original of a swap is a swap as before.
func TestTheAgentLeadsToTheWhiteModelPage(t *testing.T) {
	s, ctx := store.NewMemory(), t.Context()
	addReferenceModel(t, s)
	for id, kind := range map[string]string{"p1": "image/jpeg", "v1": "video/mp4"} {
		_, _ = s.Put(ctx, "assets", core.Record{ID: id, Owner: "u", Data: core.Data(map[string]string{"type": kind})}, 0)
	}
	session := core.AgentSession{Skill: "general", Skills: []string{"general"}, Assets: []string{"p1", "v1"}}
	_, _ = s.Put(ctx, "agent_sessions", core.Record{ID: "proj", Owner: "u", Data: core.Data(session)}, 0)
	turn := func(prompt string, page bool) core.Job {
		t := &core.AgentTurn{Skills: []string{"general"}, Card: true, WhiteModel: page, Editors: []string{"HappyWan 编辑"}, EditVideos: []string{"视频1"}}
		return core.NewJob("u", core.NewID(), core.JobInput{Kind: "chat", SessionID: "proj", Prompt: prompt, AgentTurn: t})
	}
	const guide, words, person, edits, whole = "【本轮视频转白模】", "【本轮仅回复文字】", "【本轮人物替换】", "【本轮编辑模式】", "【本轮整人替换】"
	for _, q := range []string{"把这个视频转成白模", "把视频里的人换成白模", "视频转白膜", "把里面的人都换成白模，背景换成白色", "白模是什么"} {
		for _, page := range []bool{true, false} {
			j := turn(q, page)
			system, _ := sessionSystem(ctx, s, j, session)
			for _, want := range []string{guide, words} {
				if !strings.Contains(system, want) {
					t.Errorf("%q: not told %s", q, want)
				}
			}
			for _, not := range []string{person, edits, whole} {
				if strings.Contains(system, not) {
					t.Errorf("%q: told %s", q, not)
				}
			}
			if strings.Contains(system, "点「视频转白模」") != page || strings.Contains(system, core.WhiteModelPrompt) == page {
				t.Errorf("%q: page %v: %s", q, page, system[strings.Index(system, guide):])
			}
			// Its words are shown as they are: no mode is recommended beside them.
			const reply = "白模就是把视频里的人换成白色的人体模型。在「创作」页点「视频转白模」上传这段视频就可以。"
			if got := markedPlan(ctx, s, j, reply); got != reply {
				t.Errorf("%q: the reply: %s", q, got)
			}
		}
	}
	for _, q := range []string{"用这段白模视频做动作参考，把人换成图片1的人", "把白模换成图片1的人", "把视频里的女主换成图片1的人", "不继承白模的光头"} {
		if system, _ := sessionSystem(ctx, s, turn(q, true), session); strings.Contains(system, guide) {
			t.Errorf("%q: told of 转白模", q)
		}
	}
	// The original of a swap: a swap as any other.
	if system, _ := sessionSystem(ctx, s, turn("用这段白模视频做动作参考，把视频里的人换成图片1的人", true), session); !strings.Contains(system, whole) && !strings.Contains(system, edits) {
		t.Error("a swap with a 白模 original is no longer one")
	}
}
