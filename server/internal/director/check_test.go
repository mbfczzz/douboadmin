package director

import (
	"slices"
	"strings"
	"testing"
)

func told(list []Problem) string {
	out := []string{}
	for _, p := range list {
		out = append(out, p.Text)
	}
	return strings.Join(out, "\n")
}

func TestARightPlanIsNotQuestioned(t *testing.T) {
	message, rows := Numbered("图1母亲，图2儿子，15秒\n母亲：就留下这把钥匙。\n儿子：开的是哪扇门？\n（门缝里透出光）")
	f := storyFacts("图1母亲，图2儿子，15秒\n母亲：就留下这把钥匙。\n儿子：开的是哪扇门？\n（门缝里透出光）")
	f.Rows, f.Attached = rows, []string{"图片1", "图片2"}
	if !strings.Contains(message, "[3] 儿子：开的是哪扇门？") {
		t.Fatal(message)
	}
	if got := f.Check(storyPlan(), Plan{}, []int{1, 4}, nil); len(got) > 0 {
		t.Fatal(told(got))
	}
}

// Every one of these was seen with users: the model is told, in words that it
// can act on.
func TestWhatDoesNotAddUpIsTold(t *testing.T) {
	const script = "图1母亲，图2儿子，15秒\n母亲：就留下这把钥匙。\n儿子：开的是哪扇门？\n母亲：等你想明白了再来问我。"
	for name, c := range map[string]struct {
		change func(*Plan, *Facts)
		want   string
		hard   bool
	}{
		"a line of the script is missing": {func(p *Plan, f *Facts) { f.Said = []string{script}; _, f.Rows = Numbered(script) }, "第 4 行「母亲：等你想明白了再来问我。」", false},
		"a line is said otherwise":        {func(p *Plan, f *Facts) { f.Said = []string{"儿子说：开的是哪一扇门？"} }, "逐字照用", false},
		"a letter of what was dictated": {func(p *Plan, f *Facts) {
			f.Said = []string{"你让照片里的我说话行不行就说陕西话额是种苹果的老李今年苹果甜得很十斤装包邮"}
			p.Shots[1].Lines[0].Text = "我是种苹果的老李，今年苹果甜得很。"
		}, "和用户写的「额是种苹果的老李今年苹果甜得很」不一样", false},
		"a line is said twice": {func(p *Plan, f *Facts) {
			f.Said = []string{"儿子：开的是哪扇门？"}
			p.Shots[2].Lines, p.Shots[2].Picture = p.Shots[1].Lines, "儿子回头。"
		}, "说了两遍", false},
		"a file that is not there": {func(p *Plan, f *Facts) { p.Cast[0].Files = []string{"图片9"} }, "没有「图片9」", true},
		"a file nobody used":       {func(p *Plan, f *Facts) { f.Attached = []string{"图片3"} }, "图片3没有用上", false},
		"a picture noted and not used": {func(p *Plan, f *Facts) {
			p.Asks = []string{"桌上的杯子换成图3的马克杯", "图片1是母亲"}
			p.Shots[0].Picture += "桌上是墨绿色马克杯。"
			f.Attached, f.Told = []string{"图片3"}, "杯子换成了图3的马克杯。"
		}, "asks 里写到了图片3", false},
		"words, and none on the picture": {func(p *Plan, f *Facts) {
			p.Captions, p.Shots[2].Picture = "none", "门缝里透出光，「明天再来」淡入，留在画面上方。"
		}, "「明天再来」，两句打架", false},
		"a shop front for its owner": {func(p *Plan, f *Facts) {
			f.Files["图片1"] = File{Kind: "image", Shows: "场景图"}
		}, "「母亲」在片里说话，用的却是图片1", false},
		"words that no shot has": {func(p *Plan, f *Facts) { p.Captions = "only" }, "没有写打出哪几个字", false},
		"captions that stay, and new ones over them": {func(p *Plan, f *Facts) {
			*p = Plan{Kind: "video", Captions: "speech", Original: &Original{Video: "视频1", Use: "change", Swaps: []Swap{{Who: "长发女主播", To: "图片1"}}, Stays: []string{"台词", "字幕"}}}
		}, "stays 里写了保留原片的字幕", false},
		"captions told twice": {func(p *Plan, f *Facts) {
			*p = Plan{Kind: "video", Captions: "speech", Original: &Original{Video: "视频1", Use: "change", Changes: []string{"背景换成海边", "画面上的字幕改成：开业头三天，全场八八折"}}}
		}, "说的每一句话都上字幕），两句打架", false},
		"a sound nobody takes": {func(p *Plan, f *Facts) {
			f.Files["音频1"] = File{Kind: "audio", Seconds: 40}
			for i := range f.Makers {
				f.Makers[i].Takes, f.Makers[i].Sounds = append(slices.Clone(f.Makers[i].Takes), "audio"), 15
			}
			p.Sound = "口播用@音频1"
		}, "音频太长时请用户剪短", true},
		"a line of the plan before": {func(p *Plan, f *Facts) {
			f.Said = []string{"母亲：就留下这把钥匙。儿子：开的是哪扇门？母亲：等你想明白了再来问我。", "改成横屏"}
			f.Stood = append(p.Lines(), Line{Who: "母亲", Text: "等你想明白了再来问我。"})
		}, "「等你想明白了再来问我。」，这版没有了", false},
		"silence beside a reference": {func(p *Plan, f *Facts) {
			p.Original = &Original{Video: "视频1", Use: "reference", For: "运镜", Mute: true}
		}, "mute 不起作用", true},
		"somebody called 我": {func(p *Plan, f *Facts) {
			p.Shots[1].Lines = []Line{{Who: "我", Voice: "画外音", Text: "慢慢长大。"}}
		}, "有人叫「我」", false},
		"a video named in passing":      {func(p *Plan, f *Facts) { p.Rules = []string{"不参考视频1的人物"} }, "写了「视频1」", false},
		"words for the other way round": {func(p *Plan, f *Facts) { p.Ratio, p.Style = "16:9", "手机竖屏实拍" }, "写着「竖屏」", false},
		"a format nobody makes":         {func(p *Plan, f *Facts) { p.Ratio = "2.35:1" }, "没有模型能做 2.35:1", true},
		"too many shots": {func(p *Plan, f *Facts) {
			p.Duration = 60
			for len(p.Shots) < 13 {
				p.Shots = append(p.Shots, Shot{Seconds: 3, Picture: "雨。"})
			}
		}, "现在有 13 个", true},
		"a shot without time":   {func(p *Plan, f *Facts) { p.FixedTimes, p.Shots[0].Seconds, p.Shots[1].Seconds = true, 0, 11 }, "第 1 镜没有时长", true},
		"a length nobody makes": {func(p *Plan, f *Facts) { p.Duration = 70 }, "能做的是 5、10、15、30、60 秒", true},
		"a length not with this video": {func(p *Plan, f *Facts) {
			p.Duration, p.Original = 30, &Original{Video: "视频1", Use: "reference"}
		}, "不带这些参考素材时可以做 30 秒", true},
		"a sharpness nobody makes": {func(p *Plan, f *Facts) { p.Resolution = "4K" }, "没有模型能做 4K", true},
		"the user's own times":     {func(p *Plan, f *Facts) { p.FixedTimes, p.Duration = true, 30 }, "对不上", true},
		"a series that is none":    {func(p *Plan, f *Facts) { p.Series = &Series{Parts: []Part{{Seconds: 15}}} }, "至少两段", true},
		"parts that nobody makes":  {func(p *Plan, f *Facts) { p.Series = &Series{Parts: []Part{{Seconds: 15}, {Seconds: 7}}} }, "第 2 段写了 7 秒", true},
		"times nobody set": {func(p *Plan, f *Facts) {
			p.FixedTimes, p.Shots[2].Lines = true, []Line{{Who: "旁白", Text: strings.Repeat("门后面是他小时候住过的院子", 3)}}
		}, "没说就填 false", false},
		"no picture told": {func(p *Plan, f *Facts) { p.Shots[1].Picture = "" }, "第 2 镜没有写画面", true},
	} {
		p, f := storyPlan(), storyFacts()
		c.change(&p, &f)
		got := f.Check(p, Plan{}, nil, nil)
		if !strings.Contains(told(got), c.want) || len(got) != 1 || got[0].Hard != c.hard {
			t.Errorf("%s: %v %s", name, len(got), told(got))
		}
	}
}

