package provider

import (
	"context"
	"doubo/server/internal/core"
	"errors"
	"strings"
	"testing"
)

// voicedSwap is the model's plan for a swap in @视频1 or @视频2 with another
// voice, and the lines it heard in the video.
func voicedSwap(video string, lines ...string) string {
	shots := []map[string]string{}
	for _, line := range lines {
		shots = append(shots, map[string]string{"time": "0-5秒", "line": line})
	}
	return "好的，换成男声。\n```plan\n" + string(core.Data(map[string]any{"kind": "video", "prompt": "参考@" + video + "复刻。女主换成@图片1。", "editNotes": "女声台词改为男声", "shots": shots,
		"faceReplacement": map[string]any{"videoMode": "motion", "faces": []any{map[string]string{"role": "女主", "image": "@图片1"}}}})) + "\n```"
}

// A plan whose original goes without its sound opens on 参考模式, the only way
// that is sent it so, and says so in the place of what the model says of the
// mode and of the plan's own note; a released client is told in the same
// words. Asked to edit the original, the user's way stands, and they still
// read what it does not do. A video that no model takes by reference keeps
// its sound: the plan is as it always was, the user reads why beside it, and
// is asked for no lines.
func TestAPlanThatChangesTheVoiceIsForReference(t *testing.T) {
	s, ask := cardProject(t)
	const marked = `\n【声音】去掉原声；女声台词改为男声。台词：“山高路远”；“慢慢走”`
	modeFirst := func(video string, lines ...string) string {
		return "建议使用编辑模式。\n" + voicedSwap(video, lines...)
	}
	for _, x := range []struct{ q, video, prefer string }{
		{"把@视频1 的女主换成@图片1，女声改成男声", "视频1", "ref"},
		{"把@视频1 的女主换成@图片1，只换脸，女声改成男声", "视频1", "ref"}, // without the voice it would open on 编辑模式
		{"用编辑模式把@视频1 的女主换成@图片1，女声改成男声", "视频1", "edit"},
	} {
		for _, card := range []bool{true, false} {
			for _, reply := range []string{voicedSwap(x.video, "山高路远", "慢慢走"), modeFirst(x.video, "山高路远", "慢慢走")} {
				got := markedPlan(t.Context(), s, ask(x.q, card), reply)
				if !strings.HasPrefix(got, core.RevoiceTip+"\n\n") || strings.Count(got, core.RevoiceTip) != 1 || strings.Count(got, marked) != 2 || !strings.Contains(got, `"editMode":true`) || strings.Contains(got, "建议使用") ||
					strings.Contains(got, core.RevoiceNote) || strings.Contains(got, core.ReferenceTip) || strings.Contains(got, `"prefer"`) != card || card && !strings.Contains(got, `"prefer":"`+x.prefer+`"`) {
					t.Errorf("%s (card %v): %s", x.q, card, got)
				}
			}
		}
	}
	for _, card := range []bool{true, false} {
		// No lines to say: asked for, with a way back, and no card to pay for.
		got := markedPlan(t.Context(), s, ask("把@视频1 的女主换成@图片1，女声改成男声", card), voicedSwap("视频1"))
		if !strings.HasPrefix(got, core.NeedLines) || !strings.HasSuffix(got, "接下来：声音还是用原片的") || strings.Contains(got, "```plan") {
			t.Errorf("card %v: %s", card, got)
		}
		// Too long for a reference: the sound stays, with lines or without.
		for _, reply := range []string{voicedSwap("视频2", "山高路远", "慢慢走"), voicedSwap("视频2")} {
			got = markedPlan(t.Context(), s, ask("把@视频2 的女主换成@图片1，女声改成男声", card), reply)
			if at := strings.Index(got, core.RevoiceNoReference); at < 0 || at > strings.Index(got, "```plan") || strings.Count(got, core.RevoiceNoReference) != 1 || core.PlanRevoices(got) ||
				strings.Contains(got, "【声音】去掉原声") || strings.Contains(got, core.NeedLines) || strings.Contains(got, core.RevoiceTip) || strings.Contains(got, core.RevoiceNote) {
				t.Errorf("视频2 (card %v): %s", card, got)
			}
		}
	}
	// Whoever leaves the sound alone reads and gets what they did before; a
	// wish for the sound that does not say whether the original's stays has
	// its plan as before too, and is asked beside it.
	for q, asked := range map[string]bool{"把@视频1 的女主换成@图片1": false, "把@视频1 的女主换成@图片1，台词不变": false, "把@视频1 的女主换成@图片1，注重配色": false,
		"把@视频1 的女主换成@图片1，背景音乐换成轻快的": true, "把@视频1 的女主换成@图片1，男主播声音": true} {
		for _, card := range []bool{true, false} {
			for i, reply := range []string{swapOf("视频1"), voicedSwap("视频1", "山高路远")} {
				asked := asked || i == 1 // the model notes a voice by itself: the plan is the same, and the user is asked
				got := markedPlan(t.Context(), s, ask(q, card), reply)
				if strings.Contains(got, core.RevoiceTip) || strings.Contains(got, core.RevoiceNote) || strings.Contains(got, core.RevoiceNoReference) || core.PlanRevoices(got) || strings.Contains(got, "【声音】去掉原声") || strings.Contains(got, core.NeedLines) || strings.Count(got, core.AskSound) != map[bool]int{true: 1}[asked] || !strings.Contains(got, "```plan") {
					t.Errorf("%s (card %v): %s", q, card, got)
				}
			}
		}
	}
}

// Where a video is copied without its sound, a round that ends meanwhile is
// taken up again; what could not be copied fails the job with the words for
// the user. No other job waits for its references a second time.
func TestReferencesThatCouldNotBeHad(t *testing.T) {
	failed := errors.New("原视频的声音没能去掉，这次没有生成，请稍后重试")
	silent := core.Job{Input: core.JobInput{Kind: "video", SessionID: "p", Prompt: "参考@视频1复刻。\n【主体】将@视频1中的女主主体替换为@图片1中的人物。\n【声音】去掉原声。台词：“你好”"}}
	plain := core.Job{Input: core.JobInput{Kind: "video", SessionID: "p", Prompt: "参考@视频1复刻。"}}
	ended, cancel := context.WithCancel(t.Context())
	cancel()
	if got := refsError(t.Context(), silent, failed); got != failed {
		t.Fatal(got)
	}
	if got := refsError(ended, silent, context.Canceled); !errors.Is(got, ErrPending) {
		t.Fatal(got)
	}
	if got := refsError(ended, plain, context.Canceled); errors.Is(got, ErrPending) {
		t.Fatal(got)
	}
}
