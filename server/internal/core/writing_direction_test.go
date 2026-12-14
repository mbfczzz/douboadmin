package core

import (
	"strings"
	"testing"
)

func TestWritingDirection(t *testing.T) {
	for _, tc := range []struct{ purpose, text, want, avoid string }{
		{"prompt-optimize", "香水一镜到底示例\n类型：视频，时长 10 秒。\n原提示词：\n参考@图片2的猫做干猫粮广告", "两到三镜", "全程一个连续镜头"},
		{"prompt-optimize", "类型示范\n类型：图片。\n原提示词：\n猫粮广告视频的商品主图", "接触阴影", "产品定格"},
		{"prompt-optimize", "说明\n类型：视频，时长 5 秒。\n原提示词：\n根据商品海报拍饮料广告片", "短广告", "静态图片"},
		{"prompt-optimize", "说明\n类型：图片。\n原提示词：\n给人像换穿裙子", "衣摆的位置", "不写切镜"},
		{"script-shop", "剧情带货\n用户的想法：民宿探店", "门框和窗景", "剧情转折"},
		{"script-ad", "用户的想法：一个人演", "剧情转折", "产品定格"},
		{"script-remake", "猫粮广告", "原片时序", "产品定格"},
		{"script-remake", "把女主换成@图片1", "参考@视频1", "编辑原视频"},
		{"script-remake", "把商品换成@图片1", "完整分镜", "编辑@视频1"},
		{"extract-image", "广告图", "忠实转写", "优化"},
		{"extract-video", "广告片", "忠实转写", "产品定格"},
	} {
		in := JobInput{Kind: "chat", Purpose: tc.purpose, Prompt: tc.text + "客户编号A456"}
		got := WritingDirection(in)
		if !strings.Contains(got, tc.want) || strings.Contains(got, tc.avoid) || strings.Contains(got, "A456") {
			t.Errorf("%s %q: %s", tc.purpose, tc.text, got)
		}
		in.SessionID = "p"
		if WritingDirection(in) != "" {
			t.Fatal("project must use its own skill")
		}
	}
	for _, in := range []JobInput{{Kind: "chat", Purpose: "other"}, {Kind: "video", Purpose: "script-ad"}} {
		if WritingDirection(in) != "" {
			t.Fatal(in)
		}
	}
}
