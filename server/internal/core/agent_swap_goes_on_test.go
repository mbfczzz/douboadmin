package core

import (
	"strings"
	"testing"
)

func TestJustThePhoto(t *testing.T) {
	m := AgentMemory{Pictures: []string{"图片3"}}
	for _, q := range []string{"参考图换成这张", "用这张", "换成这张", "换成她", "就用这个", "这张更清楚", "这张比较清晰", "用这张照片", "换这张图", "人物用这张", "把人物图换成这张", "照片换一下，用这张", "重新传了一张，用这个", "换张照片", "换成这张图里的人", "按刚才说的，就用这张图", "参考图换成@图片3", "人物换成图片3", "帮我把照片换成这张吧！"} {
		if got := m.thePhoto(q); got != "图片3" {
			t.Errorf("%q: %q", q, got)
		}
	}
	for _, q := range []string{"背景换成这张", "给女主穿这件衣服", "参考这张图的色调", "手里拿着这个包", "不要用这张", "别换成她", "加上这个logo", "做一张海报", "女主用这张", "参考图换成图片1和图片2", "这张图是什么", ""} {
		if got := m.thePhoto(q); got != "" {
			t.Errorf("%q: %q", q, got)
		}
	}
	if got := (AgentMemory{Pictures: []string{"图片3", "图片4"}}).thePhoto("用这张"); got != "" {
		t.Error("one of two", got)
	}
	if got := (AgentMemory{}).thePhoto("参考图换成@图片2"); got != "图片2" {
		t.Error("one of the project", got)
	}
}

func TestWhatMayEndASwap(t *testing.T) {
	for q, may := range map[string]bool{"背景换到海边": false, "节奏快一点": false, "重新出方案": false, "去掉水印": false, "保留原声": false, "只换脸": false,
		"不换人了": true, "只换背景": true, "只把背景换到海边": true, "人物还是原来的": true, "人物不变": true, "恢复原样": true, "换个人": true, "取消替换": true} {
		if got := mayEndSwap(q); got != may {
			t.Errorf("%q: %v", q, got)
		}
	}
}

// Of two people, one is asked for by name; a photo without one is asked about.
func TestAPhotoForOneOfTwo(t *testing.T) {
	have := map[string]bool{"视频1": true, "图片1": true, "图片2": true, "图片3": true}
	body := map[string]any{"kind": "video", "editVideo": "@视频1", "prompt": shortPlan, "faceReplacement": faceReplacement{VideoMode: "motion", Faces: []faceReference{{"女主", "@图片1"}, {"男主", "@图片2"}}}}
	reply := "```plan\n" + string(Data(body)) + "\n```"
	first := planWork(Job{ID: "a", Result: AgentMemory{}.PrepareVideoPlan(reply, "女主换成图片1，男主换成图片2"+editMark, have)})
	m := AgentMemory{Draft: first, Pictures: []string{"图片3"}, Files: map[string]string{"图片1": "a", "图片2": "b", "视频1": "v"}}
	if last := m.lastCast(); len(last) != 2 {
		t.Fatal(last, first.Prompt)
	}
	him, her := "女主主体替换为@图片1中的人物；将男主主体替换为@图片3中的人物", "女主主体替换为@图片3中的人物；将男主主体替换为@图片2中的人物"
	for q, want := range map[string]string{"男主用这张": him, "男主换成这个人": him, "把男主换成我": him, "女主换成她": her, "把视频里的女主换成这位": her, "参考图换成这张": "图片3给谁用：女主还是男主？"} {
		if got := m.PrepareVideoPlan(reply, q+editMark, have); !strings.Contains(got, want) {
			t.Errorf("%s:\n%s", q, got)
		}
	}
	if got := WayOn("图片3给谁用：女主还是男主？", "参考图换成这张", nil, nil, true); !strings.HasSuffix(got, "接下来：女主换成@图片3｜男主换成@图片3") {
		t.Error(got)
	}
}
