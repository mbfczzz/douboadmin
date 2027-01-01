package director

import (
	"strings"
	"testing"
)

// say is a shot in which these speak: 妈妈：作业写完了吗？
func say(picture string, lines ...string) Shot {
	s := Shot{Seconds: 5, Picture: picture, Camera: "固定机位"}
	for _, l := range lines {
		who, text, _ := strings.Cut(l, "：")
		s.Lines = append(s.Lines, Line{Who: who, Text: text})
	}
	return s
}

func film(cast string, shots ...Shot) Plan {
	p := Plan{Kind: "video", Ratio: "9:16", Resolution: "720p", Duration: 15, Shots: shots}
	for _, one := range strings.Fields(cast) {
		name, file, _ := strings.Cut(one, "=")
		p.Cast = append(p.Cast, Role{Name: name, Files: names(strings.Split(file, ","))})
	}
	return p.Tidy()
}

// Ordinary requests, each with a plan that does what it asks: to send one back
// costs the user a wait and a call, and may talk the model out of it.
func TestRightPlansAreNotSentBack(t *testing.T) {
	for name, c := range map[string]struct {
		message  string
		attached string
		plan     Plan
		not      []int
	}{
		"two people in one photo": {"图1是我和老公的合照，做个15秒的纪念日视频", "图片1", film("妻子=图片1 丈夫=图片1", say("妻子点蜡烛。"), say("丈夫端来蛋糕。")), nil},
		"a short line in a long one": {"图1妈妈，图2儿子，15秒\n妈妈：作业写完了吗？\n儿子：写完了。\n妈妈：真的？\n儿子：真的写完了，不信你看。", "图片1 图片2",
			film("妈妈=图片1 儿子=图片2", say("妈妈推门。", "妈妈：作业写完了吗？", "儿子：写完了。"), say("妈妈挑眉。", "妈妈：真的？"), say("儿子举起本子。", "儿子：真的写完了，不信你看。")), []int{1}},
		"what they do in the middle of it": {"15秒，图1是老板，图2是顾客\n顾客：西瓜甜吗？\n老板：这个（拍了拍西瓜）是今天刚到的，包甜。", "图片1 图片2",
			film("老板=图片1 顾客=图片2", say("顾客弯腰看西瓜。", "顾客：西瓜甜吗？"), say("老板拍了拍西瓜。", "老板：这个是今天刚到的，包甜。")), []int{1}},
		"what they do behind it": {"20秒，图1男主，图2女主，咖啡馆\n男主：你终于来了。起身拉开椅子\n女主：路上堵车。放下包坐下来\n男主：喝点什么？", "图片1 图片2",
			film("男主=图片1 女主=图片2", say("男主起身，拉开对面的椅子。", "男主：你终于来了。"), say("女主放下包，坐下来。", "女主：路上堵车。"), say("男主推过菜单。", "男主：喝点什么？")), []int{1}},
		"three speakers in a row": {"15秒，一家人吃年夜饭，台词按下面：\n妈妈：吃饭啦 孩子：来啦 爸爸：等我一下\n最后一家人碰杯", "",
			film("妈妈= 孩子= 爸爸=", say("妈妈端鱼上桌。", "妈妈：吃饭啦"), say("孩子跑出来，爸爸擦手。", "孩子：来啦", "爸爸：等我一下")), []int{1, 3}},
		"shots with a voice over": {"15秒花店\n镜头一：推开木门。旁白：天亮之前，花先到。\n镜头二：剪花枝。旁白：刺都替你剪掉了。", "",
			film("老板=", say("老板推开木门。", "旁白：天亮之前，花先到。"), say("老板剪去花枝上的刺。", "旁白：刺都替你剪掉了。")), []int{1}},
		"rows that only announce": {"新剧本：\n图2快递员，图3护士\n快递员：麻烦签收。\n护士：放这儿就行。", "",
			film("快递员=图片2 护士=图片3", say("快递员递出盒子。", "快递员：麻烦签收。"), say("护士抬头。", "护士：放这儿就行。")), nil},
		"speakers in rows of their own": {"爷爷和孙女，15秒\n爷爷\n风筝要顺着风放。\n孙女（抬头）\n那它想去哪儿？", "",
			film("爷爷= 孙女=", say("爷爷放线。", "爷爷：风筝要顺着风放。"), say("孙女抬头看天。", "孙女：那它想去哪儿？")), []int{1}},
		"a sign, and no captions": {"不要字幕，门口的海报上写着：自带小板凳", "", func() Plan {
			p := film("大爷=", say("墙上贴着手写海报，写着“自带小板凳”。"), say("大爷扛起板凳。"))
			p.Captions = "none"
			return p
		}(), nil},
		"both say the same":            {"图1是爸妈的合照，两个人各说一句新年快乐", "图片1", film("爸爸=图片1 妈妈=图片1", say("爸爸举杯。", "爸爸：新年快乐"), say("妈妈笑了。", "妈妈：新年快乐")), nil},
		"words the model was to write": {"文案你来写。买一送一，只限三天。", "", film("老板=", say("老板招手。", "老板：今天起买一送一，只限三天，快带上朋友来。")), nil},
	} {
		f := storyFacts(c.message)
		_, f.Rows = Numbered(c.message)
		f.Attached = strings.Fields(c.attached)
		if c.plan.Duration = 15; strings.Contains(c.message, "20秒") {
			f.Makers[0].Seconds = append(f.Makers[0].Seconds, 20)
			c.plan.Duration = 20
		}
		if got := told(f.Check(c.plan, Plan{}, c.not, nil)); got != "" {
			t.Errorf("%s: %s", name, got)
		}
	}
}

