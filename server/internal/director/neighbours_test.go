package director

import (
	"strings"
	"testing"
)

// The everyday neighbours of what a pattern is for: each was caught by one that
// was made for the sentence beside it.

func swapOf(s Swap) Plan {
	s.Who, s.To = "长发女主播", "图片1"
	return Plan{Kind: "video", Resolution: "720p", Original: &Original{Video: "视频1", Use: "change", Swaps: []Swap{s}}}
}

func TestOnlyTheOriginalsClothesAreKept(t *testing.T) {
	for _, wears := range []string{"白衬衫，裤子与原片一致", "白色T恤，外套沿用原片", "白衬衫，下装用视频1里的", "@图片3那件风衣，鞋子照原片", "红色唐装，款式与原片不同", "白衬衫，不要和原片一样", "黑色西装，和原片区分开", "原片的裤子和白衬衫",
		"原片衣服外面套一件黑色皮衣", "原片服装外披红色披肩", "原片服装戴上墨镜", "原片衣服再戴一顶草帽", "原片服装的红色款", "原片里男主播的衣服", "视频里老板的衣服", "原片里店员的服装"} {
		if s := swapOf(Swap{Wears: wears}).Tidy().Original.Swaps[0]; s.Wears != wears || len(s.Keep) > 0 {
			t.Errorf("%s: %+v", wears, s)
		}
	}
	for _, wears := range []string{"保留原片服装", "沿用原片服装", "沿用原片", "与原视频保持一致", "和原片完全一样", "照原片穿", "视频1里她穿的那件红围裙", "视频1女主播的衣服", "视频1里她身上那件", "穿得和原片一样", "视频里那件外套", "和原片那套一样", "与原片那套一致", "原片的穿搭", "沿用原片的搭配", "保留原片服装和配饰", "和原片一模一样", "跟原片里穿的一样", "原片里女主播穿的那件红裙子",
		"和原片一样的衣服", "和原片完全一样的衣服", "与原片一致的服装", "原片原来的衣服", "保留原片人物的服装", "保留原片黑色的衣服", "保留原片的衣服", "视频中的那身衣服"} {
		if s := swapOf(Swap{Wears: wears}).Tidy().Original.Swaps[0]; s.Wears != "" || len(s.Keep) != 1 {
			t.Errorf("%s: %+v", wears, s)
		}
	}
}

func TestARuleHoldsInAChangedVideo(t *testing.T) {
	for rule, want := range map[string]string{
		"不要变成原来的人": "", "中途不要换成别的衣服": "", "不要去掉她的耳环": "", "换成的人脸要一直清楚": "", "嘴型跟台词对得上": "",
		"不要出现字幕和水印，每只手五根手指": "每只手五根手指", "两人下身都穿牛仔裤；手部正常": "两人下身都穿牛仔裤、手部正常",
	} {
		p := swapOf(Swap{})
		p.Rules = []string{rule}
		if got := told(storyFacts().Check(p, Plan{}, nil, nil)); got != "" {
			t.Errorf("%s: %s", rule, got)
		}
		if want == "" {
			want = rule
		}
		if c, _ := cardOf(t, storyFacts(), p); !strings.Contains(c.Prompt, want) || c.Prefer != "recast" {
			t.Errorf("%s: %s %s", rule, c.Prefer, c.Prompt)
		}
	}
	for rule, silent := range map[string]bool{"不要背景音乐": false, "全程只有环境声，没有人声": false, "保留原声": true} { // never against what becomes of the sound
		p := swapOf(Swap{})
		p.Rules, p.Original.Mute = []string{rule, "手部正常"}, silent
		if c, _ := cardOf(t, storyFacts(), p); strings.Contains(c.Prompt, strings.Split(rule, "，")[0]) || !strings.Contains(c.Prompt, "手部正常") {
			t.Error(rule, c.Prompt)
		}
	}
	p := swapOf(Swap{})
	p.Cast = []Role{{Name: "背景", Look: "保持原片"}, {Name: "旁白", Look: "中年男声"}, {Name: "长发女主播", Files: []string{"图片1"}, Look: "换成图片1里的人"}}
	if got := told(storyFacts().Check(p.Tidy(), Plan{}, nil, nil)); got != "" {
		t.Error(got)
	}
	p.Cast = []Role{{Name: "旁边的男士", Look: "改成光头"}} // told, not dropped
	if got := told(storyFacts().Check(p.Tidy(), Plan{}, nil, nil)); !strings.Contains(got, "cast 不起作用") {
		t.Error(got)
	}
}

