package core

import (
	"strings"
	"testing"
)

func TestOneRowOnSubtitles(t *testing.T) {
	const near = "【画面文字限制】全程保持纯净的实拍画面。所有人物对白、旁白、解说及口播仅通过音频呈现，人物自然对口型。画面中不显示任何对白字幕、语音转写文字、解说字幕、动态花字或文字贴纸。保留真实场景及物件本身的文字。"
	const story = "镜头1：她望向海面。"
	for _, prompt := range []string{near + "\n" + story, noSubtitlePrefix + "\n" + near + "\n" + story, noSubtitlePrefix + "\n" + noSubtitlePrefix + "\n" + story} {
		got := videoPrompt(prompt, "不要字幕")
		if got != noSubtitlePrefix+"\n"+story {
			t.Error(got)
		}
		if again := videoPrompt(got, ""); again != got {
			t.Error("not settled", again)
		}
	}
	// What ours does not say stays: whose voice it is, what else is blank.
	got := videoPrompt("【画面文字限制】全程保持纯净的实拍画面。歌词仅通过画外音呈现，人物不演唱，只做望经幡的动作。手机屏幕和奖状一律留白。【声音限制】不加配乐。\n"+story, "不要字幕")
	if !strings.HasPrefix(got, noSubtitlePrefix+"\n歌词仅通过画外音呈现，人物不演唱，只做望经幡的动作。手机屏幕和奖状一律留白。【声音限制】不加配乐。\n"+story) || strings.Count(got, "【画面文字限制】") != 1 {
		t.Error(got)
	}
	// With subtitles wanted, or none spoken of, the plan's own row stays.
	for _, q := range []string{"保留字幕", ""} {
		if own := "【画面文字限制】画面中出现原曲歌词字幕，唱完一句再出下一句。\n" + story; videoPrompt(own, q) != own {
			t.Error(q, videoPrompt(own, q))
		}
	}
}

// Its 旁白 and 解说 are not a narrator: the lines are still given to who says them.
func TestTheSubtitleRowIsNoNarrator(t *testing.T) {
	near := strings.Replace(noSubtitlePrefix, "商品包装", "服装", 1)
	raw := dialogueCard(near+"\n镜头1：男方看向她。镜头2：女方回头。",
		map[string]any{"line": "是不是很挑？", "onCamera": "男方"}, map[string]any{"line": "是害怕。", "onCamera": "女方"})
	p := dialoguePlan(t, PrepareAgentVideoPlan(raw, "不要字幕，做个短剧", nil))
	if !strings.Contains(p.Prompt, "男方在画面中开口说：“是不是很挑？”") || !strings.Contains(p.Prompt, "女方在画面中开口说：“是害怕。”") || strings.Count(p.Prompt, "【画面文字限制】") != 1 {
		t.Error(p.Prompt)
	}
}
