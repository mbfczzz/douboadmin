package director

import (
	"strings"
	"testing"
)

// A mouth is told to move only where it is seen: not over a dish from near by,
// not of somebody who has their back to the camera.
func TestAMouthMovesWhereItIsSeen(t *testing.T) {
	const moves = "说话时嘴部可见，口型同步。"
	shot := func(cast string, s Shot) string {
		c, _ := cardOf(t, storyFacts(), film(cast, s))
		return c.Prompt[strings.Index(c.Prompt, "镜头1"):]
	}
	for name, c := range map[string]struct {
		cast       string
		shot       Shot
		has, hasnt string
	}{
		"in the picture":          {"老板娘=图片1", say("老板娘擦着柜台。", "老板娘：想吃点啥？"), moves, "画外音"},
		"called by a part of it":  {"店员阿琳=图片1", say("阿琳抬头。", "店员阿琳：欢迎光临。"), moves, "画外音"},
		"over a dish":             {"老板娘=图片1", say("特写，盘子里的卤猪蹄油亮。", "老板娘：二十八一斤。"), "老板娘的画外音：“二十八一斤。”", moves},
		"over who listens":        {"老板娘=图片1 小刘=图片2", Shot{Seconds: 5, Picture: "小刘猛地抬头。", Lines: []Line{{Who: "小刘", Text: "真的？"}, {Who: "老板娘", Text: "真的。"}}}, "老板娘的画外音：“真的。”" + moves, ""},
		"with their back to us":   {"客人= 老板娘=图片1", say("客人背对镜头坐着，只拍到后脑和肩；老板娘站在对面。", "客人：贵不贵？", "老板娘：不贵。"), "老板娘" + moves, "客人" + moves},
		"nobody else in it":       {"客人=", say("客人坐在床边，正脸不入镜。", "客人：贵不贵？"), "开口说：“贵不贵？”", moves},
		"and then turning around": {"客人=", say("客人背对镜头站着，听见声音慢慢回头。", "客人：是你？"), moves, "客人" + moves},
		"and then looking up":     {"阿哲=图片1", say("台灯下坐着的阿哲背对镜头，慢慢抬起头看向镜头。", "阿哲：这次记得还。"), moves, "阿哲" + moves},
		"a thought beside it":     {"女主=图片1", Shot{Seconds: 5, Picture: "女主低头。", Lines: []Line{{Who: "女主", Text: "没事。"}, {Who: "女主", Text: "说点别的啊！", Voice: "内心独白"}}}, moves + "内心独白、旁白和画外音不张嘴。", ""},
	} {
		if got := shot(c.cast, c.shot); !strings.Contains(got, c.has) || c.hasnt != "" && strings.Contains(got, c.hasnt) {
			t.Errorf("%s: %s", name, got)
		}
	}
	// Called otherwise than in the cast, or forgotten: the model is asked.
	p := film("店主=图片1", say("近景，张嬢嬢指着柜台里的卤味笑。", "店主：来尝尝。"))
	if got := told(storyFacts().Check(p, Plan{}, nil, nil)); !strings.Contains(got, "第 1 镜里是「店主」在说话，画面却没有写到") {
		t.Fatal(got)
	}
}

// Of two who are replaced, each speaks as who they are now.
// "他看着镜头开口说话", and all that is heard is his wife, who is not seen.
func TestNobodyMovesTheirLipsToAnothersVoice(t *testing.T) {
	wife, himself := Line{Who: "妻子", Voice: "画外音", Text: "饮多啲靓茶。"}, Line{Who: "丈夫", Text: "多谢。"}
	for picture, c := range map[string]struct {
		lines []Line
		asked bool
	}{
		"丈夫放下茶杯，看着镜头开口说话，说完笑容停住。": {[]Line{wife}, true},
		"丈夫边喝茶边说着什么。":             {[]Line{wife}, true},
		"丈夫看着镜头，笑着听，不开口说话。":       {[]Line{wife}, false},
		"丈夫放下茶杯，对着镜头说话。":          {[]Line{himself, wife}, false},
		"丈夫张口说话，嘴型跟着音频1动。":        {[]Line{wife}, false},
		"丈夫端着茶杯，听见远处的说话声，回过头。":    {[]Line{wife}, false},
		"丈夫正在说话，旁边的人都笑了。":         {nil, false},
	} {
		if got := (Plan{Shots: []Shot{{Seconds: 5, Picture: picture, Lines: c.lines}}}).mouthed(); (len(got) > 0) != c.asked {
			t.Error(picture, told(got))
		}
	}
}

func TestWhoSpeaksAfterASwapOfTwo(t *testing.T) {
	two := []Swap{{Who: "穿西装的男士", To: "图片2", Wears: "格子衫"}, {Who: "穿格子衬衫的男士", To: "图片1", Wears: "深色西装"}}
	p := Plan{Kind: "video", Resolution: "720p", Original: &Original{Video: "视频1", Use: "change", Swaps: two, Lines: []Line{{Who: "穿西装的男士", Text: "张总，年终奖呢？"}, {Who: "穿格子衬衫的男士", Text: "在路上了。"}}}}
	if c, _ := cardOf(t, storyFacts(), p); !strings.Contains(c.Prompt, "穿西装的男士（换成@图片2的人）开口说：“张总，年终奖呢？”") {
		t.Fatal(c.Prompt)
	}
	p.Original.Swaps, p.Original.Lines = two[:1], p.Original.Lines[:1]
	if c, _ := cardOf(t, storyFacts(), p); !strings.Contains(c.Prompt, "台词：穿西装的男士开口说：") {
		t.Fatal(c.Prompt)
	}
}
