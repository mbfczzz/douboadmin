package core

import "testing"

// A picture that gives somebody's looks gives the clothes as well: that is no
// other use of it.
func TestAPersonsPictureMayDressThemToo(t *testing.T) {
	const looks = "角色设定：三花猫女生，外形、毛色、发型与整套服装使用@图片1；橘猫男生，外形与整套服装使用@图片2。\n镜头1：@图片1的三花猫女生坐在副驾驶。"
	plan := func(prompt string) facePlan { return facePlan{Kind: "video", Prompt: prompt} }
	if got := checkBindings("人物形象用图片1图片2的", plan(looks), ""); got != "" {
		t.Error(got)
	}
	if got := checkBindings(AsGiven("人物形象用图片1图片2的"), plan(looks), ""); got != "" {
		t.Error(got)
	}
	if got := checkBindings("女主用@图片1", plan("服装参考@图片1，女主坐在窗边。"), ""); got == "" {
		t.Error("her picture is only a garment there")
	}
}

// One of several pictures for the same thing that a plan leaves out costs nobody
// the card: it is told of beside it.
func TestOneOfAListMayBeLeftOut(t *testing.T) {
	const prompt = "男主的长相以@图片1为准。\n镜头1：他坐在夜市里唱歌。"
	for q, asked := range map[string]bool{"图片1和2做人物形象，按视频1的音乐来唱": false, "用@图片1和@图片2做主角": false, "用@图片2做主角": true, "用@图片1做主角，用@图片3做背景": true,
		"用@图片1和@图片2做视频": true, "用@图片1、@图片2、@图片3、@图片4做一条广告": true} {
		if got := checkBindings(AsGiven(q), facePlan{Kind: "video", Prompt: prompt}, ""); (got != "") != asked {
			t.Errorf("%s: %q", q, got)
		}
	}
}

func TestOneOfManyMayBeLeftOut(t *testing.T) {
	const prompt = "镜头1：@图片1的门头。镜头2：@图片2的大堂。镜头3：@图片3的包间。镜头4：@图片4的后厨。"
	if got := checkBindings("用@图片1、@图片2、@图片3、@图片4、@图片5做一条探店", facePlan{Kind: "video", Prompt: prompt}, ""); got != "" {
		t.Error(got)
	}
}
