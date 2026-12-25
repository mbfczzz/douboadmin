package core

import (
	"slices"
	"strings"
	"testing"
)

// A picture or a sound put to a use of its own is in both prompts, whether
// the model notes it, forgets it, or leaves out its number. Each row: 要求 /
// 模型写的 / 提示词里该有的.
func TestOtherPicturesReachThePrompt(t *testing.T) {
	face := faceReference{"女主", "@图片1"}
	for _, row := range strings.Split(strings.TrimSpace(`
女主穿图片3的衣服 /  / 女主穿@图片3的衣服
女主穿图片3的衣服 / 衣服换成@图片3 / 女主穿@图片3的衣服
手里拿图片3的口红 / 手里拿口红 / 手里拿@图片3的口红
背景参考图片3 /  / 背景参考@图片3
图片3是要展示的产品 /  / @图片3是要展示的产品
桌上放图片3的杯子，背景用图片2 / 背景用@图片2 / 桌上放@图片3的杯子|背景用@图片2
把包换成图片3 /  / 把包换成@图片3
把包换成图片3，算了，把包换成图片2 /  / 把包换成@图片2
风格参考图片3，戴墨镜 / 戴墨镜 / 戴墨镜|风格参考@图片3
配乐用音频1 /  / 配乐用@音频1
图片3不用 /  /
图片3备用 /  /
图片3是上一次生成的效果 /  /
`), "\n") {
		part := strings.Split(row+" ", " / ")
		want := strings.FieldsFunc(strings.TrimSpace(part[2]), func(r rune) bool { return r == '|' })
		for _, sep := range []string{"，", " ", "\n"} {
			m := AgentMemory{}
			prompt, edit := turnPlan(t, &m, "女主换成图片1"+sep+strings.ReplaceAll(part[0], "，", sep)+editMark, shortPlan, part[1], face)
			for _, text := range []string{prompt, edit} {
				got := slices.DeleteFunc(asksFor(text), func(line string) bool { return !strings.Contains(line, "@") && line != "戴墨镜" })
				if slices.Sort(want); !slices.Equal(got, want) {
					t.Errorf("%q, noted %q\n got %q\nwant %q", part[0], part[1], got, want)
				}
			}
		}
	}
	// Clothes in a picture of their own are neither the photo's nor kept.
	m := AgentMemory{}
	if prompt, _ := turnPlan(t, &m, "女主换成图片1，穿图片3"+editMark, shortPlan, "", face); !strings.Contains(prompt, "衣着以单独指定的服装图为准") {
		t.Error(prompt)
	}
}

// One left out all the same is told of, but not one the user sets aside.
func TestPictureLeftOutIsToldOf(t *testing.T) {
	have := map[string]bool{"视频1": true, "图片1": true, "图片2": true}
	reply := func(asked, notes string) string {
		body := map[string]any{"kind": "video", "editVideo": "@视频1", "prompt": shortPlan, "editNotes": notes, "faceReplacement": faceReplacement{VideoMode: "motion", Faces: []faceReference{{"女主", "@图片1"}}}}
		return AgentMemory{Pictures: []string{"图片1", "图片2"}}.PrepareVideoPlan("好的\n```plan\n"+string(Data(body))+"\n```", asked+editMark, have)
	}
	for asked, told := range map[string]bool{"女主换成图片1，抱着这只猫": true, "女主换成图片1，猫像图片2那样": true, "女主换成图片1，抱着图片2的猫": false, "女主换成图片1，图片2先不用": false} {
		if got := reply(asked, "抱着猫"); strings.Contains(got, "你这次附带的图片2没有写进方案") != told || !strings.Contains(got, "```plan") {
			t.Errorf("%s: told %v\n%s", asked, told, got)
		}
	}
}

// "换成这个人" is on the one picture of the message: a plan with another photo
// is put right, one with the photo it names against it is asked about.
func TestPersonPointedAtIsTheOneInThePlan(t *testing.T) {
	have := map[string]bool{"视频1": true, "图片1": true, "图片2": true}
	for asked, right := range map[string]string{
		"女主换成这张照片": "图片2", "把她换成我": "图片2", "换成这个人": "图片2", "换成这张图里的人": "图片2", "人物换成照片里的人": "图片2",
		"换成图片1的人": "图片1", "背景要换，换成这张图的": "图片1", "女主换成我，背景换成这张图的": "图片1", "橘猫换成这张图里的": "图片1",
	} {
		for _, bound := range []string{"图片1", "图片2"} {
			body := map[string]any{"kind": "video", "editVideo": "@视频1", "prompt": shortPlan, "faceReplacement": faceReplacement{VideoMode: "motion", Faces: []faceReference{{"女主", "@" + bound}}}}
			got := AgentMemory{Pictures: []string{"图片2"}}.PrepareVideoPlan("```plan\n"+string(Data(body))+"\n```", asked+editMark, have)
			if refused := !strings.Contains(got, "```plan"); refused != (asked == "换成图片1的人" && bound == "图片2") {
				t.Errorf("%s, with %s: refused %v\n%s", asked, bound, refused, got)
			}
			if right == "图片2" && (!strings.Contains(got, "女主主体替换为@图片2中的人物") || strings.Contains(got, "@图片1")) {
				t.Errorf("%s, with %s:\n%s", asked, bound, got)
			}
		}
	}
}
