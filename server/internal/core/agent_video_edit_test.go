package core

import (
	"strings"
	"testing"
)

func TestAgentRemakeUsesAnEditPrompt(t *testing.T) {
	have := map[string]bool{"视频1": true, "视频2": true, "图片1": true}
	plan := "```plan\n" + `{"kind":"video","prompt":"用@图片1替换餐桌上的杯子，保留原片的人物和台词。"}` + "\n```"
	for _, tc := range []struct {
		question string
		attached []string
		want     string
	}{
		{"复刻@视频2，把桌上的杯子换掉", []string{"视频1"}, "视频2"},
		{"照这个拍一条同款，把杯子换掉", []string{"视频1"}, "视频1"},
	} {
		got := PrepareAgentVideoPlan(plan, tc.question, have, tc.attached...)
		if !strings.Contains(got, `"prompt":"编辑@`+tc.want+`。`) || !strings.Contains(got, `"editVideo":"@`+tc.want+`"`) ||
			!strings.Contains(got, "用@图片1替换餐桌上的杯子，保留原片的人物和台词") {
			t.Fatal(got)
		}
	}
	for _, tc := range []struct{ question, prompt string }{
		{"用参考视频复刻，把杯子换掉", plan},
		{"复刻@视频3，把杯子换掉", plan},
		{"复刻@视频2，把杯子换掉", strings.Replace(plan, "餐桌上的杯子", "@视频1里的杯子", 1)},
	} {
		got := PrepareAgentVideoPlan(tc.prompt, tc.question, have)
		if strings.Contains(got, "```plan") || !strings.Contains(got, "请指定要编辑") {
			t.Fatal(got)
		}
	}
	if got := PrepareAgentVideoPlan(plan, "复刻原片，只用文字分镜", have); got != plan {
		t.Fatal(got)
	}
}

func TestAgentEditSourceSurvivesRevision(t *testing.T) {
	reply := "```plan\n" + `{"kind":"video","editVideo":"@视频2","prompt":"编辑@视频2。杯子改成白色的。"}` + "\n```"
	have := map[string]bool{"视频1": true, "视频2": true}
	got := PrepareAgentVideoPlan(reply, "把杯子改成白色的", have)
	if strings.Count(got, "编辑@视频2") != 1 || !strings.Contains(got, "杯子改成白色的") {
		t.Fatal(got)
	}
	if got := PrepareAgentVideoPlan(reply, "只用分镜，不带原片", have); strings.Contains(got, "```plan") || !strings.Contains(got, "只用文字分镜") {
		t.Fatal(got)
	}
}
