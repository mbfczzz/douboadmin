package provider

import (
	"strings"
	"testing"
)

func seenAs(kinds ...string) map[string]pictureNote {
	seen := map[string]pictureNote{}
	for i, note := range kinds {
		kind, what, _ := strings.Cut(note, "：")
		seen["图片"+string(rune('1'+i))] = pictureNote{Kind: kind, Status: "done", Note: what}
	}
	return seen
}

// Pictures taken for each other are put where they belong, by what they show;
// where that is not certain the user is asked, as before.
func TestMixedUpPicturesArePutRight(t *testing.T) {
	for _, tc := range []struct {
		name, plan, asked, want string
		seen                    map[string]pictureNote
		sent                    []string
	}{
		{"for each other", "女主以@图片1为准，桌上摆着@图片2中的商品。", "根据我的照片加上产品图片做一个剧情", "女主以@图片2为准，桌上摆着@图片1中的商品。",
			seenAs("商品图：紫红色遮白笔", "人物照：银灰色齐肩发，黑色高领"), nil},
		{"the person's own photo left out", "@图片4中的女生拿起染发棒，商品外观参考@图片2、@图片3、@图片4。", "帮我做一条种草视频", "@图片1中的女生拿起染发棒，商品外观参考@图片2、@图片3、@图片4。",
			seenAs("人物照：银发", "商品图：染发棒", "商品图：梳齿", "商品图：染发棒近景"), []string{"图片1", "图片2", "图片3", "图片4"}},
		{"two photos to choose from", "@图片3中的女生拿起染发棒。", "做一条视频", "",
			seenAs("人物照：银发", "人物照：黑发", "商品图：染发棒"), []string{"图片1", "图片2", "图片3"}},
		{"a photo of an earlier message", "@图片2中的女生拿起染发棒。", "做一条视频", "",
			seenAs("人物照：银发", "商品图：染发棒"), []string{"图片2"}},
		{"nothing else to take", "香薰蜡烛外观以@图片1为准。", "做一条视频", "", seenAs("人物照：年轻，白色毛衣"), nil},
		{"the user said so", "女主以@图片1为准，桌上摆着@图片2中的商品。", "@图片1就是女主，@图片2是商品", "女主以@图片1为准，桌上摆着@图片2中的商品。",
			seenAs("商品图：遮白笔", "人物照：银发"), nil},
	} {
		reply := "这条先看她拿起产品的一刻。\n" + memoryPlan(tc.plan)
		got := rightPictures(reply, tc.asked, tc.seen, tc.sent)
		issue := pictureMisuse(got, tc.asked, tc.seen)
		if tc.want == "" && (got != reply || issue == "") || tc.want != "" && (issue != "" || !strings.Contains(got, `"`+tc.want+`"`)) {
			t.Errorf("%s: %s %s", tc.name, issue, got)
		}
	}
}

// Real questions that had no reason: a name the user gave, two words read as
// one, a product with somebody holding it.
func TestNoQuestionAboutPicturesUsedRight(t *testing.T) {
	for _, tc := range []struct{ plan, asked, note string }{
		{"凯拉的外观以@图片1为准。", "@图片1 凯拉＝《凯拉》图（金发高马尾）", "人物照：金发高马尾，酒红外套"},
		{"保持长相、机位，造型以@图片1为准。", "女主还是要前几版的样子", "人物照：黑发"},
		{"@图片1中的人物拿着洗脸巾介绍。", "图中人物拿着洗脸巾介绍", "商品图：女子手持粉色洗脸巾"},
		{"桌上放着@图片1中的产品。", "拍个广告", "人物照：女子手持白色瓶装乳液"},
	} {
		if issue := pictureMisuse(memoryPlan(tc.plan), tc.asked, seenAs(tc.note)); issue != "" {
			t.Errorf("%s: %s", tc.plan, issue)
		}
	}
}
