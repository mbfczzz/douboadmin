package provider

import (
	"doubo/server/internal/core"
	"doubo/server/internal/media"
	"doubo/server/internal/store"
	"strings"
	"testing"
)

func TestAgentDuplicatePortraitFilesCannotProduceCards(t *testing.T) {
	for _, otherDigest := range []string{"same", "different", ""} {
		s, ctx := store.NewMemory(), t.Context()
		put := func(table, id string, data any) {
			t.Helper()
			if _, err := s.Put(ctx, table, core.Record{ID: id, Owner: "u", Data: core.Data(data)}, 0); err != nil {
				t.Fatal(err)
			}
		}
		put("assets", "p1", media.Asset{Type: "image/jpeg", ImageDigest: "same"})
		put("assets", "v1", media.Asset{Type: "video/mp4"})
		put("assets", "p2", media.Asset{Type: "image/jpeg", ImageDigest: otherDigest})
		put("agent_sessions", "p", core.AgentSession{Assets: []string{"p1", "v1", "p2"}})
		j := core.NewJob("u", core.NewID(), core.JobInput{Kind: "chat", SessionID: "p", Prompt: "复刻@视频1，女主换成@图片2，男主换成@图片1"})
		raw := "```plan\n" + `{"kind":"video","prompt":"参考@视频1。","faceReplacement":{"videoMode":"motion","faces":[{"role":"女主","image":"图片2"},{"role":"男主","image":"图片1"}]}}` + "\n```"
		got := markedPlan(ctx, s, j, raw)
		if otherDigest == "same" {
			if planBlock.MatchString(got) || !strings.Contains(got, "「女主」和「男主」使用了同一张人物图") {
				t.Fatal(got)
			}
		} else if !planBlock.MatchString(got) || !strings.Contains(got, "女主主体替换为@图片2") || !strings.Contains(got, "男主主体替换为@图片1") {
			t.Fatal(got)
		}
	}
}

// On a follow-up the model may return only a short scene description.
// Exercise the project checkpoint as well as both rendered prompt modes.
func TestProjectCastAppearanceAcrossTurns(t *testing.T) {
	s := story(t)
	ctx := t.Context()
	job := s.turn("复刻@视频2，女主换成@图片2，男主换成@图片1，女主保留原片服装，男主保留原片发型", "source", "actor", "oldpic")
	card := func(a, b string) string {
		return "```plan\n" + `{"kind":"video","prompt":"参考@视频2。","faceReplacement":{"videoMode":"motion","faces":[` + a + "," + b + `]}}` + "\n```"
	}
	const woman = `{"role":"女主","image":"@图片2"}`
	const man = `{"role":"男主","image":"@图片1"}`
	reply := markedPlan(ctx, s, job, card(woman, man))
	for _, tc := range []struct {
		request      string
		hairMentions int
	}{
		{"继续，时长改成8秒", 2},
		{"继续，男主发型按图", 0},
		{"时长改成9秒", 0},
	} {
		s.save(job, reply)
		job = s.turn(tc.request)
		reply = markedPlan(ctx, s, job, card(man, woman))
		if strings.Count(reply, "女主保留原片服装") != 2 || strings.Count(reply, "男主保留原片发型") != tc.hairMentions {
			t.Fatal(tc.request, reply)
		}
	}
}
