package director

import (
	"regexp"
	"strconv"
	"strings"
	"testing"

	"doubo/server/internal/core"
)

// What the released mini-program reads out of a card (miniprogram/utils/agent-plan.ts):
// every line stands in the prompt, every picture is named there, the prompt is
// no summary of the shots, and no stretch of seconds runs past the film.
func TestTheAppReadsTheCardAsItIsMeant(t *testing.T) {
	p := storyPlan()
	p.Sound, p.Rules = "背景音乐用@音频1的第30到45秒", []string{"大字写“10-15秒出锅”"}
	p.Cast[0].Use = "取20-35秒作为口播原声"
	p.Shots[0].Lines = append(p.Shots[0].Lines, Line{Who: "儿子", Text: "妈，泡面0到10秒别开盖，10到25秒刚好。"})
	p.Shots[2].Lines = []Line{{Who: "旁白", Text: "门开了。"}}
	p.Shots[1].Picture += "他数了0到30秒。"
	c, _ := cardOf(t, storyFacts(), p)
	scenes, ranges := 0, regexp.MustCompile(`(\d+(?:\.\d+)?)\s*(?:秒|s)?\s*[-–—~～至到]\s*(\d+(?:\.\d+)?)\s*(?:秒|s)`)
	for _, s := range c.Shots {
		scenes += len([]rune(s.Scene))
		if s.Line != "" && !strings.Contains(c.Prompt, s.Line) {
			t.Error("the app would add this line once more:", s.Line)
		}
		if s.Asset != "" && !strings.Contains(c.Prompt, "@"+s.Asset) {
			t.Error("a picture that the prompt does not name:", s.Asset)
		}
	}
	if len([]rune(c.Prompt)) < scenes {
		t.Error("taken for a summary")
	}
	for _, m := range ranges.FindAllStringSubmatch(c.Prompt, -1) {
		if end, _ := strconv.ParseFloat(m[2], 64); end > 15 {
			t.Error("the app takes the length of the film from this:", m[0])
		}
	}
	if !strings.Contains(c.Prompt, "大字写“10-15秒出锅”") || !strings.Contains(c.Prompt, "十到二十五秒刚好") || c.Shots[0].Asset != "图片1" || c.Shots[1].OnCamera != "儿子" || c.Shots[2].OnCamera != "" || !strings.Contains(c.Prompt, "旁白：“门开了。”") {
		t.Error(c.Prompt, c.Shots)
	}
	if n := strings.Count(c.Prompt, "@图片1"); n != 1 {
		t.Error("who is who is told once:", n)
	}
}

// How somebody speaks is told of every kind of voice: "最后一句像吵架那样喊
// 出来" is most often said of a narrator.
func TestHowALineIsSaidIsTold(t *testing.T) {
	for want, l := range map[string]Line{
		"女主压低声音，开口说：“走。”":                             {Who: "女主", How: "压低声音", Text: "走。"},
		"橘猫抱着薯片，一本正经地开口说：“走。”":                        {Who: "橘猫", How: "抱着薯片，一本正经地说", Text: "走。"},
		"女主开口说：“走。”":                                  {Who: "女主", How: "说", Text: "走。"},
		"旁白（四川话，低沉男声）：“走。”":                           {Who: "旁白", Voice: "旁白", How: "四川话，低沉男声", Text: "走。"},
		"男声旁白（像吵架那样喊出来）：“走。”":                         {Who: "男声旁白", How: "像吵架那样喊出来。", Text: "走。"},
		"小雅的内心独白（轻声）：“走。”":                            {Who: "小雅", Voice: "内心独白", How: "轻声", Text: "走。"},
		"女声旁白：“One stitch at a time.”（画面下方字幕：「一针一线」）": {Who: "女声旁白", Text: "One stitch at a time.", Caption: "“一针一线”"},
		"画外音：“走。”":                                    {Voice: "画外音", Text: "走。"},
		"男声旁白的画外音（大声，语速快）：“走。”":                       {Who: "男声旁白", Voice: "画外音", How: "大声，语速快", Text: "走。"},
	} {
		if got := l.said(); got != want {
			t.Errorf("%s, want %s", got, want)
		}
	}
}

