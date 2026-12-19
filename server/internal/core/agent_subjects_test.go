package core

import (
	"strings"
	"testing"
)

func TestSelectedSubjectsMatchActualPlan(t *testing.T) {
	question := "编辑 @视频2。仅按以下对应关系替换，全片每次出镜都生效。\n" +
		"替换人物【女主人】（仅用于定位：短发，0–10秒），换成 @图片3 中的人物，脸和发型只以该图为准。\n" +
		"替换主体【橘猫】，换成 @图片2 中的主体。\n男顾客保持原样。"
	have := map[string]bool{"图片1": true, "图片2": true, "图片3": true, "视频1": true, "视频2": true}
	valid := "```plan\n" + `{"kind":"video","prompt":"编辑@视频2。橘猫用@图片2，保留运镜。","faceReplacement":{"videoMode":"motion","faces":[{"role":"女主人","image":"@图片3"}]}}` + "\n```"
	run := func(reply string) string { return PrepareAgentVideoPlan(reply, question, have) }
	if got := run(valid); !strings.Contains(got, "女主人必须且只能使用@图片3") || !strings.Contains(got, "橘猫用@图片2") || !strings.Contains(got, "男顾客保持原样") || !strings.Contains(got, PersonTimeline) || strings.Contains(got, "@视频2中的原人物") || !strings.Contains(got, `"editVideo":"@视频2"`) {
		t.Fatal(got)
	}
	for _, change := range [][2]string{
		{"橘猫用@图片2", "女主人换成@图片2。橘猫用@图片2"},
		{"橘猫用@图片2", "橘猫用@图片2。再把男顾客替换为@图片1"},
		{"@图片3", "@图片1"}, {"女主人", "男顾客"}, {"@图片2", "@图片3"}, {"@视频2", "@视频1"},
		{`"video"`, `"image"`}, {`"@图片3"}`, `"@图片3"},{"role":"男顾客","image":"@图片1"}`},
	} {
		if got := run(strings.Replace(valid, change[0], change[1], 1)); strings.Contains(got, "```plan") {
			t.Fatalf("%v: %s", change, got)
		}
	}
}

func TestTwoProductReferencesCannotBeSwapped(t *testing.T) {
	q := "编辑 @视频1。仅按以下对应关系替换，全片每次出镜都生效。\n替换商品【杯子】，换成 @图片1 中的商品。\n替换商品【手表】，换成 @图片2 中的商品。"
	have := map[string]bool{"视频1": true, "图片1": true, "图片2": true}
	reply := "```plan\n" + `{"kind":"video","prompt":"编辑@视频1。杯子用@图片2。手表用@图片1。"}` + "\n```"
	if got := PrepareAgentVideoPlan(reply, q, have); strings.Contains(got, "```plan") {
		t.Fatal(got)
	}
	good := strings.Replace(reply, "杯子用@图片2。手表用@图片1", "杯子用@图片1，手表用@图片2", 1)
	if got := PrepareAgentVideoPlan(good, q, have); !strings.Contains(got, "```plan") {
		t.Fatal(got)
	}
}
