package core

import (
	"strings"
	"testing"
)

// What cannot be made of a reply comes back as words the user can act on; a
// reply with no plan to bind is left as it was written.
func TestAPartThatCannotBeMadeSaysSo(t *testing.T) {
	m, part := filmMemory(), map[string]any{"kind": "video", "prompt": "她追出去。", "part": 2}
	moved := partTwo()
	moved.Moved = true // a file was added or taken away while it was written: its numbers are of another list
	if got := m.BindFilm(filmReply(part), filmInput("接着拍", moved), filmHave); strings.Contains(got, "```") || !strings.Contains(got, "项目素材有变动") || !strings.Contains(got, "接着拍") {
		t.Errorf("%s", got)
	}
	long := map[string]any{"kind": "video", "prompt": strings.Repeat("她追出去，雨越下越大。", MaxPlanPromptChars/11+1), "part": 2}
	if got := m.BindFilm(filmReply(long), filmInput("接着拍", partTwo()), filmHave); strings.Contains(got, "```") || !strings.Contains(got, "写得太长") {
		t.Errorf("%.200s", got)
	}
	for _, reply := range []string{"好的，我先想想第二段怎么接。", "好的。\n```plan\n{\"kind\":\"video\",\"prompt\":\n```"} {
		if got := m.BindFilm(reply, filmInput("接着拍", partTwo()), filmHave); got != reply {
			t.Errorf("no plan to bind, yet %q became %q", reply, got)
		}
		if at := PlannedStart(reply); at != 0 {
			t.Errorf("%q starts at %v", reply, at)
		}
	}
	if whole := filmReply(part); m.BindFilm(whole, filmInput("你好", nil), filmHave) != whole {
		t.Error("a turn that is no part of the drama was bound as one")
	}
}

// 保留字幕, said once for the drama, takes the no-subtitle rule off a part
// the model wrote with it; its shots keep the picture the part starts from.
func TestAPartKeepsSubtitlesWhenAskedTo(t *testing.T) {
	m := filmMemory()
	m.Subtitle = 1
	shots := []map[string]any{{"time": "0-5秒", "scene": "她追出去", "asset": "图片2"}}
	prompt, plan := bound(t, m, partTwo(), "接着拍", map[string]any{"prompt": noSubtitlePrefix + "\n林晚追出去。", "shots": shots, "part": 2})
	if strings.Contains(prompt, "画面文字限制") || !strings.Contains(prompt, "林晚追出去") || !strings.Contains(prompt, "以@图片2为首帧") {
		t.Fatalf("%q", prompt)
	}
	if list, _ := plan["shots"].([]any); len(list) != 1 || list[0].(map[string]any)["asset"] != "图片2" {
		t.Fatalf("%v", plan["shots"])
	}
}

// A plan that names no part is still this drama's when it keeps much of what
// the part before said, word for word; a few short words in common are not.
func TestWordsKeptFromThePartBeforeAreOfTheDrama(t *testing.T) {
	before := "雨夜的街道上，林晚站在路灯下回头张望。她的米色风衣被雨水打湿了一片。远处传来急促的脚步声。"
	for other, want := range map[string]bool{
		"雨夜的街道上，林晚站在路灯下回头张望。然后她转身跑进巷子。": true,
		"她的米色风衣被雨水打湿了一片。":               true,
		"清晨的海边，一只猫在晒太阳。":                false,
		"雨夜。回头。": false, // too short to tell
		"":       false,
	} {
		if got := resembles(before, other); got != want {
			t.Errorf("%q: %v", other, got)
		}
	}
	if resembles("短句。也短。", "短句。也短。") || resembles(noSubtitlePrefix, noSubtitlePrefix) {
		t.Error("short words, or the rule every part carries, tell nothing")
	}
	// Another video in the drama's project, written with the same no-subtitle rule, is not its next part.
	m, s := filmMemory(), partTwo()
	s.Last.Prompt = noSubtitlePrefix + "\n" + before
	ad := filmReply(map[string]any{"kind": "video", "prompt": noSubtitlePrefix + "\n一支口红在丝绒布上缓缓旋转，光线扫过金色的管身。"})
	if part := m.PlannedPart(ad, filmInput("这条口红广告做得精致一点", s)); part != 0 {
		t.Errorf("an advertisement was taken for part %d of the drama", part)
	}
	kept := filmReply(map[string]any{"kind": "video", "prompt": noSubtitlePrefix + "\n雨夜的街道上，林晚站在路灯下回头张望。她看见了陈默。"})
	if part := m.PlannedPart(kept, filmInput("这条做得精致一点", s)); part != 2 {
		t.Errorf("the drama's own words went to part %d", part)
	}
}