func TestChangingAnOriginalIsCheckedForItself(t *testing.T) {
	change := func(o Original) Plan { return Plan{Kind: "video", Resolution: "720p", Original: &o} }
	swap := []Swap{{Who: "长发女主播", To: "图片1"}}
	for name, c := range map[string]struct {
		plan Plan
		want string
	}{
		"a swap":            {change(Original{Video: "视频1", Use: "change", Swaps: swap}), ""},
		"nothing to change": {change(Original{Video: "视频1", Use: "change"}), "换谁"},
		"another frame alone": {func() Plan {
			p := change(Original{Video: "视频1", Use: "change"})
			p.Ratio = "16:9"
			return p
		}(), "to 填 finished_video（能改画幅"},
		"to a video":  {change(Original{Video: "视频1", Use: "change", Swaps: []Swap{{Who: "女主播", To: "视频1"}}}), "填图片编号"},
		"a long name": {change(Original{Video: "视频1", Use: "change", Swaps: []Swap{{Who: "在客厅里介绍吸尘器的长发女主播", To: "图片1"}}}), "不超过 12 个字"},
		"a style it has not": {func() Plan {
			p := change(Original{Video: "视频1", Use: "change", Swaps: swap})
			p.Style = "iPhone 原相机"
			return p
		}(), "style 不起作用"},
		"longer than it is": {func() Plan {
			p := change(Original{Video: "视频1", Use: "change", Swaps: swap})
			p.Duration = 15
			return p
		}(), "视频1 长 10 秒，方案写了 15 秒"},
	} {
		if got := told(storyFacts().Check(c.plan, Plan{}, nil, nil)); c.want == "" && got != "" || !strings.Contains(got, c.want) {
			t.Errorf("%s: %s", name, got)
		}
	}
	f := storyFacts()
	f.Ways = nil
	if got := told(f.Check(change(Original{Video: "视频1", Use: "change", Swaps: swap}), Plan{}, nil, nil)); !strings.Contains(got, "剪短") {
		t.Fatal(got)
	}
	f = storyFacts()
	f.Picked = map[string]string{"短发女生": "图片2"}
	if got := told(f.Check(change(Original{Video: "视频1", Use: "change", Swaps: swap}), Plan{}, nil, nil)); !strings.Contains(got, "「短发女生」换成图片2") {
		t.Fatal(got)
	}
}

