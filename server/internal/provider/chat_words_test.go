package provider

import (
	"doubo/server/internal/core"
	"doubo/server/internal/vision"
	"strings"
	"testing"
)

// One sentence, in a project as it stands, comes to one thing: the next part
// of a drama, a cover, 后期 of what is there, or none of them.
func TestASentenceComesToOneThing(t *testing.T) {
	sent := func(t *testing.T, d *drama) []string { // only the user's own video
		row, _ := d.Get(t.Context(), "assets", "source")
		row.Data = core.Data(map[string]any{"type": "video/mp4", "duration": 30.0})
		_, _ = d.Put(t.Context(), "assets", row, row.Version)
		return []string{"source"}
	}
	made := func(t *testing.T, d *drama) []string {
		d.reads[d.make(0, "一只猫在窗台上看雨。")] = vision.Reading{}
		return nil
	}
	begun := func(_ *testing.T, d *drama) []string { d.begin(); return nil }
	covered := func(t *testing.T, d *drama) []string {
		made(t, d)
		ask := d.reelAsk("给这条视频做一张封面")
		turn := projectTurn(t.Context(), d, ask, true)
		prompt, picture := "以@"+coverOf(turn).Name+"的画面为准，加标题“看雨”", coverOf(turn).Picture
		d.save(ask, markedPlan(t.Context(), d, turn, coverPlan(prompt)))
		image := d.turn(prompt, picture)
		image.Input.Kind, image.Input.Purpose = "image", ""
		d.save(image, "asset:"+core.ResultID(image.ID))
		d.put("assets", core.ResultID(image.ID), "u", map[string]any{"type": "image/png", "width": 1080, "height": 1920})
		return nil
	}
	for name, c := range map[string]struct {
		project func(*testing.T, *drama) []string
		said    map[string]string // what it comes to -> how it is said
	}{
		"a video sent": {sent, map[string]string{"post": "把音量调大一点|去掉背景音|把第5秒到第8秒去掉|保留前10秒|右上角一直显示店名|把这两段合一起|英文版"}},
		"a video made": {made, map[string]string{"part": "接着拍|接着这条视频往下拍", "cover": "给这条探店视频做个封面|给成片做个封面", "post": "音量小一点|写上「夏日特惠」",
			"": "15秒的带货视频，要封面|我要一条带货视频，还要封面|再做一条，配个封面|帮我做视频和封面|接着做一条口红的|接下来做防晒霜的|接着做下一个产品"}},
		"a drama begun":   {begun, map[string]string{"part": "接着拍|下一段她去找父亲", "cover": "给整部短剧做个封面|给完整版做个封面", "post": "把音量调大一点|去掉背景音|把第5秒到第8秒去掉|删掉开头"}},
		"a cover is made": {covered, map[string]string{"cover": "用第8秒的画面|换一张", "post": "把视频剪到10秒|把视频前3秒剪掉|音量大一点", "": "标题换成雨夜归人"}},
	} {
		for want, all := range c.said {
			for _, q := range strings.Split(all, "|") {
				d := filmProjectOf(t)
				d.sellsPictures()
				j := projectTurn(t.Context(), d, d.reelAsk(q, c.project(t, d)...), true)
				got := ""
				for kind, is := range map[string]bool{"part": filmStep(j) != nil, "cover": coverOf(j) != nil, "post": postOnly(j)} {
					if is {
						got += kind
					}
				}
				if got != want || strings.Contains(d.system(j), "【后期】") != (want == "post") && want != "" {
					t.Errorf("%s, %s: %q, want %q", name, q, got, want)
				}
			}
		}
	}
}
