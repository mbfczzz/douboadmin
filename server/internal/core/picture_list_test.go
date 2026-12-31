package core

import (
	"reflect"
	"strings"
	"testing"
)

// However a list of pictures is typed, it is all of them.
func TestEveryPictureOfAListIsNamed(t *testing.T) {
	for said, want := range map[string]string{
		"人物图片4，产品参考图片1.图片2.图片3，人物五官不改变": "人物图片4，产品参考图片1、图片2、图片3，人物五官不改变",
		"产品参考图片1 图片2 图片3，人物图片4":         "产品参考图片1、图片2、图片3，人物图片4",
		"产品参考图片1-3，人物图片4":               "产品参考图片1、图片2、图片3，人物图片4",
		"产品参考@图片1~@图片3":                 "产品参考@图片1、@图片2、@图片3",
		"产品参考图1.2.3，人物图4":               "产品参考图1、图2、图3，人物图4",
		"产品是图片1，2，3，人物是图片4":             "产品是图片1、图片2、图片3，人物是图片4",
		"图片10.11的两美":                    "图片10、图片11的两美",
		"图片1，图片2，图片3":                   "图片1、图片2、图片3",
		"图片1和2":                         "图片1和图片2",
		"图片1、2和3个人":                     "图片1、图片2和3个人",
		"图片1至图片4":                       "图片1、图片2、图片3、图片4",
		"女主用图片1.图片2做背景":                 "女主用图片1，图片2做背景",
	} {
		if got := eachPicture(said); got != want || eachPicture(got) != got {
			t.Errorf("%s\n got %s\nwant %s", said, got, want)
		}
	}
	for _, said := range strings.Split("女主换成图片1，图片2是背景|图片1，3秒后切换|图片1.5倍|图片1到图片2的转场|@图片1 图1：替换|图片1：0-3秒，图片2：3-5秒|图18—20秒|女主换成图片1，2号女生不变|她说：“图片1，2，3”|图片1（正面）、图片2（背面）|用图片1 2 3做|"+
		"第1张图片1.8米|图片1，2人都换|@图片1、@图片2。按此生成", "|") {
		if got := eachPicture(said); got != said {
			t.Errorf("%s became %s", said, got)
		}
	}
}

// A plan that uses all the product's pictures is not asked which one it is.
func TestAllPicturesOfAProductAreUsed(t *testing.T) {
	names := map[string]string{"p1": "图片1", "p2": "图片2", "p3": "图片3", "p4": "图片4"}
	have := map[string]bool{"图片1": true, "图片2": true, "图片3": true, "图片4": true}
	for _, listed := range strings.Split("图片1.图片2.图片3|图片1-3|图1.2.3|图片1，2，3|图片1 图片2 图片3|图片1、图片2、图片3", "|") {
		in := JobInput{Kind: "chat", Purpose: "agent", Prompt: AsGiven("做一条15秒的种草视频，人物图片4，产品参考" + listed + "，不要添加字幕"), Assets: []string{"p1", "p2", "p3", "p4"}}
		if roles := MaterialRoles(in.Prompt); !reflect.DeepEqual(roles["商品"], []string{"图片1", "图片2", "图片3"}) {
			t.Errorf("%s: %v", listed, roles)
		}
		reply := "好。\n```plan\n" + string(Data(map[string]any{"kind": "video", "title": "种草", "duration": 15, "prompt": "人物：@图片4 的青年女性。商品：@图片1、@图片2、@图片3 中的笋尖。镜头1：她夹起笋尖。"})) + "\n```"
		m := FirstMemory(in, names)
		p := m.Planned(reply, in).Hearing(in.Prompt)
		if got := p.CheckPlanSources(p.PrepareVideoPlan(reply, in.Prompt, have), in, have, ""); planFence.FindString(got) == "" {
			t.Errorf("%s: %s", listed, got)
		}
	}
}

// Captions that come out wrong are not to; that is no wish to have none.
func TestNoGarbledCaptionsIsNoWishForNone(t *testing.T) {
	for said, want := range map[string]int{"不要文字乱码": 0, "不要字幕错别字": 0, "不要出现文字变形": 0, "不要字幕，不要文字乱码": -1, "加字幕，不要字幕错位": 1, "不要字幕": -1, "不要文字": -1, "不要文字，乱码": -1} {
		if got := subtitlePreference(said); got != want {
			t.Errorf("%s: %d, not %d", said, got, want)
		}
	}
}
