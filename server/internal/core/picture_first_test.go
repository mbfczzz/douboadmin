package core

import "testing"

// Who takes whose photo is as the user said, whichever of the two they named first.
func TestAPhotoNamedBeforeItsPerson(t *testing.T) {
	for said, want := range map[string]string{
		"图片1是男主，图片2是女主，把视频1复刻一遍": "男主用@图片1，女主用@图片2，把视频1复刻一遍",
		"图片1和图片2分别为男女主角，复刻视频1":   "男主用@图片1，女主用@图片2，复刻视频1",
		"图1图2分别是女男主角":            "女主用@图片1，男主用@图片2",
		"@图片3 作为女主角":             "女主角用@图片3",
		"图片1和图片2分别是男主和女主":        "男主用@图片1，女主用@图片2",
		"图1、图2依次是老板和顾客":          "图1、图2依次是老板和顾客",
		"图片1是老板，图片2是老板娘":         "图片1是老板，图片2是老板娘",
		"图片1是主角，图片2是配角":          "图片1是主角，图片2是配角",
		"图1男，图2女，复刻视频1":          "男主用@图片1，女主用@图片2，复刻视频1",
		"图1女图2男":                 "女主用@图片1，男主用@图片2",
		"图1女，图2女":                "图1女，图2女",
		"图1男装，图2女装":              "图1男装，图2女装",
		"图片1和图片2为男女主角":           "图片1和图片2为男女主角", // in no order
		"图片1是男主的衣服":              "图片1是男主的衣服",
		"女主说：“图片1是男主”":           "女主说：“图片1是男主”",
		"男主用图片1":                 "男主用图片1",
	} {
		if got := personFirst(said, true); got != want {
			t.Errorf("%s\n got %s\nwant %s", said, got, want)
		}
		if personFirst(said, false) != said {
			t.Errorf("%s: changed where there is no video", said)
		}
	}
	have := map[string]bool{"视频1": true, "图片1": true, "图片2": true}
	reply := "好。\n```plan\n" + `{"kind":"video","duration":10,"title":"x","prompt":"参考@视频1复刻。","editVideo":"@视频1","shots":[],"faceReplacement":{"videoMode":"motion","faces":[{"role":"蓝衣男士","image":"@图片2"},{"role":"白衣女生","image":"@图片1"}]}}` + "\n```"
	got := PrepareAgentVideoPlan(reply, "图片1是男主，图片2是女主，把视频1复刻一遍", have)
	p, _, _ := lastFilmPlan(got)
	for _, face := range renderedPortraits(p.Prompt) {
		if isHim(face.Role) != (face.Image == "@图片1") {
			t.Errorf("%s takes %s: %s", face.Role, face.Image, p.Prompt)
		}
	}
	if len(renderedPortraits(p.Prompt)) != 2 {
		t.Error(got)
	}
}
