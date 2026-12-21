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
		} else if !planBlock.MatchString(got) || !strings.Contains(got, "女主替换为@图片2") || !strings.Contains(got, "男主替换为@图片1") {
			t.Fatal(got)
		}
	}
}
