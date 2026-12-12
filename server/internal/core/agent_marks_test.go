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
