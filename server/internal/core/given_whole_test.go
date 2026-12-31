package core

import (
	"slices"
	"strings"
	"testing"
)

// A line that went with a scene is back when the user misses it, and is no addition of
// the model's when a plan has it again.
func TestALineThatWentWithACutComesBack(t *testing.T) {
	lines := []string{"谁还能靠得住啊？", "先看以前吧，朋友也有走散的时候。", "现在更靠不住了。", "可我们总还是愿意再相信一次。"}
	start := func() (m AgentMemory) {
		talkTurn(&m, "1", "台词：\n女孩："+strings.Join(lines, "\n女孩："), talkSays("女孩", lines...))
		talkTurn(&m, "2", "最后结束那一段去掉", talkSays("女孩", lines[:3]...))
		return m
	}
	for _, q := range []string{"后面的台词呢", "台词必须完整", "台词漏了"} {
		if got := talkCard(start(), q, talkSays("女孩", lines[:3]...)); strings.Count(got, lines[3]) != 1 {
			t.Errorf("%s: %s", q, got)
		}
	}
	if note := start().LinesNote("后面的台词呢", nil); !strings.Contains(note, lines[3]) {
		t.Error("the model is not told of it:", note)
	}
	if got := talkCard(start(), "画面再亮一点", talkSays("女孩", lines...)); !strings.Contains(got, lines[3]) {
		t.Error("deleted as the model's own:", got)
	}
	if got := talkCard(start(), "画面再亮一点", talkSays("女孩", lines[:3]...)); strings.Contains(got, lines[3]) {
		t.Error("back though nobody misses it:", got)
	}
	// but not once the lines were worded anew
	m := start()
	talkTurn(&m, "3", "第三句台词改成：现在就更说不准了。", talkSays("女孩", lines[0], lines[1], "现在就更说不准了。"))
	if len(m.Given.Whole) != 0 {
		t.Errorf("%q", m.Given.Whole)
	}
}

// A model that writes lines of its own in the place of a script has made no other film of it.
func TestAScriptIsNotLeftForTheModelsOwnLines(t *testing.T) {
	lines := []string{"我要感谢我的闹钟，每天准时把我叫醒。", "感谢我的雨伞，陪我走过那么多路。"}
	first, other := talkSays("女孩", "今天就到这里吧。"), "```plan\n"+string(Data(map[string]any{"kind": "video", "prompt": "全黑的背景里只有一条裙子，@图片1的她慢慢转身。\n画外音：“不必多，一件就够了。”"}))+"\n```"
	var m AgentMemory
	talkTurn(&m, "1", "做一条片子", first)
	talkMade(&m, "2", first)
	talkTurn(&m, "3", "图一是出镜人物，台词：\n女孩："+strings.Join(lines, "\n女孩："), "这张图里只有一位人物，可以吗？")
	talkTurn(&m, "4", "不是只有一个图片吗，你哪来的两个", other)
	if got := talkCard(m, "台词呢", other); !strings.Contains(got, lines[0]) || !strings.Contains(got, lines[1]) {
		t.Error(got)
	}
	// once it was made and another is asked for, they are left
	card := talkSays("女孩", lines...)
	talkTurn(&m, "5", "台词呢", card)
	talkMade(&m, "6", card)
	talkTurn(&m, "7", "雨后的山谷，云海慢慢散开，要很安静", other)
	if slices.ContainsFunc(m.Given.Lines, func(l GivenLine) bool { return strings.Contains(l.Words, "闹钟") }) {
		t.Errorf("%q", m.Given.Lines)
	}
}