// The same of edits: each does what was asked, and nothing else.
func TestRightEditsAreNotSentBack(t *testing.T) {
	was := film("店主=图片1", say("店主翻动卤锅，热气升起。", "店主：老味道，一口就回到小时候。"), say("卤牛肉切片，刀落下。"), say("店主端来盘子。", "店主：今天进店，两件八折。"))
	was.Scene, was.Light = "老街上的卤味店，木灶台，傍晚", "灶火从下方照亮店主的脸"
	const first = "给我的卤味店做一条15秒口播，女店主（图1）出镜，台词：“老味道，一口就回到小时候。今天进店，两件八折。”"
	line := func(no, text string) string {
		return `{"shots":[{"no":` + no + `,"lines":[{"who":"店主","text":"` + text + `"}]}]}`
	}
	for message, arguments := range map[string]string{
		"把八折改成七折":           line("3", "今天进店，两件七折。"),
		"今天改成明天":            line("3", "明天进店，两件八折。"),
		"第一句前面加个大家好":        line("1", "大家好，老味道，一口就回到小时候。"),
		"删掉第二个镜头":           `{"shots":[{"no":2,"do":"remove"}]}`,
		"店里加几盆绿植":           `{"set":{"scene":"老街上的卤味店，木灶台，窗台上三盆绿植，傍晚"}}`,
		"改成横屏":              `{"set":{"ratio":"16:9"}}`,
		"整体变成30秒":           `{"set":{"duration":30}}`,
		"第二镜短一点，3秒":         `{"shots":[{"no":2,"seconds":3}],"set":{"duration":15}}`,
		"改成一张图，做封面":         `{"set":{"kind":"image","picture":"店主端着盘子，热气升起。"}}`,
		"算了，直接把视频1里的女生换成图1": `{"set":{"original":{"video":"视频1","use":"change","swaps":[{"who":"女生","to":"图片1"}]}}}`,
	} {
		f, e := storyFacts(first, message), edit(t, arguments)
		f.Pictures = []Maker{{Name: "图", Sizes: []string{"2K"}, Ratios: []string{"9:16"}}}
		p, problems := e.Apply(was)
		p = p.Tidy().Timed(was)
		if got := told(append(problems, f.Check(p, was, nil, &e)...)); got != "" {
			t.Errorf("%s: %s", message, got)
		}
	}
}

