package api

import (
	"doubo/server/internal/core"
	"doubo/server/internal/hotvideo"
	"strings"
	"testing"
)

// The account summary the Agent is given: profile, works with their likes,
// and the likes' average, median and best.
func TestAccountTextSumsUpTheWorks(t *testing.T) {
	n := func(v int64) *int64 { return &v }
	acc := hotvideo.Account{Nickname: "小店老板", Followers: n(123456), Likes: n(8900), Works: n(3), Signature: "每天\n一道菜",
		Videos: []hotvideo.Video{{Text: "番茄炒蛋", Duration: 23, Likes: n(5200), Comments: n(8)}, {Text: "图", ImagePost: true, Likes: n(100)}, {Text: "汤", Duration: 15, Likes: n(300)}}}
	text := accountText(acc)
	for _, want := range []string{"账号：小店老板；粉丝 12.3万；获赞 8900", "简介：每天 一道菜", "最近 3 条作品", "23 秒 · 赞 5200 · 评论 8 · 番茄炒蛋", "图文", "点赞：平均 1866，中位 300，最高 5200。"} {
		if !strings.Contains(text, want) {
			t.Fatal(want, "\n", text)
		}
	}
	if !strings.Contains(accountText(hotvideo.Account{Nickname: "x"}), "最近作品没有读到") {
		t.Fatal("no works")
	}
}

// Only with 抖音助手 pinned and a Douyin link; with the data feature off the
// Agent is told so instead of making numbers up.
func TestDouyinNoteNeedsTheSkillAndALink(t *testing.T) {
	a, _, _ := setup(t)
	put := func(id string, s core.AgentSession) {
		_, _ = a.Store.Put(t.Context(), "agent_sessions", core.Record{ID: id, Owner: "user-a", Data: core.Data(s)}, 0)
	}
	put("with", core.AgentSession{Title: "t", Skill: "general", Skills: []string{"douyin"}, Assets: []string{}})
	put("without", core.AgentSession{Title: "t", Skill: "general", Skills: []string{"optimize"}, Assets: []string{}})
	job := func(session, prompt string) core.Job {
		return core.Job{UserID: "user-a", Input: core.JobInput{Kind: "chat", SessionID: session, Prompt: prompt}}
	}
	if got := a.douyinNote(t.Context(), job("without", "https://v.douyin.com/abc/")); got != "" {
		t.Fatal("not pinned:", got)
	}
	if got := a.douyinNote(t.Context(), job("with", "分析一下")); got != "" {
		t.Fatal("no link:", got)
	}
	if got := a.douyinNote(t.Context(), job("with", "分析 https://v.douyin.com/abc/")); !strings.Contains(got, "抖音数据功能暂未开放") {
		t.Fatal(got)
	}
}

// With a skill that reads the pasted video too, a work's link is that
// video's; the account is read only when asked about.
func TestDouyinNoteLeavesAVideoLinkToTheLinkSkills(t *testing.T) {
	pinned := []string{"douyin", "teardown"}
	if aboutAccount(pinned, "反推提示词 https://v.douyin.com/abc/") {
		t.Fatal("a video for 拆解反推 read as an account")
	}
	for _, p := range []string{"分析这个博主 https://v.douyin.com/abc/", "https://www.douyin.com/user/MS4wLjABAAAA_x"} {
		if !aboutAccount(pinned, p) {
			t.Fatal("account not read:", p)
		}
	}
	if !aboutAccount([]string{"douyin"}, "https://v.douyin.com/abc/") {
		t.Fatal("抖音助手 alone reads the work's author")
	}
}
