package core

import (
	"slices"
	"strings"
	"testing"
)

// The 创作 page takes "@视频1" out of the prompt with the video. When the user
// adds one again, our lines get the name back, letter for letter, whatever
// form a model's limit left of them.
func TestTheSourceIsNamedAgainAfterItWasSwappedForAnother(t *testing.T) {
	forms := map[string]bool{}
	for _, reference := range []bool{true, false} {
		for _, people := range [][]string{{"黑衣长发女生"}, {"女主", "男主"}} {
			for _, limit := range []int{0, 700, 480, 400, 330, 300, 260, 230, 200, 180, 160} {
				e := EditInstructions{Source: "视频1", Notes: []string{"背景换成海边"}}
				for i, p := range people {
					e.AddPerson(p, []string{"图片1", "图片2"}[i])
				}
				text, err := e.PersonPrompt(reference, limit)
				if err != nil {
					continue // the limit is too short for this cast
				}
				forms[text] = true
				lost := strings.ReplaceAll(text, "@视频1", "")
				if got := NameFiles(lost, 1, len(people)); got != text {
					t.Errorf("reference %v, limit %d:\n%s\nwant\n%s", reference, limit, got, text)
				}
				if got := NameFiles(text, 1, len(people)); got != text {
					t.Errorf("a prompt with all its names was changed:\n%s", got)
				}
				if who, video := SwappedOut(text); video != 1 || !slices.Equal(who, people) {
					t.Errorf("%v %d in\n%s", who, video, text)
				}
				if _, video := SwappedOut(lost); video != 0 {
					t.Error("a row that names no video has no source")
				}
			}
		}
	}
	if len(forms) < 12 {
		t.Fatal("too few forms of the template were tried:", len(forms))
	}
}

func TestNamesAreOnlyPutWhereOneFileIsMeant(t *testing.T) {
	row := "参考@视频1的镜头顺序、运镜、构图与节奏复刻成片。\n【主体】将@视频1中的女主主体替换为@图片1中的人物。" + FaceReplacementPriority + "\n【修改】服装用@图片2。"
	photo := strings.Replace(row, "@图片1中的人物", "中的人物", 1)
	for name, c := range map[string]struct {
		prompt         string
		videos, images int
		want           string
	}{
		"the photo was changed, the dress has the other": {photo, 1, 2, row},
		"it can be either of two photos":                 {strings.Replace(photo, "@图片2", "", 1), 1, 2, strings.Replace(photo, "@图片2", "", 1)},
		"the only photo":                                 {strings.Replace(photo, "@图片2", "", 1), 1, 1, strings.Replace(row, "@图片2", "", 1)},
		"the second of two videos":                       {strings.ReplaceAll(row, "@视频1", "") + "动作参考@视频1。", 2, 2, strings.ReplaceAll(row, "@视频1", "@视频2") + "动作参考@视频1。"},
		"no video at all":                                {strings.ReplaceAll(row, "@视频1", ""), 0, 2, strings.ReplaceAll(row, "@视频1", "")},
		"an earlier template": {"编辑，保留原片的镜头顺序、运镜、构图与节奏。\n【主体替换·最高优先级】将中的女主替换为@图片1中的人物。" + FaceReplacementPriority, 1, 1,
			"编辑@视频1，保留原片的镜头顺序、运镜、构图与节奏。\n【主体替换·最高优先级】将@视频1中的女主替换为@图片1中的人物。" + FaceReplacementPriority},
		"the user's own words": {"参考的那种感觉拍一条，把杯中的茶换成咖啡，画面中的人物微笑", 1, 1, "参考的那种感觉拍一条，把杯中的茶换成咖啡，画面中的人物微笑"},
	} {
		if got := NameFiles(c.prompt, c.videos, c.images); got != c.want {
			t.Errorf("%s:\n%s\nwant\n%s", name, got, c.want)
		}
	}
	for _, none := range []string{"把@视频1里的人换成@图片1", "参考@视频1的镜头。@视频1中的人物不变", ""} {
		if who, video := SwappedOut(none); video != 0 || who != nil {
			t.Error(none, who, video)
		}
	}
}