// What an edit loses or leaves out is told, as with a new plan.
func TestWrongEditsAreTold(t *testing.T) {
	swapped := Plan{Kind: "video", Resolution: "720p", Original: &Original{Video: "视频1", Use: "change", Swaps: []Swap{{Who: "男主播", To: "图片1"}, {Who: "女主播", To: "图片2"}}}}
	const script = "台词换成下面的，其他不变：\n母亲：你约我来，不是为了看书吧。\n儿子：你还是这么直接。\n母亲：公司要把你那个项目停了。"
	for name, c := range map[string]struct {
		was       Plan
		message   string
		attached  string
		arguments string
		want      string
	}{
		"a row of the new script":    {storyPlan(), script, "", `{"shots":[{"no":1,"lines":[{"who":"母亲","text":"你约我来，不是为了看书吧。"}]},{"no":2,"lines":[{"who":"儿子","text":"你还是这么直接。"}]}]}`, "第 4 行"},
		"one of two lines alone":     {storyPlan(), "母亲：你约我来，不是为了看书吧。\n儿子：你还是这么直接。", "", `{"shots":[{"no":1,"lines":[{"who":"母亲","text":"你约我来，不是为了看书吧。"}]}],"reply":"照你写的改好了。"}`, "少了「你还是这么直接。」"},
		"one of two under a request": {storyPlan(), "台词换成这两句：\n母亲：你约我来，不是为了看书吧。\n儿子：你还是这么直接。", "", `{"shots":[{"no":1,"lines":[{"who":"母亲","text":"你约我来，不是为了看书吧。"}]}],"reply":"照你写的改好了。"}`, "第 3 行「儿子：你还是这么直接。」"},
		"the picture sent with it":   {storyPlan(), "母亲换成这张", "图片3", `{"set":{"title":"新"}}`, "图片3没有用上"},
		"a letter of an older line":  {storyPlan(), "第二镜推近一点", "", `{"shots":[{"no":2,"camera":"推近","lines":[{"who":"儿子","text":"开的是哪一扇门？"}]}]}`, "变成了「开的是哪一扇门？」"},
		"the two change places":      {swapped, "男主播穿西装，女主播穿旗袍，人不变", "", `{"set":{"original":{"video":"视频1","use":"change","swaps":[{"who":"男主播","to":"图片2","wears":"西装"},{"who":"女主播","to":"图片1","wears":"旗袍"}]}}}`, "这次两个人对调了"},
		"one of two swaps":           {swapped, "背景换成海边", "", `{"set":{"original":{"video":"视频1","use":"change","swaps":[{"who":"男主播","to":"图片1"}],"changes":["背景换成海边"]}}}`, "「女主播换成图片2」"},
		"somebody still in a shot":   {storyPlan(), "儿子换成图3", "图片3", `{"set":{"cast":[{"name":"儿子","files":["图片3"]}]}}`, "cast 里没有「母亲」了"},
		"somebody still in a row": {func() Plan {
			p := Plan{Kind: "video", Ratio: "9:16", Resolution: "720p", Duration: 10, Cast: []Role{{Name: "橘猫", Look: "橘色短毛"}}, Color: "暖木色为主，橘猫的毛最亮", Shots: []Shot{
				{Seconds: 5, Picture: "橘猫盯着鱼。", Camera: "固定机位"}, {Seconds: 5, Picture: "橘猫叼着鱼跑出门口。", Camera: "固定机位，猫跑出画面后停住"}}}
			return p
		}(), "猫换成柯基吧", "", `{"set":{"cast":[{"name":"柯基","look":"短腿"}],"color":"暖木色为主，柯基的毛最亮"},"shots":[{"no":1,"picture":"柯基盯着鱼。"},{"no":2,"picture":"柯基叼着鱼跑出门口。"}]}`, "第 2 镜 里却还写着"},
		"one line of two in a shot": {func() Plan {
			p := storyPlan()
			p.Shots[0].Lines = append(p.Shots[0].Lines, Line{Who: "儿子", Text: "开的是哪扇门？"})
			p.Shots[0].Picture, p.Shots[1].Lines = "母亲把钥匙推给儿子。", nil
			return p
		}(), "儿子那句改成：这是什么？", "", `{"shots":[{"no":1,"lines":[{"who":"儿子","text":"这是什么？"}]}]}`, "「就留下这把钥匙。」去掉了"},
		"words nobody asked to change": {storyPlan(), "儿子那句太长了，中间切一下母亲的脸", "", `{"shots":[{"no":2,"lines":[{"who":"儿子","text":"什么门？"}]}]}`, "「开的是哪扇门？」变成了「什么门？」"},
		"a row on a shot that is another": {func() Plan {
			p := storyPlan()
			p.Camera = "先近后远；第二镜两人一起笑"
			return p
		}(), "儿子别笑出声，点点头就行", "", `{"shots":[{"no":2,"picture":"儿子拿起钥匙，点了点头。"}]}`, "camera 里还写着「第二镜」"},
		"the line that was to go":               {storyPlan(), "第一句删了", "", `{"shots":[{"no":1,"lines":[]}]}`, "用户要去掉的就是它吗"},
		"all of its words, with another format": {swapped, "改成竖屏", "", `{"set":{"ratio":"9:16"}}`, "视频1 的画幅是 16:9"},
	} {
		f, e := storyFacts("母亲：就留下这把钥匙。\n儿子：开的是哪扇门？", c.message), edit(t, c.arguments)
		_, f.Rows = Numbered(c.message)
		f.Attached, f.Makers = strings.Fields(c.attached), nil // what the models make is not the point here
		p, problems := e.Apply(c.was)
		if got := append(problems, f.Check(p.Tidy().Timed(c.was), c.was, nil, &e)...); !strings.Contains(told(got), c.want) || len(got) != 1 || got[0].Hard {
			t.Errorf("%s: %s", name, told(got))
		}
	}
}

