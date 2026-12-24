package provider

import (
	"doubo/server/internal/core"
	"doubo/server/internal/store"
	"doubo/server/internal/vision"
	"strings"
	"testing"
)

func TestEditorMessages(t *testing.T) {
	for _, purpose := range []string{"prompt-optimize", "script-ad", "script-shop", "script-remake", "extract-image", "extract-video"} {
		in := core.JobInput{Kind: "chat", Purpose: purpose, Prompt: "猫粮广告"}
		body := map[string]any{"messages": []any{map[string]string{"role": "user", "content": in.Prompt}}}
		if err := chatHistory(t.Context(), store.NewMemory(), core.Job{Input: in}, body, nil); err != nil {
			t.Fatal(err)
		}
		msg := body["messages"].([]any)
		if len(msg) != 2 || msg[0].(map[string]string)["content"] != core.WritingDirection(in) ||
			msg[1].(map[string]string)["content"] != in.Prompt {
			t.Fatal(purpose, msg)
		}
	}
}

func TestTranscriptNoteKeepsOnlyWords(t *testing.T) {
	got := transcriptNote([]vision.Shot{
		{Action: "走到门口", Speech: "有人吗？", Caption: "有人吗？"},
		{Caption: "营业时间 09:00"},
		{Speech: "欢迎光临！"},
	})
	if got != "台词：有人吗？\n画面文字：营业时间 09:00\n台词：欢迎光临！" {
		t.Fatal(got)
	}
}

func TestLongVideoNoteRetainsTimeline(t *testing.T) {
	b := vision.Breakdown{Summary: strings.Repeat("铺垫", 1000)}
	for i := 0; i < 20; i++ {
		b.Shots = append(b.Shots, vision.Shot{Start: float64(i), End: float64(i + 1), Scene: "【主角】", Action: strings.Repeat("回望", 50) + "走出门口"})
	}
	note := noteOf(b)
	if len([]rune(note)) > videoNoteRunes || !strings.HasSuffix(note, "走出门口") || strings.Contains(note, "【") ||
		len(shotsOf(videoNote{Note: note})) != 20 {
		t.Fatal(note)
	}
	if got := boundedNote([]string{"片头", "片尾"}, videoNoteRunes); got != "片头\n片尾" {
		t.Fatal(got)
	}
}
