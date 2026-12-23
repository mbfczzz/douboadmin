package core

import (
	"fmt"
	"strings"
	"testing"
)

// Wishes parted by spaces and the like get their commas; a space within one,
// a list of things or a line to be said stays as it was typed.
func TestPunctuated(t *testing.T) {
	for _, tc := range [][2]string{
		{"女主换成@图片1 衣服不变 旁白：你好", "女主换成@图片1，衣服不变，旁白：你好"},
		{"把 视频1 里的女主 换成 图片1 衣服 发型 不变 背景 换成海边", "把 视频1 里的女主 换成 图片1，衣服 发型 不变，背景 换成海边"},
		{"将 视频1 中的女主替换为 图片1 这张图 衣服不变", "将 视频1 中的女主替换为 图片1 这张图，衣服不变"},
		{"女主换成图片1、衣服、发型、背景都不变", "女主换成图片1，衣服、发型、背景都不变"},
		{"女主换成图片1.衣服不变.背景换成海边", "女主换成图片1，衣服不变，背景换成海边"},
		{"1、女主换成图片1\n2、衣服不变\n3、“你好”改成“早安”", "女主换成图片1\n衣服不变\n“你好”改成“早安”"},
		{"①女主换成图片1②衣服不变", "女主换成图片1，衣服不变"},
		{"第一，女主换成图片1；第二，衣服不变；最后，镜头推近", "女主换成图片1；衣服不变；最后镜头推近"},
		{"女主说：“你好”背景换成海边", "女主说：“你好”，背景换成海边"},
		{"镜头1 女主说：“你好” 镜头2 男主说：“再见”", "镜头1 女主说：“你好”，镜头2 男主说：“再见”"},
		{"旁白：看过来，今天 只要99元 衣服不变", "旁白：看过来，今天 只要99元，衣服不变"},
		{"旁白： “你好” 戴墨镜", "旁白： “你好”，戴墨镜"},
		{"不要原来的衣服 换成红裙", "不要原来的衣服，换成红裙"},
		{"除了衣服 其他都换", "除了衣服，其他都换"},
		{"女主换成图片1 背景参考图片3 商品是图片2", "女主换成图片1，背景参考图片3，商品是图片2"},
		{"图片1是女主、图片3是要展示的产品 静音", "图片1是女主，图片3是要展示的产品，静音"},
		{"人物：图片1 背景：图片3 桌上放图片2的杯子", "人物：图片1，背景：图片3，桌上放图片2的杯子"},
		{"穿红裙 白色高跟鞋 镜头推近", "穿红裙 白色高跟鞋，镜头推近"},
	} {
		if got := punctuated(tc[0]); got != tc[1] {
			t.Errorf("%s → %s", tc[0], got)
		}
	}
	for _, text := range []string{
		"女主 换成 图片1", "衣服、发型不变", "让 女主 戴墨镜", "穿红衣服的女生 戴墨镜", "用图1、图2、图3分别替换女主、男主和店员", "不要戴墨镜、戴帽子", "女主说完后 镜头推近",
		"女主说“你好”时镜头推近", "台词“你好” 改成“早安”", "加一句 旁白：你好", "背景换成海边 有椰子树 傍晚", "图片（1）换成女主", "女主换图片1 1.5倍速播放", "旁白：夏天来了 换上清凉夏装 美美出门",
		"女主 参考 图片1", "把 图片1 是女主 这件事记住", "旁白：图片1是正品 图片2是仿品", "旁白：1、质量好 2、价格低", "旁白：一、二、三，茄子", "旁白：看过来 女主也在穿", "台词：女主：你好 男主：再见", "女主换成图片1，衣服不变。",
	} {
		if got := punctuated(text); got != text {
			t.Errorf("%s → %s", text, got)
		}
	}
	if got := Compact("女主换成 图片1\n2、衣服 不变，\n用图片1 2 3"); got != "女主换成图片1，2、衣服不变，用图片1，2，3" {
		t.Errorf("%s", got)
	}
}

// However the wishes are parted, the prompt is the one commas give, noted by
// the model or not, from the Agent, 一键复刻 and an older page's own note.
func TestAnySeparatorAsAComma(t *testing.T) {
	const swap = "女主换成@图片1"
	have := map[string]bool{"视频1": true, "图片1": true}
	person := func() EditInstructions {
		e := EditInstructions{Source: "视频1"}
		e.AddPerson("女主", "图片1")
		return e
	}
	base, err := func() (string, error) { e := person(); return e.PersonPrompt(true, 2000) }()
	if err != nil {
		t.Fatal(err)
	}
	for _, wishes := range [][]string{
		{"衣服不变", "背景换成海边"}, {"衣服不变", "女主说：“你好”", "背景换成海边"}, {"旁白：今天只要99元", "衣服不变"}, {"背景换成海边", "静音", "不要字幕"},
		{"衣服改成蓝色的", "头发改短", "镜头拉近"}, {"除了衣服", "其他都按图片1"},
	} {
		parts := append([]string{swap}, wishes...)
		var list, dots string
		for i, part := range parts {
			list += fmt.Sprintf("%d、%s\n", i+1, part)
			dots += fmt.Sprintf("%d.%s ", i+1, part)
		}
		want := map[string]string{}
		for _, ask := range []string{strings.Join(parts, "，"), strings.Join(parts, " "), strings.Join(parts, "、"), strings.Join(parts, "+"), list, dots} {
			for _, noted := range []bool{false, true} {
				body := map[string]any{"kind": "video", "editVideo": "@视频1", "prompt": "编辑@视频1，主体替换。", "faceReplacement": faceReplacement{VideoMode: "motion", Faces: []faceReference{{"女主", "@图片1"}}}}
				if noted {
					body["editNotes"] = ask
				}
				ref, edit := personPlan(t, PrepareAgentVideoPlan("```plan\n"+string(Data(body))+"\n```", ask+editMark, have))
				e := person()
				if err := e.Request(ask); err != nil {
					t.Fatal(ask, err)
				}
				now, _ := e.PersonPrompt(true, 2000)
				in := JobInput{Kind: "video", Feature: "remake", Prompt: base + remakeNoteMarker + ask}
				PrepareVideoPrompt(&in)
				old, _, _ := strings.Cut(in.Prompt, remakeNoteMarker)
				for key, got := range map[string]string{fmt.Sprint("参考", noted): ref, fmt.Sprint("编辑", noted): edit, "一键": now, "旧版": old} {
					if want[key] == "" {
						want[key] = got
					} else if got != want[key] {
						t.Errorf("%s %s:\n%s\n想要：\n%s", key, ask, got, want[key])
					}
				}
			}
		}
	}
}