// A picture written into the wrong shot is sent back with the words that were
// there, for the model to put back: left out, it would stay.
func TestAPictureInTheWrongShotIsSentBack(t *testing.T) {
	was, e := storyPlan(), edit(t, `{"set":{"duration":15},"shots":[{"no":2,"seconds":8,"picture":"母亲把钥匙放在桌上。"}]}`)
	p, _ := e.Apply(was)
	if got := storyFacts("第二镜再长两秒").Check(p.Tidy().Timed(was), was, nil, &e); !strings.Contains(told(got), "第 2 镜原来是「儿子拿起钥匙。」") || !got[0].Hard {
		t.Fatal(told(got))
	}
	e = e.Then(edit(t, `{"shots":[{"no":2,"seconds":8,"picture":"儿子拿起钥匙。"}]}`))
	p, _ = e.Apply(was)
	if got := told(storyFacts("第二镜再长两秒").Check(p.Tidy().Timed(was), was, nil, &e)); got != "" || p.Shots[1].Seconds != 8 {
		t.Fatal(got, p.Shots)
	}
}

// What the model has stood by once is not asked about with every change to come.
func TestWhatWasSettledIsNotAskedAgain(t *testing.T) {
	was := Plan{Kind: "video", Resolution: "720p", Duration: 15, Ratio: "9:16", Original: &Original{Video: "视频1", Use: "change", Swaps: []Swap{{Who: "女主播", To: "图片1"}}, Changes: []string{"电视里改成播放音乐节目"}}}
	f := storyFacts("换成图1，加长到15秒，竖屏")
	if got := f.Check(was, Plan{}, nil, nil); len(got) != 3 {
		t.Fatal(told(got))
	}
	e := edit(t, `{"set":{"original":{"changes":["电视里改成播放音乐节目","背景换成海边"]}}}`)
	p, _ := e.Apply(was)
	if p.Duration != 15 || p.Ratio != "9:16" {
		t.Fatal("what was asked for before is gone:", p.Duration, p.Ratio)
	}
	f.Said = append(f.Said, "背景换成海边")
	if got := told(f.Check(p.Tidy().Timed(was), was, nil, &e)); got != "" {
		t.Fatal(got)
	}
	// "图1太嫩了，换图2": the note of the first is an old one.
	was.Asks, was.Duration, was.Ratio = []string{"女主播换成图片1的人"}, 0, ""
	e2 := edit(t, `{"set":{"original":{"swaps":[{"who":"女主播","to":"图片2"}]}}}`)
	p2, _ := e2.Apply(was)
	if got := told(f.Check(p2.Tidy().Timed(was), was, nil, &e2)); got != "" || p2.Original.Swaps[0].To != "图片2" {
		t.Fatal(got)
	}
	// But a picture that comes with this message, or a row of it, is new.
	f.Attached = []string{"图片3"}
	if got := told(f.Check(p.Tidy().Timed(was), was, nil, &e)); !strings.Contains(got, "图片3没有用上") {
		t.Fatal(got)
	}
}

