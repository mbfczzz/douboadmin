package core

import "testing"

func TestPlanMentionsOfTheProjectsMaterialsGetTheirAt(t *testing.T) {
	have := map[string]bool{"图片1": true, "图片2": true, "图片12": true, "视频1": true}
	plan := func(prompt string) string {
		return "我会保留图片1中人物的面部特征。\n```plan\n{\"kind\":\"image\",\"prompt\":\"" + prompt + "\",\"shots\":[{\"asset\":\"图片1\"}]}\n```"
	}
	for in, want := range map[string]string{
		"以图片1中的人物为原型":            "以@图片1中的人物为原型",
		"背景参考@图片2，动作参考视频 1":      "背景参考@图片2，动作参考@视频1",
		"人物用@ 图片１，背景用图片二的街景":     "人物用@图片1，背景用@图片2的街景",
		"＠图片１２，＠@图片2":            "@图片12，@图片2",
		"图片十二中的商品":               "@图片12中的商品",
		"图片3 和图片13 不是本项目素材":      "图片3 和图片13 不是本项目素材",
		"做视频一定要稳，生成图片一张":         "做视频一定要稳，生成图片一张",
		"生成图片2张，每段视频1 条":         "生成图片2张，每段视频1 条",
		"用@图片2 张贴在墙上":            "用@图片2 张贴在墙上",
		"图片10 不是图片1，图片12 才是第十二张": "图片10 不是@图片1，@图片12 才是第十二张",
	} {
		got, wantPlan := MarkMaterials(plan(in), have), plan(want)
		wantPlan = wantPlan[:len(wantPlan)-len("图片1\"}]}\n```")] + "@图片1\"}]}\n```" // shots name it too
		if got != wantPlan {
			t.Errorf("%s\n got %s\nwant %s", in, got, wantPlan)
		}
	}
	// A code block that is not a plan, and a project without materials, stay.
	other := "```python\nprint('图片1')\n```"
	if MarkMaterials(other, have) != other || MarkMaterials(plan("图片1"), nil) != plan("图片1") {
		t.Fatal("changed what is not a plan")
	}
}

// What a film is to be like is the name of no material, though one has that
// number.
func TestASizeOrALengthIsNoName(t *testing.T) {
	have := map[string]bool{"图片1": true, "视频1": true, "视频3": true, "视频9": true, "视频16": true}
	for in, want := range map[string]string{
		"15秒视频 16:9横屏": "", "15秒视频\n16:9横屏": "", "竖屏视频9:16": "", "视频1:1，暖色": "", "视频3-5秒处切近景": "", "视频1.5倍速": "", "全片视频\n1. 老板开门": "",
		"参考视频1的开场，视频16:9": "参考@视频1的开场，视频16:9", "图片1：1号位的老板": "@图片1：1号位的老板", "视频3：老板开门": "@视频3：老板开门",
	} {
		if want == "" {
			want = in
		}
		plan := func(prompt string) string {
			return "```plan\n" + string(Data(map[string]string{"prompt": prompt})) + "\n```"
		}
		if got := MarkMaterials(plan(in), have); got != plan(want) {
			t.Errorf("%q: %s", in, got)
		}
	}
}

// "图3" is 图片3 in a plan that calls its pictures so all through, if its rows do.
func TestAShortNameIsWrittenOut(t *testing.T) {
	have := map[string]bool{"图片2": true, "图片3": true, "图片4": true}
	plan := func(prompt, asset string) string {
		return "```plan\n{\"prompt\":\"" + prompt + "\",\"shots\":[{\"asset\":\"" + asset + "\"}]}\n```"
	}
	for _, c := range []struct{ in, asset, want string }{
		{"产品外观与图3、图4一致，主理人从图2站姿开始", "@图片2、@图片3、@图片4", "产品外观与@图片3、@图片4一致，主理人从@图片2站姿开始"},
		{"产品外观与图3一致", "", "产品外观与图3一致"},              // no row has it so
		{"产品外观与图9一致", "@图片9", "产品外观与图9一致"},          // there is none
		{"图3女子以@图片4为准", "@图片3、@图片4", "图3女子以@图片4为准"}, // it knows how to name them
		{"墙上挂着地图3张", "@图片3", "墙上挂着地图3张"},
	} {
		if got := MarkMaterials(plan(c.in, c.asset), have); got != plan(c.want, c.asset) {
			t.Errorf("%s: %s", c.in, got)
		}
	}
}
