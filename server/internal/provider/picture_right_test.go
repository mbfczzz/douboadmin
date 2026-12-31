package provider

import (
	"doubo/server/internal/core"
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

// A swap bound to a product's picture goes to the one photo of a person there
// is, the bound face with it: the user said whom to put in, not which file.
func TestASwapBoundToAProductGoesToThePersonsPhoto(t *testing.T) {
	seen := seenAs("商品图：一盒橙色魔芋条", "场景图：海边木栈道", "人物照：年轻女性，黑长直发")
	got := rightPictures(swapOn("视频1", "图片1"), "换视频中的脸", seen, nil)
	if pictureMisuse(got, "换视频中的脸", seen) != "" || !strings.Contains(got, `"image":"@图片3"`) || !strings.Contains(got, "换成@图片3中的人物") || strings.Contains(got, "图片1") {
		t.Error(got)
	}
	// Two people to choose from: it is asked, as before.
	two := seenAs("商品图：一盒橙色魔芋条", "人物照：年轻女性", "人物照：中年男士")
	if got := rightPictures(swapOn("视频1", "图片1"), "换视频中的脸", two, nil); got != swapOn("视频1", "图片1") || pictureMisuse(got, "换视频中的脸", two) == "" {
		t.Error(got)
	}
}

// What a picture was used for in the plan the user was last shown is no news
// in the next version of it: only a use that is new is asked about.
func TestAPictureUseAlreadyShownIsNotAskedAboutAgain(t *testing.T) {
	seen := seenAs("商品图：一盒橙色魔芋条", "人物照：年轻女性")
	shown := "上一版。\n" + memoryPlan("@图片1中的女生拿起魔芋条，对着镜头介绍。")
	again := "台词改好了。\n" + memoryPlan("@图片1中的女生拿起魔芋条，笑着说：“一口就停不下来。”")
	if pictureMisuse(again, "口播不行没有钩子", seen) == "" {
		t.Fatal("it is one to ask about, seen for the first time")
	}
	if issue := pictureMisuse(again, "口播不行没有钩子", seen, shown); issue != "" {
		t.Error(issue)
	}
	if got := rightPictures(again, "口播不行没有钩子", seen, nil, shown); got != again {
		t.Error("left as the user had it:", got)
	}
	other := "换了个开头。\n" + memoryPlan("@图片1中的女生拿起魔芋条，商品外观以@图片2为准。")
	if issue := pictureMisuse(other, "口播不行没有钩子", seen, shown); !strings.Contains(issue, "@图片2 是一张人物照片") {
		t.Error("a new one is asked about:", issue)
	}
	if issue := pictureMisuse(again, "口播不行没有钩子", seen, "", "上一版没有方案。"); issue == "" {
		t.Error("nothing was shown before")
	}
}

// Somebody with a name, or the one who leads the film, is a person as well: four
// users were asked for "凯拉的图片" when the photo was hers.
func TestANameIsNoProduct(t *testing.T) {
	seen := map[string]pictureNote{"图片1": {Status: "done", Kind: "人物照", Note: "年轻女性，金色长发，运动套装"}}
	plan := func(text string) string {
		return "```plan\n" + string(core.Data(map[string]string{"kind": "video", "prompt": text})) + "\n```"
	}
	for text, asked := range map[string]bool{
		"凯拉外观以@图片1为准。凯拉走进更衣室，抬头看向镜子。": false, "主播造型以@图片1为准，口播。": false, "主体外观以@图片1为准。": false, "凯拉：十八岁，凯拉造型以@图片1为准。": false,
		"香薰蜡烛外观以@图片1为准，蜡烛立在桌上。": true, "奶茶外观以@图片1为准，奶茶放在吧台。": true, "小猫外观以@图片1为准，小猫跑过来。": true,
	} {
		if got := pictureMisuse(plan(text), "做一条短片", seen); (got != "") != asked {
			t.Errorf("%s: %q", text, got)
		}
	}
}
