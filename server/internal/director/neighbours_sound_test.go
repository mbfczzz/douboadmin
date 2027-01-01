package director

import (
	"encoding/json"
	"strings"
	"testing"
)

// "算了，台词还是用原来的，人换了就行": the sound that the video has stays, and is not
// made anew from the same words, nor are the new ones put back.
func TestItsOwnWordsNeedNoNewVoice(t *testing.T) {
	f := storyFacts("算了台词还是用原来的，人换了就行")
	v := f.Files["视频1"]
	v.Note = "长发女主播对着镜头说：“今天进店，两件八折。”没有字幕"
	f.Files["视频1"] = v
	plan := func(text string) Plan {
		p := swapOf(Swap{})
		if text != "" {
			p.Original.Lines = []Line{{Who: "长发女主播", Text: text}}
		}
		return p
	}
	const own, new = "今天进店，两件八折。", "明天进店，三件七折。"
	for _, c := range []struct{ was, now, reply, want string }{
		{new, own, "台词改回原来的了。", "就把 lines 设成 null"},
		{own, "", "只换人。", ""},
		{new, "", "背景换成海边了，别的没动，台词还是原来那句。", "新台词（lines）"},
		{new, "", "人换好了。", "新台词（lines）"},
		{new, "", "背景换成海边了，新台词不变，原声还是去掉的。", "新台词（lines）"},
		{"", new, "台词换成新的了。", ""},
	} {
		p := plan(c.now)
		e := Edit{Set: map[string]json.RawMessage{"original": raw(p.Original)}}
		f.Told = c.reply
		if got := told(f.Check(p, plan(c.was), nil, &e)); c.want == "" && got != "" || !strings.Contains(got, c.want) {
			t.Errorf("%+v: %s", c, got)
		}
	}
}

// A mode that was named for a swap alone is asked about when there is more to
// change, and the same swap once more is asked about in an edit too.
func TestTheModeGoesWithWhatIsChanged(t *testing.T) {
	was := swapOf(Swap{})
	was.Original.Way = "recast"
	e := edit(t, `{"set":{"original":{"changes":["背景换成图片2的店"]}}}`)
	p, _ := e.Apply(was)
	if got := told(storyFacts().Check(p.Tidy(), was, nil, &e)); !strings.Contains(got, "复刻模式），它只管换人") {
		t.Error(got)
	}
	was.Original.Way = ""
	f := storyFacts()
	f.Tried, f.Made, f.Last, f.Swapped = "recast", "已完成", &was, was.Original.Swaps
	e = edit(t, `{"set":{"original":{"video":"视频1","use":"change","swaps":[{"who":"长发女主播","to":"图片1"}]}},"reply":"重新来。"}`)
	p, _ = e.Apply(was)
	if got := told(f.Check(p.Tidy(), was, nil, &e)); !strings.Contains(got, "同样的换人上次用复刻模式生成过") {
		t.Error(got)
	}
}

// The same words in another voice are new words; and a sound that goes anyway is
// not said to stay.
func TestAnotherVoiceForItsOwnWords(t *testing.T) {
	f := storyFacts()
	v := f.Files["视频1"]
	v.Note = "长发女主播说：“今天进店，两件八折。”"
	f.Files["视频1"] = v
	p := swapOf(Swap{})
	p.Original.Lines = []Line{{Who: "长发女主播", Text: "今天进店，两件八折。", How: "沉稳的男声"}}
	p.Rules = []string{"不要背景音乐"}
	if got := told(f.Check(p, Plan{}, nil, nil)); got != "" {
		t.Error(got)
	}
	e := Edit{Set: map[string]json.RawMessage{"original": raw(swapOf(Swap{}).Original)}}
	f.Told = "背景换成海边了，别的没动。"
	if got := told(f.Check(swapOf(Swap{}), p, nil, &e)); !strings.Contains(got, "新台词（lines）") {
		t.Error(got)
	}
	for _, rule := range []string{"不要背景音乐，别的不要动", "换成轻快的音乐，人物不要改", "不要原声，衣服不要换"} {
		p := swapOf(Swap{})
		p.Rules = []string{rule}
		if got := told(storyFacts().Check(p, Plan{}, nil, nil)); !strings.Contains(got, "写在这里不起作用") {
			t.Error(rule, got)
		}
	}
}

// Words that the user wants shorter are asked about once for each sentence of
// theirs, however often they are written anew.
func TestOtherWordsAreAskedAboutOnce(t *testing.T) {
	f := storyFacts("母亲：就留下这把旧的铜钥匙。\n儿子：开的到底是哪一扇门？", "太长了，缩短一点")
	p := storyPlan()
	p.Shots[0].Lines[0].Text, p.Shots[1].Lines[0].Text = "就留下这把旧铜钥匙。", "开的到底是哪扇门？"
	first := f.words(p, Plan{}, nil)
	p.Shots[0].Lines[0].Text = "就留下这把铜钥匙。" // shorter still
	if again := f.words(p, Plan{}, nil); len(first) != 2 || len(again) != 2 || first[0].Key() != again[0].Key() || first[0].Key() == first[1].Key() {
		t.Error(told(first), told(again))
	}
}
