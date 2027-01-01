package director

import (
	"strings"
	"testing"

	"doubo/server/internal/core"
)

// What somebody put into a video has on, where it is not what their picture
// shows: the prompt says it once, and nothing that is against it.
func TestWhatTheyWearIsSaid(t *testing.T) {
	for wears, kept := range map[string]bool{"视频1里那件红围裙": true, "@视频1里的红色围裙": true, "原片那身": true, "红色围裙，与原片一致": true, "和视频里一样的红围裙": true, "红围裙，和视频里一样": true, "原片的外套改成红色": false, "红色唐装，和孩子身上的同色": false, "红色唐装": false, "@图片3那件风衣": false} {
		p := Plan{Kind: "video", Original: &Original{Video: "视频1", Use: "change", Swaps: []Swap{{Who: "短发女人", To: "图片1", Wears: wears}}}}.Tidy()
		if s := p.Original.Swaps[0]; (s.Wears == "") != kept || (len(s.Keep) == 1) != kept {
			t.Errorf("%s: %+v", wears, s)
		}
	}
	f := storyFacts()
	f.Files["图片1"] = File{Kind: "image", Shows: "人物照", Note: "六十岁左右的男士，花白短发，穿白衬衫"}
	one := []Swap{{Who: "深蓝夹克的老人", To: "图片1", Wears: "穿红色唐装。"}}
	c, _ := cardOf(t, f, Plan{Kind: "video", Original: &Original{Video: "视频1", Use: "change", Swaps: one}})
	if !strings.Contains(c.Prompt, "深蓝夹克的老人穿红色唐装，其余造型按各自人物图") || c.Prefer != "ref" {
		t.Fatal(c.Prefer, c.Prompt)
	}
	for _, against := range []string{"整套穿着", "不能穿原片服装", "白衬衫"} {
		if strings.Contains(c.Prompt, against) || strings.Contains(c.EditPrompt, against) {
			t.Error(against, c.Prompt)
		}
	}
	two := []Swap{{Who: "西装男士", To: "图片2", Wears: "原片里的格子衬衫", Keep: []string{"body", "outfit"}}, {Who: "格子衫男士", To: "图片1", Wears: "图片3那件西装"}}
	p := Plan{Kind: "video", Original: &Original{Video: "视频1", Use: "change", Swaps: two}}
	if c, _ = cardOf(t, f, p); !strings.Contains(c.Prompt, "西装男士保留原片身形、穿原片里的格子衬衫，格子衫男士穿@图片3那件西装，其余造型") || strings.Join(p.Tidy().Files(), " ") != "视频1 图片2 图片1 图片3" {
		t.Fatal(c.Prompt, p.Tidy().Files())
	}
}

// A change with something to see in it is told among the changes, whatever else
// it says of what is heard.
func TestWhatIsSeenIsToldAmongTheChanges(t *testing.T) {
	for _, change := range []string{"两人对调衣服，站位和台词不变", "结尾图片2的女士走进院子接过花，全程不说话", "坐着的女生抱起一桶薯片，开口说话", "旁边加一个跟着唱歌的小女孩", "T恤上的“静音”两个字去掉"} {
		c, _ := cardOf(t, storyFacts(), Plan{Kind: "video", Original: &Original{Video: "视频1", Use: "change", Swaps: []Swap{{Who: "长发女主播", To: "图片1"}}, Changes: []string{change}}})
		if row := strings.ReplaceAll(change, "图片2", "@图片2"); !strings.Contains(c.Prompt, "【修改】"+row) || strings.Contains(c.Prompt, "【声音】") {
			t.Error(change, c.Prompt)
		}
	}
}

// "字幕要大，我们眼睛都花了": how the added words look is in the prompt, beside
// where they stand and their colour if nothing was said of these.
func TestCaptionsLookAsAskedFor(t *testing.T) {
	film := storyPlan()
	film.Shots[2].Picture = "门缝里透出光，画面上打出“明天见”。"
	swap := Plan{Kind: "video", Original: &Original{Video: "视频1", Use: "change", Swaps: []Swap{{Who: "长发女主播", To: "图片1"}}, Changes: []string{"开头打出“明天见”"}}}
	for _, c := range []struct {
		plan                 Plan
		captions, look, want string
	}{
		{film, "speech", "大字", "都在画面下方显示字幕，大字，白字黑边，和声音同步"},
		{film, "speech", "黄色大字，放在画面上方。", "说的每一句话都显示字幕，黄色大字，放在画面上方，和声音同步"},
		{film, "speech", "", "都在画面下方显示字幕，白字黑边，和声音同步"},
		{film, "only", "大字", "一字不差，大字，没有别的后加文字"},
		{swap, "speech", "大字", "原来的字幕换成新的：说的每一句话都在画面下方显示字幕，大字，白字黑边"},
		{swap, "only", "红色大字", "打出的字：红色大字"},
	} {
		c.plan.Captions, c.plan.Letters = c.captions, c.look
		got, _ := cardOf(t, storyFacts(), c.plan)
		sent := core.JobInput{Kind: "video", Prompt: got.Prompt}
		if core.PrepareVideoPrompt(&sent); !strings.Contains(sent.Prompt, c.want) || strings.Contains(sent.Prompt, core.NoSubtitleLine) {
			t.Errorf("%s %s: %s", c.captions, c.look, sent.Prompt)
		}
		c.plan.Captions = ""
		if got := told(storyFacts().Check(c.plan, Plan{}, nil, nil)); strings.Contains(got, "captions_look") != (c.look != "") {
			t.Errorf("%s without captions: %s", c.look, got)
		}
	}
}