// A swap that was made and is planned again: the model is asked whether the user
// was not content with it, and told only of modes that can do what is asked.
func TestASwapPlannedAgainIsAskedAbout(t *testing.T) {
	// "改成1080p", "标题换一个": something else is wanted, and the mode stays.
	made := Plan{Kind: "video", Title: "换人", Resolution: "720p", Original: &Original{Video: "视频1", Use: "change", Swaps: []Swap{{Who: "长发女主播", To: "图片1"}}}}
	for arguments, asked := range map[string]bool{`{"set":{"resolution":"1080p"}}`: false, `{"set":{"title":"小店"}}`: false, `{"set":{"duration":15}}`: false, `{"set":{"asks":["脸要像他"]}}`: true, `{}`: false, `{"set":{"original":{"stays":["招牌"]}}}`: false} {
		f, e := storyFacts("x", "再来一版"), edit(t, arguments)
		f.Tried, f.Made, f.Swapped, f.Last = "recast", "已完成", made.Original.Swaps, &made
		p, _ := e.Apply(made)
		if got := told(f.original(p.Tidy(), &e)); strings.Contains(got, "上次用复刻模式生成过") != asked {
			t.Errorf("%s: %q", arguments, got)
		}
	}
	// Where only an edit is open, neither its length nor its frame can change.
	f := storyFacts("延长到15秒")
	f.Ways["视频1"] = []string{"edit"}
	if got := told(f.original(Plan{Kind: "video", Duration: 15, Original: &Original{Video: "视频1", Use: "change", Changes: []string{"背景换成雪天"}}}, nil)); !strings.Contains(got, "时长和画幅都跟原片走") {
		t.Fatal(got)
	}
	swap := []Swap{{Who: "长发女主播", To: "图片1"}}
	again := func(tried string, o Original) string {
		f := storyFacts()
		f.Tried, f.Made, f.Swapped = tried, "已完成", swap
		o.Video, o.Use = "视频1", "change"
		return told(f.Check(Plan{Kind: "video", Resolution: "720p", Original: &o}, Plan{}, nil, nil))
	}
	if got := again("recast", Original{Swaps: swap}); !strings.Contains(got, "上次用复刻模式生成过（已完成）") || !strings.Contains(got, "ref（参考模式） 或 edit（编辑模式）") {
		t.Error(got)
	}
	for name, got := range map[string]string{
		"not made yet":       again("", Original{Swaps: swap}),
		"another way chosen": again("recast", Original{Swaps: swap, Way: "ref"}),
		"another swap":       again("recast", Original{Swaps: []Swap{{Who: "长发女主播", To: "图片2"}}}),
		"only 参考 is silent":  again("ref", Original{Swaps: swap, Mute: true}),
	} {
		if got != "" {
			t.Error(name, got)
		}
	}
}

