package core

import (
	"strings"
	"testing"
)

// "换身衣服" of someone in the photo's clothes is on other ones, and ends an
// outfit asked for before.
func TestAnotherLookThanTheLast(t *testing.T) {
	wishTurns(t, `
女主1|背景换成海边|给她换身衣服|背景换成海边，女主的衣服换成别的
女主1|背景换成海边|换套衣服|背景换成海边，衣服换成别的
女主1|背景换成海边|衣服换一件|背景换成海边，衣服换成别的
女主1|背景换成海边|不要这身衣服|背景换成海边，衣服换成别的
女主1|背景换成海边|衣服不好看，换一套|背景换成海边，衣服换成别的
女主1|背景换成海边|换个发型|背景换成海边，发型换成别的
女主1|背景换成海边|换个造型吧|背景换成海边，发型和衣服换成别的
女主1|背景换成海边|衣服换成别的|背景换成海边，衣服换成别的
女主1|穿红色连衣裙，戴墨镜|换身衣服|戴墨镜
女主1|头发染成金色，发型改成短发|换个发型|头发染成金色
女主1 男主2|背景换成海边|女主换身衣服|背景换成海边，女主的衣服换成别的
女主1 男主2|背景换成海边|两个人都换身衣服|背景换成海边，两个人的衣服换成别的
女主1 男主2|女主戴墨镜，男主穿黑色西装|男主换身衣服|女主戴墨镜
女主1|背景换成海边|中途换身衣服|背景换成海边，中途换身衣服
女主1|转身的时候换套衣服，戴墨镜|最后衣服别变|转身的时候换套衣服，戴墨镜`)
}

// It is the swap itself in the first request, and of clothes that stayed the
// original's so far. The model may know which others.
func TestClothesOfTheSwap(t *testing.T) {
	her := faceReference{"女主", "@图片1"}
	for _, tc := range [][3]string{
		{"女主换成@图片1，换身衣服", "", ""}, {"女主换成@图片1，衣服不变", "换身衣服", ""}, {"女主换成@图片1，只换脸", "换套衣服", ""},
		{"女主换成@图片1", "换身衣服", "换成白色连衣裙"}, {"女主换成@图片1", "衣服也换", ""},
	} {
		m := seenPeople()
		ref, edit := turnPlan(t, &m, tc[0]+editMark, shortPlan, "", her)
		if tc[1] != "" {
			ref, edit = turnPlan(t, &m, tc[1]+editMark, shortPlan, tc[2], her)
		}
		for _, text := range []string{ref, edit} {
			if wishes(text) != tc[2] || strings.Contains(text, "整套穿着和配饰全部换成") != (tc[2] == "") {
				t.Errorf("%q\n%s", tc, text)
			}
		}
	}
}
