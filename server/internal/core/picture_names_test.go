package core

import (
	"fmt"
	"testing"
)

// A picture spoken of in any way gets its label in the project; what only
// sounds like one, or may be another, stays as it was typed.
func TestLabelledPictures(t *testing.T) {
	one, two, none := AgentMemory{Pictures: []string{"图片3"}}, AgentMemory{Pictures: []string{"图片2", "图片4"}}, AgentMemory{}
	for _, tc := range []struct {
		m          AgentMemory
		text, want string
	}{
		// by its number, whatever the message carries
		{none, "女主换成图二，背景用照片３，配乐用音频一", "女主换成@图片2，背景用@图片3，配乐用@音频1"},
		{none, "女主换成 图片 1 这张图 衣服不变", "女主换成 @图片1 衣服不变"},
		{two, "女主换成图片1，穿图片12的衣服", "女主换成@图片1，穿@图片12的衣服"},
		{none, "女主换成＠图片1", "女主换成@图片1"},
		{none, "用我发的图一图二图三，图四没有", "用我发的@图片1@图片2@图片3，@图片4没有"},
		// by its place among those attached, or in the project
		{two, "女主用第一张，背景用第二张图的", "女主用@图片2，背景用@图片4的"},
		{none, "女主用第一张图，背景用第２张照片", "女主用@图片1，背景用@图片2"},
		{two, "背景用第三张", "背景用第三张"},
		// by pointing at the only one
		{one, "衣服换成这张图的，背景用照片里的", "衣服换成@图片3的，背景用@图片3里的"},
		{one, "女主换成我发的照片里的人", "女主换成@图片3里的人"},
		{one, "背景换成这个，桌上放这个产品", "背景换成@图片3，桌上放@图片3里的产品"},
		{one, "给女主穿这件衣服，戴这副墨镜，加上这个", "给女主穿@图片3里的衣服，戴@图片3里的墨镜，加上@图片3"},
		{one, "把这个产品放桌上，这条裙子给她穿", "把@图片3里的产品放桌上，@图片3里的裙子给她穿"},
		{two, "衣服换成这张图的，把这个产品放桌上", "衣服换成这张图的，把这个产品放桌上"},
		// something else
		{one, "衣服用另一张照片的，背景用刚才那张图的", "衣服用另一张照片的，背景用刚才那张图的"},
		{one, "这件衣服换个颜色，这个包不要了，这个产品放哪里好", "这件衣服换个颜色，这个包不要了，这个产品放哪里好"},
		{one, "女主换成这个，声音换成这个", "女主换成这个，声音换成这个"},
		{none, "上传了图片2张，看地图2，截图1分钟，第一张桌子，图一样的衣服", "上传了图片2张，看地图2，截图1分钟，第一张桌子，图一样的衣服"},
		{one, "背景图换成海边，加上图案，图片清晰一点", "背景图换成海边，加上图案，图片清晰一点"},
		{one, "女主说：“看图二，这张图里有你”，招牌写“第一张”", "女主说：“看图二，这张图里有你”，招牌写“第一张”"},
	} {
		if got := tc.m.labelled(tc.text); got != tc.want {
			t.Errorf("%s (%v)\n got %s\nwant %s", tc.text, tc.m.Pictures, got, tc.want)
		} else if again := tc.m.labelled(got); again != got {
			t.Errorf("%s: a second reading gives %s", got, again)
		}
	}
	names := map[string]string{"a": "图片7", "b": "视频1", "c": "图片2", "d": "音频1"}
	if got := TurnFiles(JobInput{Assets: []string{"a", "b", "c", "d", "gone"}}, names, "图片"); len(got) != 2 || got[0] != "图片7" || got[1] != "图片2" {
		t.Error(got)
	}
}

// Which pictures a message says it means, and which of them by their place.
func TestPicturesCalled(t *testing.T) {
	for q, want := range map[string]string{
		"用我发的图1": "[图片1] []", "图一图二图三都用": "[图片1 图片2 图片3] []", "图5图6的为长直发": "[图片5 图片6] []", "第二张照片里的人是我": "[图片2] [2]", "第2张不要了": "[图片2] [2]",
		"我刚发的图你没看吧": "[] []", "图一样的风格": "[] []", "第一张桌子": "[] []", "截图2": "[] []", "图片2张": "[] []", "最后一张图": "[] []", "招牌写“图1”": "[] []",
	} {
		names, places := PicturesCalled(q)
		if got := fmt.Sprint(names, " ", places); got != want {
			t.Errorf("%s: %s", q, got)
		}
	}
}