func TestALookOfLettersIsSaidOnceAndNotAgainstItself(t *testing.T) {
	film := storyPlan()
	film.Captions = "speech"
	film.Shots[1].Lines[0].Caption = "Which door is it?"
	for look, c := range map[string]struct{ has, hasNot string }{
		"放在画面上面": {"白字黑边", "画面下方"}, "左上角": {"", "画面下方"}, "青色": {"画面下方", "白字黑边"}, "棕色大字": {"画面下方", "白字黑边"}, "大字": {"画面下方显示字幕，大字，白字黑边", "没有"},
		"白字黑边": {"画面下方显示字幕，白字黑边，和声音", "没有"}, "中英双语": {"画面下方显示字幕，中英双语", "没有"}, "圆角边框": {"画面下方", "没有"}, "屏幕顶端": {"", "画面下方"}, "靠上": {"", "画面下方"},
	} {
		film.Letters = look
		if card, _ := cardOf(t, storyFacts(), film); !strings.Contains(card.Prompt, c.has) || strings.Contains(card.Prompt, c.hasNot) || !strings.Contains(card.Prompt, look) || !strings.Contains(card.Prompt, "Which door is it?") {
			t.Errorf("%s: %s", look, card.Prompt)
		}
	}
	film.Captions, film.Letters = "none", ""
	if card, _ := cardOf(t, storyFacts(), film); strings.Contains(card.Prompt, "Which door") {
		t.Error(card.Prompt)
	}
	poster := Plan{Kind: "image", Ratio: "3:4", Resolution: "2K", Picture: "一对新人，上方写着「良缘永结」。", Letters: "金色书法字体"}
	if card, _ := cardOf(t, storyFacts(), poster); !strings.Contains(card.Prompt, "图上的字：金色书法字体") {
		t.Error(card.Prompt)
	}
}

// What is written on a thing is no caption, and the captions are not asked about
// where the user has just spoken of them.
func TestLettersOnThingsAndCaptionsTakenAway(t *testing.T) {
	for picture, laid := range map[string]string{
		"T恤上印着大字“加油”": "", "玻璃门上贴着大字“营业中”": "", "他举起手机，上面写着大字“买一送一”": "", "车身上喷着标题「出发」": "",
		"日历被风翻动，画面下方淡入“三年后”": "三年后", "画面上方打出“开业大吉”，门慢慢打开": "开业大吉", "她推开门，片尾浮现『明天见』": "明天见",
		"画面中央打出“新车上市”": "新车上市", "画面中央打出“第二杯半价”": "第二杯半价", "画面上方出现大字“开门大吉”": "开门大吉", "用毛笔书法打出“江湖夜雨”": "江湖夜雨", "片尾打出大字，内容是“明天见”": "明天见", "片尾海报上的大字“明天见”": "", "片头标题“老街的早晨”从店门上方落下": "老街的早晨", "墙上浮现「明天见」": "",
	} {
		if got := (Plan{Shots: []Shot{{Picture: picture}}}).laid(); got != laid {
			t.Errorf("%s: %q", picture, got)
		}
	}
	was := storyPlan()
	was.Captions, was.Letters = "speech", "大字"
	e := edit(t, `{"set":{"captions":"none"}}`)
	p, _ := e.Apply(was)
	if got := told(storyFacts("字幕不要了").Check(p.Tidy().Timed(was), was, nil, &e)); got != "" || p.Letters != "" {
		t.Error(got, p.Letters)
	}
	kept := swapOf(Swap{}) // a look for captions that only stay is asked about, and is in no prompt
	kept.Letters, kept.Original.Stays = "白字黑边", []string{"字幕"}
	if c, _ := cardOf(t, storyFacts(), kept); !strings.Contains(told(storyFacts().Check(kept, Plan{}, nil, nil)), "captions_look 写了") || strings.Contains(c.Prompt, "字幕的样子") || strings.Contains(c.Prompt, "【修改】") {
		t.Error(c.Prompt)
	}
	kept.Original.Changes, kept.Original.Stays = []string{"字幕放大一点"}, nil
	if c, _ := cardOf(t, storyFacts(), kept); told(storyFacts().Check(kept, Plan{}, nil, nil)) != "" || !strings.Contains(c.Prompt, "字幕的样子：白字黑边") {
		t.Error(c.Prompt)
	}
	both := swapOf(Swap{})
	both.Captions, both.Original.Stays, both.Original.Changes = "only", []string{"字幕"}, []string{"结尾打出“开业大吉”"}
	if got := told(storyFacts().Check(both, Plan{}, nil, nil)); got != "" {
		t.Error(got)
	}
	both.Captions, both.Original.Stays, both.Original.Changes = "none", []string{"除字幕外的其他画面"}, nil
	if got := told(storyFacts().Check(both, Plan{}, nil, nil)); got != "" {
		t.Error(got)
	}
}

func TestANoteOfAPictureIsNoUseOfIt(t *testing.T) {
	for _, ask := range []string{"不用图片3", "做完再用图片3做一张海报", "出一张图片1:1", "图片4K高清", "图片3先不用", "出一张图片9:16的", "不要用图片3", "图片3不要了"} {
		p := storyPlan()
		p.Asks = []string{ask}
		if got := told(storyFacts().Check(p, Plan{}, nil, nil)); got != "" {
			t.Errorf("%s: %s", ask, got)
		}
	}
	for _, ask := range []string{"杯子换成图片3的马克杯不要改别的", "图片1,2,3都要用到", "图3：3岁的妹妹", "10秒之后背景换成图片3", "台词不要动 背景换成图片3的店", "图片3不要变形"} {
		p := storyPlan()
		p.Asks = []string{ask}
		if got := told(storyFacts().Check(p, Plan{}, nil, nil)); !strings.Contains(got, "asks 里写到了图片3") {
			t.Errorf("%s: %s", ask, got)
		}
	}
	p := storyPlan() // the files of every field that reaches the prompt are looked up
	p.Shots[1].Lines[0].How = "照@音频9的语气"
	if got := told(storyFacts().Check(p, Plan{}, nil, nil)); !strings.Contains(got, "没有「音频9」") {
		t.Error(got)
	}
}

