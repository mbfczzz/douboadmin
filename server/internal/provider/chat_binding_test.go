package provider

import (
	"strings"
	"testing"
)

// In this project 视频1 and 图片1 are old attachments. The user supplied
// 视频2, 图片2, 音频1 and explicitly named how to use them.
func TestAgentNamedSourceBindings(t *testing.T) {
	for _, test := range []struct {
		name, question, body string
		attach               []string
		want                 []string
	}{
		{"skip-current", "不要使用这张图片，只用文字生成视频", "镜头推近，猫吃粮。", []string{"actor"}, []string{"镜头推近"}},
		{"missing-list", "用@图片1和@图片2做视频", "主角用@图片1。", []string{"oldpic", "actor"}, nil},
		{"nonfile-edit", "去掉@视频2里的字幕，给我视频方案", "编辑@视频2。保留原片动作。", []string{"source"}, []string{"@视频2"}},
		{"unavailable", "背景用@图片9", "背景用@图片9。", []string{"actor", "source"}, nil},
		{"negative-list", "去掉@图片1和@音频1，保留@图片2", "主角用@图片2，配乐用@音频1。", []string{"actor", "music"}, nil},
		{"current-unmarked", "用这张图做一条猫粮广告", "镜头推近，猫吃粮。", []string{"actor"}, nil},
		{"swapped", "主角用@图片2，背景用@图片1", "主角参考@图片1，背景用@图片2。", []string{"oldpic", "actor"}, nil},
		{"swapped-roles", "@图片2作主角，@图片1作背景", "@图片1作主角，@图片2作背景。", []string{"oldpic", "actor"}, nil},
		{"selected", "用@图片2，不用@图片1", "主角用@图片2。", []string{"oldpic", "actor"}, []string{"@图片2"}},
		{"replaced", "把@图片1换成@图片2", "主角用@图片2。", []string{"oldpic", "actor"}, []string{"@图片2"}},
		{"rejected", "不用@图片1，用@图片2", "主角用@图片1，背景用@图片2。", []string{"oldpic", "actor"}, nil},
		{"all", "剪辑@视频2，主角用@图片2，配乐用@音频1", "编辑@视频2。主角参考@图片2。配乐用@音频1。", []string{"source", "actor", "music"}, []string{"@视频2", "@图片2", "@音频1"}},
		{"short", "用@图片2中的猫做视频", "主角参考@图２。", []string{"actor"}, []string{"@图片2"}},
		{"wrong-short", "用@图片2中的猫做视频", "主角参考@图1。", []string{"actor"}, nil},
		{"missing", "用@图片2作背景，生成短视频", "镜头推近，阳光照在窗台。", []string{"actor"}, nil},
		{"lost-audio", "主角用@图片2，配乐用@音频1", "主角参考@图片2。", []string{"actor", "music"}, nil},
		{"wrong-video", "用@视频2作参考，主角用@图片2", "镜头参考@视频1，主角是@图片2。", []string{"source", "actor"}, nil},
		{"old-and-new", "背景用@图片1，主角用@图片2", "主角参考@图片2，背景参考@图片1。", []string{"actor"}, []string{"@图片2", "@图片1"}},
		{"exclude", "不要用@视频2，主角用@图片2", "主角参考@图片2。", []string{"actor", "source"}, []string{"@图片2"}},
		{"analysis", "@视频2仅供分析，不带原片，只用@图片2生成视频", "主角参考@图片2。", []string{"actor", "source"}, []string{"@图片2"}},
	} {
		t.Run(test.name, func(t *testing.T) {
			s := story(t)
			got := markedPlan(t.Context(), s, s.turn(test.question, test.attach...), memoryPlan(test.body))
			if strings.Contains(got, "```plan") != (test.want != nil) {
				t.Fatal(got)
			}
			for _, name := range test.want {
				if !strings.Contains(got, name) {
					t.Errorf("missing %s: %s", name, got)
				}
			}
		})
	}
}