// New captions are not laid over the old ones.
func TestNewCaptionsTakeThePlaceOfTheOld(t *testing.T) {
	c, _ := cardOf(t, storyFacts(), Plan{Kind: "video", Captions: "speech", Original: &Original{Video: "视频1", Use: "change", Swaps: []Swap{{Who: "长发女主播", To: "图片1"}}}})
	if !strings.Contains(c.Prompt, "原来的字幕换成新的：说的每一句话都在画面下方显示字幕") {
		t.Fatal(c.Prompt)
	}
}

// A name that only the story has tells a video model nothing.
func TestWhoSpeaksInAnOriginalIsSomebodySeen(t *testing.T) {
	f := storyFacts("图2问：张总，年终奖准备得怎么样了？张总答：已经在路上了。")
	v := f.Files["视频1"]
	v.Note = "办公室里两个男人面对面站着，左边穿西装，右边穿格子衬衫举着保温杯"
	f.Files["视频1"] = v
	plan := func(a, b string) Plan {
		return Plan{Kind: "video", Resolution: "720p", Original: &Original{Video: "视频1", Use: "change", Swaps: []Swap{{Who: "穿西装的男士", To: "图片2"}, {Who: "格子衬衫男士", To: "图片1"}},
			Lines: []Line{{Who: a, Text: "张总，年终奖准备得怎么样了？"}, {Who: b, Text: "已经在路上了。"}}}}
	}
	if got := told(f.Check(plan("小李", "张总"), Plan{}, nil, nil)); !strings.Contains(got, "「小李」「张总」") {
		t.Fatal(got)
	}
	for _, right := range []Plan{plan("穿西装的男士", "格子衬衫男士"), plan("左边的男人", "右边的男人"), plan("旁白", "两人一起")} {
		if got := told(f.Check(right, Plan{}, nil, nil)); got != "" {
			t.Error(got)
		}
	}
	if got := told(f.Check(plan("小李", "张总"), plan("小李", "张总"), nil, &Edit{})); got != "" {
		t.Error("asked again:", got)
	}
}

// New words under the captions of the old ones: that is told, unless the plan
// says what becomes of those.
func TestOldCaptionsDoNotStandUnderNewWords(t *testing.T) {
	f := storyFacts("台词改成：今天进店，两件八折。")
	for note, told := range map[string]bool{"女主播对着镜头说话，底部有白色字幕": true, "女主播对着镜头说话，没有字幕": false, "女主播对着镜头说话，无字幕": false, "女主播对着镜头说话": false} {
		v := f.Files["视频1"]
		v.Note = note
		f.Files["视频1"] = v
		for _, captions := range []string{"", "none", "speech"} {
			p := Plan{Kind: "video", Resolution: "720p", Captions: captions, Original: &Original{Video: "视频1", Use: "change", Swaps: []Swap{{Who: "女主播", To: "图片1"}}, Lines: []Line{{Who: "女主播", Text: "今天进店，两件八折。"}}}}
			got := f.Check(p, Plan{}, nil, nil)
			if (len(got) == 1 && got[0].Kind == "old captions") != (told && captions == "") {
				t.Errorf("%s, %q: %v", note, captions, got)
			}
		}
	}
}

// What stays stands in one row, once, however the model has put it.
func TestWhatStaysHasItsRow(t *testing.T) {
	stays := []string{"招牌", "女生的脸：保留原片的五官，不磨皮，不换成别人的脸", "结尾比心说「学会了没？」", "背景音乐"}
	want := "招牌保持不变，女生的脸：保留原片的五官、不磨皮、不换成别人的脸，结尾比心说「学会了没？」保持不变，背景音乐保持不变。"
	for _, swaps := range [][]Swap{nil, {{Who: "男嘉宾", To: "图片1"}}} {
		c, _ := cardOf(t, storyFacts(), Plan{Kind: "video", Original: &Original{Video: "视频1", Use: "change", Changes: []string{"背景换成海边"}, Stays: stays, Swaps: swaps}})
		row, _, _ := strings.Cut(c.Prompt[strings.Index(c.Prompt, "【约束】"):], "\n")
		if !strings.Contains(row, want) || strings.Count(c.Prompt, "磨皮") != 1 {
			t.Error(c.Prompt)
		}
	}
	// Its sound cannot stay where the rest of it goes.
	c, _ := cardOf(t, storyFacts(), Plan{Kind: "video", Original: &Original{Video: "视频1", Use: "change", Stays: stays, Mute: true, Swaps: []Swap{{Who: "男嘉宾", To: "图片1"}}}})
	if strings.Contains(c.Prompt, "背景音乐保持不变") || !strings.Contains(c.Prompt, "招牌保持不变") {
		t.Error(c.Prompt)
	}
}