// The original's sound stays or goes as a whole, and what is not seen needs no
// new film.
func TestWhatCanBecomeOfTheSound(t *testing.T) {
	swap := []Swap{{Who: "女主播", To: "图片1"}}
	lines := []Line{{Who: "女主播", Text: "今天进店，两件八折。"}}
	for name, c := range map[string]struct {
		o    Original
		want string
	}{
		"only without sound":       {Original{Mute: true}, "hand_over"},
		"only other music":         {Original{Changes: []string{"背景音乐换成轻快的钢琴曲"}}, "hand_over"},
		"only other words":         {Original{Lines: lines}, "hand_over"},
		"only other sound":         {Original{Sound: "换成男声"}, "hand_over"},
		"words, nobody swapped":    {Original{Lines: lines, Changes: []string{"背景换成海边"}}, "把 mute、lines 和 sound 去掉"},
		"music, nobody swapped":    {Original{Sound: "不要背景音乐", Changes: []string{"背景换成海边"}}, "把 mute、lines 和 sound 去掉"},
		"a swap with other music":  {Original{Swaps: swap, Sound: "不要背景音乐"}, "单改「不要背景音乐」不会起作用"},
		"music among the changes":  {Original{Swaps: swap, Changes: []string{"不要背景音乐"}}, "写进 original.sound"},
		"a hand with six fingers":  {Original{Swaps: swap}, "|每只手五根手指，不多不少"},
		"a sound among the rules":  {Original{Swaps: swap}, "写在这里不起作用|不要背景音乐"},
		"a change among the rules": {Original{Swaps: swap}, "写进 original 的 changes|背景换成海边"},
		"somebody who sings":       {Original{Changes: []string{"旁边加一个跟着唱歌的小女孩"}}, ""},
		"music on a screen":        {Original{Changes: []string{"电视里改成播放音乐节目"}}, "就保持这样"},
		"somebody who is quiet":    {Original{Changes: []string{"结尾图片2的女士走进来接过花，不说话"}}, ""},
		"a swap with new words":    {Original{Swaps: swap, Lines: lines}, ""},
		"a thing among the people": {Original{Swaps: []Swap{{Who: "金色口红", To: "图片4"}}}, "图片4 看起来是商品图"},
		"silence by an edit":       {Original{Swaps: swap, Mute: true, Way: "edit"}, "只有参考模式能做"},
		"one picture for two":      {Original{Swaps: []Swap{{Who: "男主播", To: "图片1"}, {Who: "女主播", To: "图片1"}}}, "各发一张单人照"},
	} {
		c.o.Video, c.o.Use = "视频1", "change"
		f := storyFacts("今天进店，两件八折。")
		f.Files["图片4"] = File{Kind: "image", Shows: "商品图"}
		want, rule, _ := strings.Cut(c.want, "|")
		p := Plan{Kind: "video", Resolution: "720p", Original: &c.o, Rules: strings.Fields(rule)}
		if got := told(f.Check(p, Plan{}, nil, nil)); want == "" && got != "" || !strings.Contains(got, want) {
			t.Errorf("%s: %s", name, got)
		}
		if want == "" && rule != "" {
			if card, _ := cardOf(t, f, p); !strings.Contains(card.Prompt, strings.ReplaceAll(rule, "，", "、")) {
				t.Errorf("%s: %s", name, card.Prompt)
			}
		}
	}
	f := storyFacts()
	f.Ways = map[string][]string{"视频1": {"recast", "edit"}}
	if got := told(f.Check(Plan{Kind: "video", Resolution: "720p", Original: &Original{Video: "视频1", Use: "change", Swaps: swap, Mute: true}}, Plan{}, nil, nil)); !strings.Contains(got, "去不掉原声") {
		t.Error(got)
	}
}