// Of somebody or something without a picture all is told that was written.
func TestNothingToldOfTheCastIsLost(t *testing.T) {
	p := storyPlan()
	p.Cast = append(p.Cast, Role{Name: "蛋糕", Use: "自己做的奶油蛋糕，顶上一只歪歪的小兔子"}, Role{Name: "女儿", Look: "二十多岁", Use: "只有画外音，不出现在画面里"}, Role{Name: "猫"})
	if c, _ := cardOf(t, storyFacts(), p); !strings.Contains(c.Prompt, "蛋糕：自己做的奶油蛋糕，顶上一只歪歪的小兔子；女儿：二十多岁，只有画外音，不出现在画面里；猫。") {
		t.Fatal(c.Prompt)
	}
}

// Words that the user wants on the picture are not forbidden by the same
// prompt, neither on the card nor as it is sent; and those they do not want are.
func TestWordsAskedForAreNotForbidden(t *testing.T) {
	const ban = "【画面文字限制】"
	for name, c := range map[string]struct {
		captions, picture string
		rules             []string
		row               string
		banned            bool
	}{
		"a title":                         {"only", "全家挥手，画面下方打出「朵朵5岁生日快乐」。", []string{"不出现字幕和其他文字"}, "只有镜头里写明要打出的那几个", false},
		"a title, and no field":           {"", "全家挥手，画面下方打出「朵朵5岁生日快乐」。", []string{"除结尾那行祝福字外，不出现字幕和其他文字", "衣服不变"}, "只有镜头里写明要打出的那几个", false},
		"a title without quotes":          {"", "全家挥手，画面下方出现大字：朵朵5岁生日快乐。", []string{"其他地方不加字幕和画面文字", "衣服不变"}, "只有镜头里写明要打出的那几个", false},
		"what is said":                    {"speech", "孩子叫爸爸。", []string{"其他地方不加字幕和画面文字"}, "画面下方显示字幕", false},
		"a title, and a look without any": {"only", "大字「开业啦」淡入，暖色，没有其他字幕。", []string{"画面干净，不要字幕，衣服不变"}, "只有镜头里写明要打出的那几个", false},
		"none":                            {"none", "孩子叫爸爸。", nil, "", true},
		"none, by a rule":                 {"", "孩子叫爸爸。", []string{"不要字幕"}, "", true},
		"nothing said of it":              {"", "孩子叫爸爸。", []string{"衣服不变"}, "", false},
	} {
		p := storyPlan()
		p.Captions, p.Rules, p.Shots[2].Picture = c.captions, c.rules, c.picture
		card, _ := cardOf(t, storyFacts(), p)
		in := core.JobInput{Kind: "video", Prompt: card.Prompt}
		core.PrepareVideoPrompt(&in)
		if strings.Contains(in.Prompt, ban) != c.banned || !strings.Contains(card.Prompt, c.row) || strings.Contains(strings.Join(c.rules, ""), "衣服不变") != strings.Contains(card.Prompt, "衣服不变") {
			t.Errorf("%s: %s", name, in.Prompt)
		}
	}
}

// The same where a video is changed.
func TestWordsAskedForInAChangeAreNotForbidden(t *testing.T) {
	for captions, changes := range map[string][]string{
		"only":   {"开头画面上方打出大字「深蹲膝盖疼的进来」，不要其他字幕", "原来的字幕去掉"},
		"speech": {"背景换成海边，无字幕"},
	} {
		for _, swaps := range [][]Swap{nil, {{Who: "长发女主播", To: "图片1"}}} {
			p := Plan{Kind: "video", Captions: captions, Original: &Original{Video: "视频1", Use: "change", Changes: changes, Swaps: swaps}}
			card, _ := cardOf(t, storyFacts(), p)
			in := core.JobInput{Kind: "video", Prompt: card.Prompt}
			if core.PrepareVideoPrompt(&in); strings.Contains(in.Prompt, "【画面文字限制】") || captions == "only" && !strings.Contains(in.Prompt, "「深蹲膝盖疼的进来」") || captions == "only" && !strings.Contains(in.Prompt, "原片的其他字幕都不保留") || captions == "speech" && (!strings.Contains(in.Prompt, "背景换成海边") || !strings.Contains(in.Prompt, "原来的字幕换成新的")) {
				t.Errorf("%s, %v: %s", captions, swaps, in.Prompt)
			}
		}
	}
}

