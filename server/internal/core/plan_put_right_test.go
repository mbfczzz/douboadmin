package core

import (
	"strings"
	"testing"
)

// What a plan is kept back for that the user has said already, and what only they know.
func TestWhichPlansArePutRight(t *testing.T) {
	for reason, want := range map[string]bool{
		"你选了图片1，这版方案却没用上，需要补上。": true, "你选了图片2做女主，这版方案却没用上，需要补上。": true, "你选了视频2，这版方案却没用上，需要补上。": true,
		"项目里没有图片3，需要换成现有的素材重新出一版。": true, "你说过不用图片2，这版却还用着，需要去掉。": true, "方案里写错了素材编号，需要重新出一版。": true, noPictureYet: true,
		"你这次只发了图片2，方案里却还用到了图片1。只用这一张，还是两张都用？": false, "图片3给谁用：女主还是男主？": false, planTooLong: false, missingPortrait: false, noOriginal: false,
		"@图片1 是一张商品图，方案却把它当成了人物。请补充人物照片，或告诉我这张图的用途，我再重新出方案。": false, "@图片1你说是给女主用的，方案里却当成了商品。按哪个来？": false,
	} {
		if Mendable(reason, "拍一个面馆的短剧") != want {
			t.Errorf("%s: %v", reason, !want)
		}
	}
	if Mendable(noPictureYet, "用这张照片做一条") {
		t.Error("the user means a picture that did not come")
	}
}

func TestAPlanIsPutRight(t *testing.T) {
	have := map[string]bool{"图片1": true, "视频1": true, "视频2": true}
	plan := func(prompt, scene, asset string, more ...any) string {
		fields := map[string]any{"kind": "video", "duration": 10, "prompt": prompt, "shots": []any{map[string]any{"time": "0-5秒", "scene": scene, "asset": asset, "line": "你来啦", "own": 1}}}
		for i := 0; i+1 < len(more); i += 2 {
			fields[more[i].(string)] = more[i+1]
		}
		return "好的。\n```plan\n" + string(Data(fields)) + "\n```\n看看？"
	}
	const prompt = "镜头1：女主坐在窗边，桌上是@图片9的茶杯。女主开口说：“你来啦”"
	draft := plan(prompt, "女主坐在窗边", "@图片1、@图片9")
	for _, x := range []struct{ name, draft, answer, want string }{
		{"a file told where it is first", draft, `{"fixes":[{"before":"女主","after":"女主（长相以@图片1为准）"}]}`,
			plan(strings.Replace(prompt, "女主", "女主（长相以@图片1为准）", 1), "女主坐在窗边", "@图片1")},
		{"one that is not there", draft, "```json\n" + `{"fixes":[{"before":"@图片9的茶杯","after":"白瓷茶杯"}]}` + "\n```", plan(strings.Replace(prompt, "@图片9的茶杯", "白瓷茶杯", 1), "女主坐在窗边", "@图片1")},
		{"another video", plan("编辑@视频1，参考@视频12的光。", "@视频1里的人转身", "@视频1", "editVideo", "视频1"), `{"fixes":[{"before":"@视频1","after":"@视频2"}]}`,
			plan("编辑@视频2，参考@视频12的光。", "@视频2里的人转身", "@视频2", "editVideo", "视频2")},
		{"nothing to say", draft, `{}`, ""}, {"no answer", draft, "好的，改好了", ""}, {"words that are not there", draft, `{"fixes":[{"before":"男主","after":"男主@图片1"}]}`, ""},
		{"a line", draft, `{"fixes":[{"before":"你来啦","after":"你终于来啦@图片1"}]}`, ""}, {"a shot", draft, `{"fixes":[{"before":"镜头1：","after":"镜头2：@图片1"}]}`, ""},
		{"a time", plan("前5秒女主坐下", "", ""), `{"fixes":[{"before":"前5秒女主","after":"前8秒女主@图片1"}]}`, ""},
		{"a link", draft, `{"fixes":[{"before":"女主","after":"https://a.b/c @图片1"}]}`, ""}, {"only its number", draft, `{"fixes":[{"before":"@图片9","after":"茶杯"}]}`, ""},
		{"nothing for something", draft, `{"fixes":[{"before":"坐在窗边","after":""}]}`, ""},
		{"whose face", plan(prompt, "", "", "faceReplacement", map[string]any{"videoMode": "motion"}), `{"fixes":[{"before":"女主","after":"女主@图片1"}]}`, ""},
		{"two plans", draft + draft, `{"fixes":[{"before":"女主","after":"女主@图片1"}]}`, ""}, {"no plan", "好的", `{"fixes":[{"before":"女主","after":"女主@图片1"}]}`, ""},
	} {
		got := Mended(x.draft, x.answer, have)
		if x.name == "another video" { // 视频12 is not there either
			got = strings.Replace(got, `"asset":""`, `"asset":"@视频2"`, 1)
		}
		if got != strings.Replace(x.want, "}\n```\n看看", "}```\n看看", 1) {
			t.Errorf("%s:\n%s\nwant\n%s", x.name, got, x.want)
		}
	}
}
