package core

import (
	"slices"
	"strings"
	"testing"
)

// What a first turn keeps of the original's look holds on the next one, but
// where that asks for another; for two people, only for whom it means.
// Each row: 第一轮 / 第二轮 / 保留原片的 / 提示词里的要求.
func TestKeptLookUntilAnotherIsAsked(t *testing.T) {
	const pair = "女主换成@图片1，男主换成@图片2，"
	her, him := faceReference{"女主", "@图片1"}, faceReference{"男主", "@图片2"}
	for _, tc := range []struct {
		first string
		cast  []faceReference
		rows  string
	}{
		{"女主换成@图片1，", []faceReference{her}, `
衣服不变 / 换上白色婚纱 / 女主 / 换上白色婚纱
衣服不变 / 衣服很好，背景换成海边 / 女主服装 / 背景换成海边
衣服不变 / 鞋子换成运动鞋 / 女主服装 / 鞋子换成运动鞋
衣服不变 / 上衣换成白衬衫 / 女主服装 / 上衣换成白衬衫
衣服不变 / 衣服换成蓝色 / 女主服装 / 衣服换成蓝色
衣服不变 / 衣服也换 / 女主 /
衣服不变 / 穿图片里的衣服 / 女主 /
衣服不变 / 全部都换 / 女主 /
衣服不变 / 都换掉 / 女主 /
衣服不变 / 衣服还是换吧 / 女主 /
戴墨镜 / 用她原来的衣服 / 女主服装 / 戴墨镜
衣服换成红色 / 还是原来的衣服好看 / 女主 /
衣服换成红色 / 衣服用原片的 / 女主服装 /
头发染成红色 / 保留原来的头发 / 女主发型 /
发型不变 / 头发染成红色 / 女主发型 / 头发染成红色
发型不变 / 头发长一点 / 女主发型 / 头发长一点
发型不变 / 换成短发 / 女主 / 换成短发
发型不变 / 发型也换 / 女主 /
身材不变 / 身材瘦一点 / 女主身形 / 身材瘦一点
身材不变，换上西装 / 背景换成海边 / 女主身形 / 换上西装|背景换成海边
只换脸 / 换上白色婚纱 / 女主发型、身形 / 换上白色婚纱
只换脸 / 戴墨镜 / 女主发型、身形、服装 / 戴墨镜
只换脸 / 整个人都换 / 女主 /
只换脸 / 统统换掉 / 女主 /
裙子别换 / 衣服换成蓝色 / 女主服装 / 衣服换成蓝色
裙子别换 / 换上西装 / 女主 / 换上西装`},
		{pair, []faceReference{her, him}, `
女主衣服不变 / 戴墨镜 / 女主服装|男主 / 戴墨镜
女主衣服不变 / 女主换上白色婚纱 / 女主|男主 / 女主换上白色婚纱
女主衣服不变 / 男主换上西装 / 女主服装|男主 / 男主换上西装
女主衣服不变 / 男主衣服也不变 / 女主服装|男主服装 /
女主衣服不变 / 女主衣服也换 / 女主|男主 /
女主衣服不变 / 衣服也换 / 女主|男主 /
女主衣服不变 / 发型都不变 / 女主发型、服装|男主发型 /
衣服都不变 / 背景换成海边 / 女主服装|男主服装 / 背景换成海边
衣服都不变 / 全部都换 / 女主|男主 /
衣服都不变 / 都换掉 / 女主服装|男主服装 /
女主衣服换成红色 / 男主用原来的衣服 / 女主|男主服装 / 女主衣服换成红色
女主衣服换成红色 / 女主还是原来的衣服好看 / 女主|男主 /
衣服都不变 / 女主换上白色婚纱 / 女主|男主服装 / 女主换上白色婚纱
衣服都不变 / 换上白色婚纱 / 女主|男主 / 换上白色婚纱
衣服都不变 / 男主发型也不变 / 女主服装|男主发型、服装 /
衣服都不变 / 女主整个人都换 / 女主|男主服装 /
衣服都不变 / 女主走慢一点 / 女主服装|男主服装 / 女主走慢一点
女主只换脸 / 女主头发染成红色 / 女主发型、身形、服装|男主 / 女主头发染成红色
女主只换脸 / 女主走慢一点 / 女主发型、身形、服装|男主 / 女主走慢一点
女主只换脸 / 整个人都换 / 女主|男主 /
女主只换脸，店员保持原样 / 男主只换脸 / 女主发型、身形、服装|男主发型、身形、服装 / 店员保持原样`},
	} {
		for _, row := range strings.Split(strings.TrimSpace(tc.rows), "\n") {
			part := strings.Split(row+" ", " / ")
			want := strings.FieldsFunc(strings.TrimSpace(part[3]), func(r rune) bool { return r == '|' })
			slices.Sort(want)
			for _, copied := range []bool{true, false} {
				m := AgentMemory{}
				draft, _ := turnPlan(t, &m, tc.first+part[0]+editMark, shortPlan, "", tc.cast...)
				plan := shortPlan
				if copied {
					plan = draft
				}
				prompt, edit := turnPlan(t, &m, part[1]+editMark, plan, "", tc.cast...)
				for _, text := range []string{prompt, edit} {
					if got, kept := asksFor(text), keptIn(text, tc.cast); !slices.Equal(got, want) || kept != part[2] {
						t.Errorf("%s, then %s (copied %v)\n got %q, kept %s\nwant %q, kept %s", part[0], part[1], copied, got, kept, want, part[2])
					}
				}
			}
		}
	}
}

// Another photo for one of them, or one more person, leaves the other's as
// it was. An outfit the user names is never said to be the photo's.
func TestKeptLookOfTheOtherPerson(t *testing.T) {
	her, him := faceReference{"女主", "@图片1"}, faceReference{"男主", "@图片2"}
	for _, tc := range []struct {
		first, next, kept string
		before, after     []faceReference
	}{
		{"女主换成@图片1，男主换成@图片2，衣服都不变", "男主换成@图片3", "女主服装|男主", []faceReference{her, him}, []faceReference{her, {"男主", "@图片3"}}},
		{"女主换成@图片1，衣服不变", "男主也换成@图片2", "女主服装|男主", []faceReference{her}, []faceReference{her, him}},
		{"女主换成@图片1，只换脸", "女主换成@图片3", "女主", []faceReference{her}, []faceReference{{"女主", "@图片3"}}},
	} {
		for _, copied := range []bool{true, false} {
			m := AgentMemory{}
			draft, _ := turnPlan(t, &m, tc.first+editMark, shortPlan, "", tc.before...)
			plan := shortPlan
			if copied {
				plan = draft
			}
			prompt, edit := turnPlan(t, &m, tc.next+editMark, plan, "", tc.after...)
			for _, text := range []string{prompt, edit} {
				if kept := keptIn(text, tc.after); kept != tc.kept {
					t.Errorf("%s, then %s (copied %v): kept %s, want %s\n%s", tc.first, tc.next, copied, kept, tc.kept, text)
				}
			}
		}
	}
	for _, first := range []string{"只换脸，穿红色连衣裙", "身材不变，换上西装"} {
		prompt, edit := turnPlan(t, &AgentMemory{}, "女主换成@图片1，"+first+editMark, shortPlan, "", her)
		if strings.Contains(prompt+edit, "服装以对应人物图为准") {
			t.Errorf("%s: the photo's outfit beside another\n%s", first, edit)
		}
	}
}
