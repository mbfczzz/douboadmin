package provider

import (
	"doubo/server/internal/core"
	"encoding/json"
	"slices"
	"strings"
	"testing"
)

func coverPlan(prompt string) string {
	return "用第 4.2 秒她回头的画面。\n```plan\n" + string(core.Data(map[string]any{"kind": "image", "title": "雨夜封面", "ratio": "9:16", "prompt": prompt, "shots": []any{}})) + "\n```"
}

func (d *drama) sellsPictures() {
	d.put("models", "i", "", core.Model{Name: "Seedream", Kind: "image", Published: true, Available: true, Resolutions: []string{"2K"}, Modes: []string{"t2i", "i2i"}, ReferenceTypes: []string{"image"}})
}

// A cover is drawn over the best picture of the video, which is seen whole
// once, cut and among the project's materials before the plan is written.
func TestACoverIsDrawnOverThatVideo(t *testing.T) {
	d := filmProjectOf(t)
	d.sellsPictures()
	older := d.make(0, "一只猫在窗台上看雨。")
	video := d.make(0, "林晚在雨里回头。")
	seen := reading("")
	_ = seen.Cover.UnmarshalJSON([]byte("4.2"))
	d.reads[video], d.reads[older] = seen, reading("")
	asked := d.reelAsk("给刚才的视频做个封面，标题写「雨夜归人」")
	j := projectTurn(t.Context(), d, asked, true)
	c := coverOf(j)
	if c == nil || c.Picture != core.FrameID(video, 4.2) || c.Ratio != "9:16" || !strings.HasPrefix(c.Name, "图片") || d.labels()[c.Picture] != c.Name || !slices.Equal(d.seen, []string{video}) {
		t.Fatalf("%+v %v", c, d.seen)
	}
	if shown := filmShown(j).Input.Assets; !slices.Equal(shown, []string{c.Picture}) || len(j.Input.Assets) != 0 {
		t.Error(shown, j.Input.Assets)
	}
	system, note := d.told(j)
	for _, not := range []string{"clips 按播放顺序写", "【本轮原片编辑】", "【连续剧情】"} {
		if strings.Contains(system, not) {
			t.Error("told of", not)
		}
	}
	for _, want := range []string{"【封面】用户要的是成片2的封面", "第4.2秒的画面取好：@" + c.Name, "林晚跑到桥下"} {
		if !strings.Contains(note, want) {
			t.Error("missing", want, note)
		}
	}
	for name, turn := range map[string]core.Job{"as asked": j, "picked up": asked} {
		answer := markedPlan(t.Context(), d, turn, coverPlan("以@"+c.Name+"的画面为准，人物长相、服装和场景不变，中上部加标题“雨夜归人”。"))
		at := planBlock.FindString(answer)
		var plan struct{ Kind, Prompt string }
		if json.Unmarshal([]byte(strings.TrimSuffix(strings.TrimPrefix(at, "```plan\n"), "\n```")), &plan) != nil || plan.Kind != "image" || !strings.Contains(plan.Prompt, "@"+c.Name) || !strings.Contains(plan.Prompt, "雨夜归人") {
			t.Error(name, answer)
		}
	}
	// The second that was said, of the video that was said.
	j = d.reelAsk("用第8秒的画面做封面")
	j.Input.About = older
	if c := coverOf(projectTurn(t.Context(), d, j, false)); c == nil || c.Video != "成片1" || c.At != 8 || c.Seen {
		t.Errorf("%+v", c)
	}
}

func TestACoverOfAPartIsNoNextPart(t *testing.T) {
	d := filmProjectOf(t)
	d.sellsPictures()
	first := d.begin()
	j := projectTurn(t.Context(), d, d.ask("给第1段做个封面"), true) // 后期 is not open: covers still are
	if c := coverOf(j); filmStep(j) != nil || c == nil || c.Picture != core.FrameID(first, 10) || reelOf(j).Told {
		t.Fatalf("%+v %+v", c, filmStep(j))
	}
	if s := filmStep(projectTurn(t.Context(), d, d.reelAsk("接着拍"), true)); s == nil || s.Part != 2 {
		t.Errorf("%+v", s)
	}
}