// An edit that loses a line of the user's, or leaves the old clothes of
// somebody who has another picture now, is asked about once.
func TestAnEditIsCheckedAgainstWhatWasThere(t *testing.T) {
	f := storyFacts("母亲：就留下这把钥匙。儿子：开的是哪扇门？")
	p := storyPlan()
	p.Shots = p.Shots[1:]
	if got := told(f.Check(p, storyPlan(), nil, &Edit{})); !strings.Contains(got, "「就留下这把钥匙。」去掉了") {
		t.Fatal(got)
	}
	p = storyPlan()
	p.Cast[0].Files = []string{"图片3"}
	if got := told(f.Check(p, storyPlan(), nil, &Edit{})); !strings.Contains(got, "color 里关于「母亲」") || strings.Contains(got, "light") {
		t.Fatal(got)
	}
	p, was := storyPlan(), storyPlan()
	was.Scene, p.Scene = "旧公寓的客厅，一张木桌，厚窗帘", "海边的礁石滩"
	was.Shots[0].Picture, was.Shots[1].Picture = "母亲把钥匙放在木桌上。", "儿子站在窗帘前，低头看钥匙。"
	p.Shots[0].Picture, p.Shots[1].Picture = "母亲把钥匙放在礁石上。", was.Shots[1].Picture
	if got := told(f.Check(p, was, nil, &Edit{})); !strings.Contains(got, "第 2 镜的「窗帘」") || strings.Contains(got, "第 3 镜") {
		t.Fatal(got)
	}
	// A line that the user replaces is not a line lost.
	p = storyPlan()
	p.Shots[0].Lines = []Line{{Who: "母亲", Text: "钥匙你收好。"}}
	f.Said = append(f.Said, "第一句改成：钥匙你收好。")
	if got := told(f.Check(p, storyPlan(), nil, &Edit{})); got != "" {
		t.Fatal(got)
	}
}