func TestWhoIsPickedIsFoundUnderTheShorterName(t *testing.T) {
	p := Plan{Kind: "video", Resolution: "720p", Original: &Original{Video: "视频1", Use: "change", Swaps: []Swap{{Who: "画面中间的女士", To: "图片1"}}}}.Tidy()
	f := storyFacts()
	f.Picked = map[string]string{"画面中间的女士": "图片1"}
	if got := told(f.Check(p, Plan{}, nil, nil)); got != "" {
		t.Error(p.Original.Swaps, got)
	}
}

func TestAVoiceWithAnEntryOfItsOwnAndAPartOfIt(t *testing.T) {
	f := storyFacts()
	f.Files["音频1"] = File{Kind: "audio", Seconds: 8}
	for i := range f.Makers {
		f.Makers[i].Takes, f.Makers[i].Sounds = append([]string{"audio"}, f.Makers[i].Takes...), 15
	}
	long := Line{Who: "女主", Text: strings.Repeat("今天进店两件八折", 3)}
	p := Plan{Kind: "video", Duration: 15, Cast: []Role{{Name: "女主", Files: []string{"图片1"}}, {Name: "口播原声", Files: []string{"音频1"}}},
		Shots: []Shot{{Seconds: 5, Picture: "女主开口，用@音频1的原声。", Lines: []Line{long}}, {Seconds: 10, Picture: "女主举起杯子。", Lines: []Line{long}}}}
	if got := told(f.recordings(p)); got != "" {
		t.Error(got)
	}
	p.Shots[1].Seconds, p.Shots[0].Picture, p.Duration = 5, "女主开口，用@音频1的第2秒到第5秒。", 10
	if got := told(f.recordings(p)); got != "" {
		t.Error(got)
	}
	p.Shots[0].Picture, p.Shots[1].Seconds = "0-3秒她抬头，用@音频1的原声开口。", 3
	if p.Duration = 8; told(storyFacts().recordings(p)) != "" { // no such file there
		t.Error("?")
	}
	f.Makers[0].Seconds = append(f.Makers[0].Seconds, 8)
	p.Shots[0].Picture, p.Shots[1].Picture = "女主抬头。", "0-3秒她用@音频1的原声开口。"
	if got := told(f.recordings(p)); !strings.Contains(got, "会被截掉") {
		t.Error(got)
	}
	if got := (Plan{Shots: []Shot{{Picture: "她想了想，对着镜头说话。", Lines: []Line{{Who: "旁白", Voice: "旁白", Text: "那年夏天。"}}}}}).mouthed(); len(got) != 1 {
		t.Error("a thought before it hides that she speaks")
	}
	for picture, lines := range map[string]int{"两人边走边说笑。": 1, "他想开口说什么，又咽了回去。": 1, "收音机里有人在说话，他听着。": 1} {
		if got := (Plan{Shots: []Shot{{Picture: picture, Lines: []Line{{Who: "旁白", Voice: "旁白", Text: "那年夏天。"}}[:lines]}}}).mouthed(); len(got) > 0 {
			t.Error(picture, told(got))
		}
	}
}

// Numbers in words are told of, and a prompt that the app would cut is not made.
func TestWhatCannotBeTakenIsTold(t *testing.T) {
	for _, c := range []struct{ seconds, lost string }{{`"三十秒"`, "duration"}, {`"３０秒"`, ""}, {`"自动"`, ""}, {`"与原片一致"`, ""}, {`"一样长"`, ""}} {
		var got Changed
		lost, err := Read(EditPlan, `{"set":{"duration":`+c.seconds+`},"reply":"好"}`, &got)
		if err != nil || strings.Contains(strings.Join(lost, " "), "duration") != (c.lost != "") || c.seconds == `"３０秒"` && string(got.Set["duration"]) != "30" {
			t.Error(c.seconds, lost, err, string(got.Set["duration"]))
		}
	}
	for text, want := range map[string]string{`"1分30秒"`: "90", `"1分钟"`: "60", `"45秒"`: "45"} {
		var got Changed
		if _, err := Read(EditPlan, `{"set":{"duration":`+text+`},"reply":"好"}`, &got); err != nil || string(got.Set["duration"]) != want {
			t.Error(text, err, string(got.Set["duration"]))
		}
	}
	p := storyPlan()
	for i := range p.Shots {
		p.Shots[i].Picture = strings.Repeat("雨落在窗上，", 1300)
	}
	if _, _, err := storyFacts().Card(p); err == nil || !strings.Contains(err.Error(), "最多 20000 个") {
		t.Error(err)
	}
}
