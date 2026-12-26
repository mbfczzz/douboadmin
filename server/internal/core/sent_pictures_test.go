package core

import (
	"fmt"
	"testing"
)

// thirtyPictures is the names of a long project: p14 is 图片14.
func thirtyPictures() map[string]string {
	names := map[string]string{"v1": "视频1"}
	for i := 1; i <= 30; i++ {
		names[fmt.Sprint("p", i)] = fmt.Sprint("图片", i)
	}
	return names
}

// People count the pictures they send; 图片14 is what the app writes under the
// first of them. Each message is read with those labels, however it calls them.
func TestPicturesAsTheUserCountsThem(t *testing.T) {
	type turn struct {
		message string
		sent    []string
		want    string // "" for the same
	}
	for _, talk := range [][]turn{
		{{"图一是出境人物女主，图二是配角", []string{"p14", "p23"}, "@图片14是出境人物女主，@图片23是配角"}, {"图一的衣服换成红色", nil, "@图片14的衣服换成红色"}, {"图片1的衣服换成红色", nil, ""},
			{"图三是背景", []string{"p24"}, "@图片24是背景"}, {"再加上这张图", []string{"p25"}, ""}, {"图四不要了", nil, "@图片25不要了"}, {"图一出境人物的台词不要改", nil, "@图片14出境人物的台词不要改"}},
		// by what stands under them
		{{"女主换成图片1，穿图片12的衣服", []string{"p12"}, ""}},
		{{"女主换成图片1，穿这件衣服", []string{"p12"}, ""}},
		{{"图片3换小女孩，图片4换旁边弹琴的", []string{"v1", "p3", "p4"}, ""}, {"只换图片4的", nil, ""}},
		// in the app's own words, but there is only one it can mean
		{{"女主换成图片1", []string{"p12"}, "女主换成@图片12"}, {"图片1的头发长一点", nil, "@图片12的头发长一点"}, {"图一的头发长一点", nil, "@图片12的头发长一点"}},
		{{"人物形象用图片1和2", []string{"p7", "p8"}, "人物形象用@图片7和@图片8"}},
		{{"图1-图2做九宫格", []string{"p5", "p6"}, "@图片5-@图片6做九宫格"}},
		// counted only later
		{{"用这两张图做视频", []string{"p7", "p8"}, ""}, {"图一是女主，图二是男主", nil, "@图片7是女主，@图片8是男主"}, {"第一张是女主", nil, "@图片7是女主"}},
		// one after the other
		{{"图一是女主", []string{"p7"}, "@图片7是女主"}, {"图二是男主", []string{"p8"}, "@图片8是男主"}, {"图一换成这张图", []string{"p9"}, "@图片7换成这张图"}, {"图三呢", nil, "@图片9呢"}},
		// no picture is meant, or it goes by that number anyway
		{{"像图一样，企图一次做完，地图一", []string{"p7", "p8"}, ""}},
		{{"女主说：“图一在哪”，图一是女主", []string{"p7"}, "女主说：“图一在哪”，@图片7是女主"}},
		{{"图一是女主，图二是男主", []string{"p1", "p2"}, ""}, {"图二不要", nil, ""}},
	} {
		s := SentPictures{}
		for _, m := range talk {
			s = s.After(JobInput{Prompt: m.message, Assets: m.sent}, thirtyPictures())
			want := m.want
			if want == "" {
				want = m.message
			}
			if got := s.Named(m.message, thirtyPictures()); got != want {
				t.Errorf("%q with %v: %q, want %q", m.message, m.sent, got, want)
			}
		}
	}
}

// The model is told which is which, and a reply calls them as the user does,
// but not in what is to be copied or made.
func TestRepliesCallPicturesAsTheUserDoes(t *testing.T) {
	s := (SentPictures{}).After(JobInput{Prompt: "图一是女主，图二是男主", Assets: []string{"p14", "p2"}}, thirtyPictures())
	if got := s.Note(thirtyPictures()); got != "【图片对应】用户说的图一是@图片14。方案里写 @图片编号，正文里照用户的叫法称呼，不写编号。" {
		t.Error(got)
	}
	reply := "女主按@图片14 来，图片1不变。\n【主体】@图片14\n镜头1：图片14抬头\n```plan\n{\"prompt\":\"@图片14\"}\n```\n接下来：图片14换衣服"
	want := "女主按图一来，图片1不变。\n【主体】@图片14\n镜头1：图片14抬头\n```plan\n{\"prompt\":\"@图片14\"}\n```\n接下来：图一换衣服"
	if got := CallPictures(reply, s.Calls(thirtyPictures())); got != want {
		t.Error(got)
	}
	if got := CallPictures(reply, nil); got != reply {
		t.Error(got)
	}
}

// A plan that took "图一" for @图片1 gets the one that was sent.
func TestPlansTakeTheCountedPicture(t *testing.T) {
	plan := func(s string) string {
		return "```plan\n{\"kind\":\"video\",\"prompt\":\"" + s + "\"}\n```"
	}
	later := SentPictures{Files: []string{"p14"}, Called: map[string]string{"p14": "图一"}, Last: true}
	had := AgentMemory{Files: map[string]string{"图片1": "p1"}}
	for _, tc := range []struct {
		name, message, plan, want string
		sent                      []string
		m                         AgentMemory
		before                    SentPictures
	}{
		{"by their place", "图一是女主，图二是男主", "女主参考@图片1，男主参考@图片2", "女主参考@图片14，男主参考@图片23", []string{"p14", "p23"}, AgentMemory{}, SentPictures{}},
		{"one of them", "图一是女主，图二是男主", "女主参考@图片1，男主参考@图片23", "女主参考@图片14，男主参考@图片23", []string{"p14", "p23"}, AgentMemory{}, SentPictures{}},
		{"in a later message", "图一的衣服换成红色", "女主参考@图片1，衣服红色", "女主参考@图片14，衣服红色", nil, AgentMemory{Files: map[string]string{"图片14": "p14"}}, later},
		{"by their labels", "图一是女主，图二是男主", "女主参考@图片14，男主参考@图片23", "", []string{"p14", "p23"}, AgentMemory{}, SentPictures{}},
		{"an old one beside it", "图一是女主", "女主参考@图片1，闺蜜参考@图片14", "", []string{"p14"}, AgentMemory{}, SentPictures{}},
		{"none counted", "做个视频", "女主参考@图片1，男主参考@图片2", "", []string{"p14", "p23"}, AgentMemory{}, SentPictures{}},
		{"one of the last version", "再做一条", "女主参考@图片1", "", []string{"p14"}, had, SentPictures{}},
		{"none in this message", "用最早那张图", "女主参考@图片1", "", nil, had, later},
		{"called by the label", "女主换成图片1", "女主参考@图片1", "", nil, AgentMemory{Files: map[string]string{"图片14": "p14"}}, later},
	} {
		tc.m.Sent = tc.before.After(JobInput{Prompt: tc.message, Assets: tc.sent}, thirtyPictures())
		if tc.want == "" {
			tc.want = tc.plan
		}
		if got := tc.m.InPlace(plan(tc.plan), AsGiven(tc.message), thirtyPictures()); got != plan(tc.want) {
			t.Errorf("%s: %s", tc.name, got)
		}
	}
}
