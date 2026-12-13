package provider

import (
	"doubo/server/internal/core"
	"strings"
	"testing"
)

func TestOnlyPicturesSurvivesFollowUpsAndConfirmation(t *testing.T) {
	s := story(t)
	s.save(s.turn("参考视频、猫和配乐", "source", "actor", "music"), memoryPlan("参考@视频2，猫用@图片2，配乐@音频1。"))
	current := s.turn("其他不变，只用图片，继续生成")
	revised := markedPlan(t.Context(), s, current, memoryPlan("猫趴在窗边。"))
	if !strings.Contains(revised, "@图片2") || strings.Contains(revised, "@视频") || strings.Contains(revised, "@音频") {
		t.Fatal(revised)
	}
	s.save(current, revised)
	lost := memoryPlan("猫用@图片2，配乐@音频1。")
	check := func(q string) {
		t.Helper()
		if got := markedPlan(t.Context(), s, s.turn(q), lost); strings.Contains(got, "```plan") {
			t.Errorf("removed music reappeared: %s", got)
		}
	}
	check("再改一下结尾")
	gen := s.turn("猫用@图片1。", "actor")
	gen.Input.Kind, gen.Input.Purpose = "video", ""
	s.save(gen, "asset:made")
	check("只改第一镜")
	if got := markedPlan(t.Context(), s, s.turn("继续修改，恢复配乐"), lost); !strings.Contains(got, "```plan") {
		t.Fatal(got)
	}
}

func TestProjectMemoryRebuildsOldSnapshotWithoutDowngradingFutureOnes(t *testing.T) {
	for _, schema := range []int{1, 2, memorySchema + 1} {
		ctx := t.Context()
		s := story(t)
		old := s.turn("只用图片", "actor")
		s.save(old, memoryPlan("用@图片2"))
		var c projectCheckpoint
		c.State.Schema, c.State.LastAt, c.State.LastID, c.State.Total = schema, old.CreatedAt, old.ID, 1
		c.State.Memory.Files = map[string]string{"图片2": "actor"}
		row, err := s.Put(ctx, memoryTable, core.Record{ID: "proj", Owner: "u", Data: core.Data(c)}, 0)
		if err != nil {
			t.Fatal(err)
		}
		m := projectMemory(ctx, s, s.turn("只改开头"), map[string]string{"图片2": "actor"})
		if !m.WithoutVideo || !m.WithoutAudio || m.WithoutImage {
			t.Errorf("schema %d did not rebuild", schema)
		}
		after, err := s.Get(ctx, memoryTable, "proj")
		if err != nil {
			t.Fatal(err)
		}
		if schema > memorySchema && after.Version != row.Version {
			t.Fatal("downgraded future snapshot")
		}
		if schema < memorySchema && after.Version != row.Version+1 {
			t.Fatal("old snapshot not upgraded")
		}
	}
}

func TestWorkerRejectsIncompleteProjectLabels(t *testing.T) {
	s := story(t)
	row, _ := s.Get(t.Context(), "agent_sessions", "proj")
	s.session.Assets = append([]string{"lost"}, s.session.Assets...)
	row.Data = core.Data(s.session)
	if _, err := s.Put(t.Context(), "agent_sessions", row, row.Version); err != nil {
		t.Fatal(err)
	}
	j := s.turn("用之前的猫", "actor")
	body := map[string]any{"messages": []any{map[string]any{"role": "user", "content": j.Input.Prompt}}}
	if err := chatHistory(t.Context(), s, j, body, nil); err == nil {
		t.Fatal("incomplete labels sent to chat model")
	}
	if got := markedPlan(t.Context(), s, j, memoryPlan("猫用@图片2")); strings.Contains(got, "```plan") {
		t.Fatal("unverified card", got)
	}
}

func TestDeclinedFilesInShotsCannotReachGeneration(t *testing.T) {
	ctx := t.Context()
	s := story(t)
	j := s.turn("只用图片，帮我出一版方案", "actor")
	for _, name := range []string{"视频1", "音频1"} {
		reply := "```plan\n" + `{"kind":"video","prompt":"猫用@图片2。","shots":[{"scene":"门口","asset":"` + name + `"}]}` + "\n```"
		if got := markedPlan(ctx, s, j, reply); strings.Contains(got, "```plan") {
			t.Fatal(got)
		}
	}
}

func TestWorkerNeverUsesAnotherOwnersAsset(t *testing.T) {
	s := story(t)
	ctx := t.Context()
	if _, err := s.Put(ctx, "assets", core.Record{ID: "private", Owner: "other", Data: core.Data(map[string]string{"type": "image/png"})}, 0); err != nil {
		t.Fatal(err)
	}
	row, _ := s.Get(ctx, "agent_sessions", "proj")
	s.session.Assets = append(s.session.Assets, "private")
	row.Data = core.Data(s.session)
	if _, err := s.Put(ctx, "agent_sessions", row, row.Version); err != nil {
		t.Fatal(err)
	}
	if got := markedPlan(ctx, s, s.turn("按这版生成"), memoryPlan("@图片3")); strings.Contains(got, "```plan") {
		t.Fatal(got)
	}
}
