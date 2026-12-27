package core

import (
	"strings"
	"testing"
)

// The project remembers a plan, and a work made from it, by the prompt as
// the model wrote it: every rule that goes on from it reads what it always
// did. Only what the plan was told is taken out again, wherever the app or
// the user left it; a row that the model or the user wrote stays.
func TestThePlanIsRememberedAsItWasWritten(t *testing.T) {
	names := map[string]string{"cat": "图片1"}
	plan := map[string]any{"kind": "video", "title": "猫粮", "duration": 15, "prompt": catFilm, "shots": shotsAt("0-2秒", "2-5秒", "5-15秒"), "light": "窗光", "join": "停在碗上"}
	told := timedOf(timedReply(plan))
	prompt, _ := promptOf(t, told)
	if w := planWork(Job{ID: "chat", Result: told}); w.Prompt != catFilm || w.Duration != 15 || strings.Join(w.Told, "|") != "【光线】窗光。|【衔接】停在碗上。" || prompt == catFilm {
		t.Fatalf("the plan:\n%s\n%v", w.Prompt, w.Told)
	}
	chat := Job{ID: "chat", Status: "succeeded", Input: JobInput{Kind: "chat", Purpose: "agent", SessionID: "s", Prompt: "用图片1的猫拍一条猫粮广告"}, Result: told}
	for name, sent := range map[string][2]string{
		"as it was told":                  {prompt, catFilm},
		"with a line typed behind it":     {prompt + "\n结尾加一个品牌定格。", catFilm + "\n结尾加一个品牌定格。"},
		"with a row rewritten":            {strings.Replace(prompt, "【光线】窗光。", "【光线】夜晚路灯，只照亮碗沿。", 1), catFilm + "\n【光线】夜晚路灯，只照亮碗沿。"},
		"with shots sent along by an app": {prompt + "\n分镜：\n镜头2：（用@图片1）", catFilm + "\n分镜：\n镜头2：（用@图片1）"},
	} {
		var m AgentMemory
		m.Observe(chat, names)
		if m.Draft.Prompt != catFilm {
			t.Fatalf("the draft:\n%s", m.Draft.Prompt)
		}
		m.Observe(Job{ID: "made", Status: "succeeded", Input: JobInput{Kind: "video", SessionID: "s", Prompt: sent[0], Assets: []string{"cat"}, Duration: 15}}, names)
		if m.Confirmed.Prompt != sent[1] {
			t.Errorf("the work made from it, %s:\n%s", name, m.Confirmed.Prompt)
		}
	}
	// Rows that are the prompt's own, in a plan of any kind, are remembered
	// with it: a picture, an edit of an original, a swap, a video whose
	// model wrote one at the end.
	for name, own := range map[string]map[string]any{
		"a picture":        {"kind": "image", "prompt": "一张香薰蜡烛的电商主图，主体以@图片1为准。\n【光线】柔和的左侧窗光\n【色彩】莫兰迪暖灰"},
		"an edit":          {"kind": "video", "editVideo": "@视频1", "editMode": true, "prompt": "编辑@视频1，把杯子换成@图片1。\n【光线】改成夜晚的冷色路灯。"},
		"a swap":           {"kind": "video", "prompt": "参考@视频1复刻成片。\n【主体】将@视频1中的女主主体替换为@图片1中的人物。人脸必须优先替换，不能只换衣服。\n【声音】去掉原声；改成男声。台词：“你好”"},
		"a row of its own": {"kind": "video", "prompt": catFilm + "\n【色彩】主色取自@图片1的包装。", "shots": shotsAt("0-2秒", "2-5秒", "5-15秒"), "light": "窗光"},
	} {
		want, _ := own["prompt"].(string)
		if w := planWork(Job{ID: "chat", Result: timedOf(timedReply(own))}); w.Prompt != want {
			t.Errorf("%s is remembered as\n%s", name, w.Prompt)
		}
	}
}
