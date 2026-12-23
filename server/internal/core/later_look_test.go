package core

import (
	"strings"
	"testing"
)

// A look of the user's own on one turn, the photo's on the next: that ends
// what it is on, whoever else and whatever else was asked for, also when the
// model lists the earlier wishes again.
// Each row: 第一轮 / 第二轮 / 提示词里的要求.
func TestPhotosLookEndsAnEarlierOne(t *testing.T) {
	her, him := faceReference{"女主", "@图片1"}, faceReference{"男主", "@图片2"}
	for _, tc := range []struct {
		swap string
		cast []faceReference
		rows string
	}{
		{"女主换成@图片1，", []faceReference{her}, `
衣服换成红色连衣裙 / 衣服跟图片一样 /
衣服换成红色连衣裙 / 还是穿照片里那套 /
衣服换成红色连衣裙，戴墨镜 / 穿着按图片来 / 戴墨镜
衣服换成红色连衣裙，发型改成短发 / 衣服按图片 / 发型改成短发
衣服换成红色连衣裙，发型改成短发 / 发型按图片 / 衣服换成红色连衣裙
衣服换成红色连衣裙，发型改成短发 / 发型和衣服都按图片 /
衣服上的logo去掉，衣服换成蓝色 / 衣服跟图片一样 / 衣服上的logo去掉
背景换成海边，衣服换成蓝色 / 衣服跟图片一样 / 背景换成海边
店员换上工作服，衣服换成蓝色 / 衣服跟图片一样 / 店员换上工作服
外套不变 / 衣服跟图片一样 /
外套不变 / 衣服也换 /
外套不变，衣服换掉 / 背景换成海边 / 外套不变|背景换成海边
衣服换成红色连衣裙 / 衣服也换 / 衣服换成红色连衣裙
发型改成短发 / 发型也换 / 发型改成短发`},
		{"女主换成@图片1，男主换成@图片2，", []faceReference{her, him}, `
女主衣服换成红色连衣裙，男主换上西装 / 女主的衣服跟图片一样 / 男主换上西装
女主衣服换成红色连衣裙，男主换上西装 / 衣服都跟图片一样 /
女主发型改成短发，男主换上西装 / 女主发型按图片1 / 男主换上西装`},
	} {
		for _, row := range strings.Split(strings.TrimSpace(tc.rows), "\n") {
			part := strings.Split(row+" ", " / ")
			for _, noted := range []string{"", part[1], part[0] + "，" + part[1]} {
				for _, copied := range []bool{true, false} {
					m := AgentMemory{}
					draft, _ := turnPlan(t, &m, tc.swap+part[0]+editMark, shortPlan, part[0], tc.cast...)
					plan := shortPlan
					if copied {
						plan = draft
					}
					prompt, edit := turnPlan(t, &m, part[1]+editMark, plan, noted, tc.cast...)
					for _, text := range []string{prompt, edit} {
						got, kept := strings.Join(asksFor(text), "|"), keptIn(text, tc.cast)
						if got != strings.TrimSpace(part[2]) || kept != strings.Join([]string{"女主", "男主"}[:len(tc.cast)], "|") {
							t.Errorf("%s, then %s (copied %v, noted %q)\n got %q, kept %s\nwant %q", part[0], part[1], copied, noted, got, kept, part[2])
						}
					}
				}
			}
		}
	}
}

// The photo lends its background, and the clothes that stay are of someone
// who is not replaced.
func TestAnothersClothesBesideThePhotosBackground(t *testing.T) {
	boss := faceReference{"老板娘", "@图片1"}
	prompt, edit := turnPlan(t, &AgentMemory{}, "把老板娘换成@图片1，背景也用@图片1的。店员的衣服不变"+editMark, shortPlan, "", boss)
	for _, text := range []string{prompt, edit} {
		if got, kept := strings.Join(asksFor(text), "|"), keptIn(text, []faceReference{boss}); got != "店员的衣服不变|背景也用@图片1的" || kept != "老板娘" {
			t.Errorf("%q, kept %s\n%s", got, kept, text)
		}
	}
}