func TestWhenACoverIsLeftToTheUser(t *testing.T) {
	d := filmProjectOf(t)
	d.make(0, "一只猫在窗台上看雨。")
	if c := coverOf(projectTurn(t.Context(), d, d.reelAsk("做个封面"), true)); c != nil {
		t.Error("no model draws over a picture", c)
	}
	d.sellsPictures()
	old := d.reelAsk("做个封面")
	old.Input.AgentTurn.Film = false
	own := d.reelAsk("用这张图做个封面", "p1")
	for name, j := range map[string]core.Job{"an older mini-program": old, "their own picture": own, "something else": d.reelAsk("做一张商品封面")} {
		if c := coverOf(projectTurn(t.Context(), d, j, true)); c != nil || len(d.cut) > 0 {
			t.Error(name, c, d.cut)
		}
	}
}

// With nothing known of a video, a picture from its first third is taken, at
// a second that can be told.
func TestACoverWithoutHavingSeenTheVideo(t *testing.T) {
	d := filmProjectOf(t)
	d.sellsPictures()
	j := d.turn("林晚在雨里回头。")
	j.Input.Kind, j.Input.Purpose = "video", ""
	video := d.finish(j, 10.04)
	c := coverOf(projectTurn(t.Context(), d, d.reelAsk("给刚才的视频做个封面"), true))
	if c == nil || c.At != 3.3 || c.Picture != core.FrameID(video, 3.3) {
		t.Fatalf("%+v", c)
	}
}

// 用第8秒的画面 and 换一张, said of the cover: its video, another second.
func TestAnotherPictureForTheCover(t *testing.T) {
	d := filmProjectOf(t)
	d.sellsPictures()
	video := d.make(0, "林晚在雨里回头。")
	later := d.make(0, "一只猫在窗台上看雨。")
	d.reads[video], d.reads[later] = reading(""), reading("")
	first := d.reelAsk("给刚才的视频做个封面")
	first.Input.About = video
	c := coverOf(projectTurn(t.Context(), d, first, true))
	if c == nil || c.Video != "成片1" {
		t.Fatalf("%+v", c)
	}
	d.save(first, coverPlan("以@"+c.Name+"的画面为准，中上部加标题“雨夜归人”。"))
	again := func(q string) *core.Cover { return coverOf(projectTurn(t.Context(), d, d.reelAsk(q), true)) }
	if got := again("用第8秒的画面"); got == nil || got.Video != "成片1" || got.Picture != core.FrameID(video, 8) || got.Name == c.Name {
		t.Fatalf("%+v", got)
	}
	// Drawn or not, another one is another second.
	drawn := d.turn("封面")
	drawn.Input.Kind, drawn.Input.Purpose, drawn.Input.Assets = "image", "", []string{c.Picture}
	d.save(drawn, "asset:"+core.ResultID(drawn.ID))
	seconds := map[float64]bool{c.At: true, 8: true}
	for _, q := range []string{"换一张", "换个画面试试"} {
		got := again(q)
		if got == nil || got.Video != "成片1" || seconds[got.At] || got.At <= 0 {
			t.Fatalf("%s: %+v, had %v", q, got, seconds)
		}
		seconds[got.At] = true
	}
	if got := again("用视频1第3秒的画面"); got != nil && got.Video != "视频1" {
		t.Errorf("%+v", got)
	}
	// 那张不好，换一张: the cover itself comes with it (api.attachMade).
	j := d.reelAsk("那张不好，换一张", c.Picture)
	if coverOf(projectTurn(t.Context(), d, j, true)) != nil {
		t.Error("a picture the user sent is what they want")
	}
	if j.Input.AgentTurn.Made = "用户说的图就是刚做好的。"; coverOf(projectTurn(t.Context(), d, j, true)) == nil {
		t.Error("the cover as it was")
	}
	// Its title is the picture's, not the video's.
	for q, told := range map[string]bool{"标题换成「归途」": false, "字再大一点": false, "改成方图": false, "给视频加上标题": true, "加上字幕": true, "把视频改成竖屏": true, "配一段轻快的音乐": true} {
		if d.planned(q).Told != told {
			t.Error(q, !told)
		}
	}
}