func TestNumbersAreSaidAsTheyAre(t *testing.T) {
	for in, want := range map[string]string{
		"百米从10.8到10.2秒": "百米从十点八到十点二秒", "平板支撑60到120秒": "平板支撑六十到一百二十秒", "0.5到1秒": "零点五到一秒", "105-110秒": "一百零五-一百一十秒",
		"1988-1999 收藏版": "1988-1999 收藏版", "5-10分钟": "5-10分钟",
	} {
		if got := timeless(in, 0); got != want {
			t.Errorf("%s: %s", in, got)
		}
	}
	if got := timeless("10-15秒出锅", 15); got != "10-15秒出锅" {
		t.Error("a stretch within the film was touched:", got)
	}
}

// Thirds of a second are told alike in the rows and in the prompt: else the app
// takes the shots for missing and sends them once more.
func TestTheRowsAndThePromptTellTheSameTimes(t *testing.T) {
	p := Plan{Kind: "video", Duration: 10, FixedTimes: true, Shots: []Shot{{Seconds: 3.33, Picture: "拉线。"}, {Seconds: 3.33, Picture: "放线。"}, {Seconds: 3.34, Picture: "收线。"}}}
	c, _ := cardOf(t, storyFacts(), p)
	if c.Shots[0].Time != "0-3.3秒" || c.Shots[1].Time != "3.3-6.7秒" || c.Shots[2].Time != "6.7-10秒" || !strings.Contains(c.Prompt, "03.3—06.7秒") || !strings.Contains(c.Prompt, "06.7—10秒") {
		t.Fatal(c.Shots, c.Prompt)
	}
}

func TestAShotIsShownWithWhomItIsAbout(t *testing.T) {
	p := Plan{Cast: []Role{{Name: "护士", Files: []string{"图片3"}}, {Name: "快递员", Files: []string{"图片2"}}, {Name: "男主"}}}
	for picture, want := range map[string]string{"护士站前，快递员停下，快递员递出盒子。": "图片2", "护士抬头。": "图片3", "男主站在窗前。": "", "空走廊。": "", "@图片3 的护士回头，快递员走开，快递员上车。": "图片3"} {
		if got := p.shows(Shot{Picture: picture}); got != want {
			t.Errorf("%s: %s", picture, got)
		}
	}
	if got := p.shows(Shot{Picture: "近景，护士举着手机，屏幕对着快递员，她抬头看向快递员。", Lines: []Line{{Who: "护士", Text: "那是导航。"}}}); got != "图片3" {
		t.Error(got)
	}
	if got := p.shows(Shot{Picture: "特写，护士点头。", Lines: []Line{{Who: "快递员", Text: "麻烦签收。"}}}); got != "图片3" {
		t.Error("who speaks is not in the picture:", got)
	}
	if got := p.shows(Shot{Picture: "门口。", Lines: []Line{{Who: "快递员", Text: "麻烦签收。"}}}); got != "图片2" {
		t.Error(got)
	}
}

func TestTooManyWordsAreCountedForTheUser(t *testing.T) {
	p := storyPlan()
	p.Shots[0].Lines = []Line{{Who: "母亲", Text: strings.Repeat("每天早上五点起来揉面", 12)}}
	_, notes := cardOf(t, storyFacts(), p)
	if len(notes) != 1 || !strings.Contains(notes[0], "15 秒怎么赶都念不完") || !strings.Contains(notes[0], "改成") {
		t.Fatal(notes)
	}
	f := storyFacts()
	f.Makers = f.Makers[:1]
	if _, notes = cardOf(t, f, p); !strings.Contains(notes[0], "最长 15 秒") {
		t.Fatal(notes)
	}
}

// The user's own times are kept, and the user told where they are too short.
func TestTheUsersOwnTimesCanBeTooShort(t *testing.T) {
	p := storyPlan()
	p.FixedTimes, p.Shots[0].Seconds, p.Shots[1].Seconds = true, 3, 8
	p.Shots[0].Lines[0].Text = "我不是不想早点回来，是每次刚要走，就有人把活推到我桌上。"
	if _, notes := cardOf(t, storyFacts(), p); len(notes) != 1 || !strings.Contains(notes[0], "镜头 1 只有 3 秒") {
		t.Fatal(notes)
	}
}
