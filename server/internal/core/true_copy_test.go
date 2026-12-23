package core

import (
	"strings"
	"testing"
)

// "1:1还原原片" or "跟原片一样" beside a swap asks for the original's person
// too, so no prompt has it, nor the note a released page appends.
func TestTrueCopyBesideASwap(t *testing.T) {
	base, err := EditInstructions{Source: "视频1", people: people("女主1")}.PersonPrompt(true, 2000)
	if err != nil {
		t.Fatal(err)
	}
	released := func(note string) string {
		in := JobInput{Kind: "video", Feature: "remake", Prompt: base + remakeNoteMarker + note}
		PrepareVideoPrompt(&in)
		return in.Prompt
	}
	for _, q := range strings.Split("1:1还原原片|1:1复刻|一比一还原|完全复刻原片|完全还原原片|高度还原|百分百还原原片|照着原片来|跟原片一模一样|一模一样|跟原视频一致|跟原片一样|全部跟原片一样|保持原片不变", "|") {
		for route, texts := range swapRoutes(t, q) {
			for _, text := range texts {
				if asks := asksFor(text); len(asks) > 0 {
					t.Error(route, q, asks)
				}
			}
		}
		if got := released(q); got != base {
			t.Errorf("%s: %s", q, got)
		}
		if got := released("女主戴墨镜，" + q + "。背景换成海边"); !strings.HasSuffix(got, remakeNoteMarker+"女主戴墨镜。背景换成海边") {
			t.Errorf("%s: %s", q, got)
		}
	}
	// Of the scene or the motion it is what stays, never a change.
	for _, q := range strings.Split("动作1:1还原|场景1:1还原|其他1:1还原|其他跟原片一样|动作和镜头1:1还原原片|画面完全还原", "|") {
		e := EditInstructions{Source: "视频1", people: people("女主1")}
		if err := e.Request(q); err != nil {
			t.Fatal(q, err)
		}
		if kept, _, changes := e.SortedNotes(); len(kept) != 1 || len(changes) > 0 {
			t.Errorf("%s: kept %q, changes %q", q, kept, changes)
		}
	}
	// A photo to follow is no original.
	for _, q := range []string{"衣服1:1还原图片1", "背景照着图片2来", "把视频里的杯子换掉", "画面完全还原梦境"} {
		if asOriginal(q) || restNote(q) {
			t.Error(q)
		}
	}
}

// A clause goes with the mark before it, but no word that is to be said.
func TestClausesLeftOutOfANote(t *testing.T) {
	for note, want := range map[string]string{
		"背景换成海边，没换脸，衣服换成红色":      "背景换成海边，衣服换成红色",
		"背景换成海边。没换脸。衣服换成红色":      "背景换成海边。衣服换成红色",
		"背景换成海边\n没换脸\n衣服换成红色":    "背景换成海边\n衣服换成红色",
		"没换脸。背景换成海边":             "背景换成海边",
		"背景换成海边，没换脸":             "背景换成海边",
		"没换脸，旁白：“没换脸，别怕”，衣服换成红色": "旁白：“没换脸，别怕”，衣服换成红色",
		"没换脸": "",
	} {
		if got := without(note, facesMissed); got != want {
			t.Errorf("%q: %q", note, got)
		}
	}
	if got := bothToo("不能只换衣服，不换脸。背景换成海边"); got != "不能只换衣服。背景换成海边" {
		t.Error(got)
	}
}
