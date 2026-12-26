package core

import (
	"strings"
	"testing"
)

// The message is run with the video's name in it, and nothing else changed.
func TestAMessageGetsItsVideosName(t *testing.T) {
	one := talkOf("a").said("分析这个视频", "店里在卖面。", "a").later()
	two := talkOf("a", "b").said("看看这个", "面馆。", "a").said("再看这个", "咖啡店。", "b").later()
	for _, x := range []struct {
		talk    *videoTalk
		q, want string
	}{
		{one, "换视频中的脸", "换视频1中的脸"},
		{one, "帮我换脸", "帮我换视频1里的脸"},
		{one, "把脸换成这张照片", "把视频1里的脸换成这张照片"},
		{one, "换原片里的脸", "换原片视频1里的脸"},
		{one, "这个片子讲了什么", "这个视频1讲了什么"},
		{one, "提取视频文案", "提取视频1文案"},
		{one, "台词呢？", "台词呢？"},
		{one, "我最开始发的那个视频是什么内容", "我最开始发的那个视频1是什么内容"},
		{one, "台词改成“视频里见”，再把视频里的人换掉", "台词改成“视频里见”，再把视频1里的人换掉"},
		{one, "按视频里的台词来，视频要15秒", "按视频1里的台词来，视频要15秒"},
		{two, "第一个视频讲了什么", "视频1讲了什么"},
		{two, "第 2 条视频讲了什么", "视频2讲了什么"},
		{two, "另一个视频讲了什么", "视频1讲了什么"},
		{two, "两个视频有什么区别", "视频1和视频2有什么区别"},
		{two, "刚才发的那个视频讲了什么", "刚才发的那个视频2讲了什么"},
		{two, "把第一个视频的背景音乐换掉", "把视频1的背景音乐换掉"},
		{two, "分析一下视频", "分析一下视频2"},
	} {
		got := VideosMeant(JobInput{Kind: "chat", Purpose: "agent", Prompt: x.q}, x.talk.names, x.talk.newest)
		if got.Prompt != x.want {
			t.Errorf("%q: %q, not %q", x.q, got.Prompt, x.want)
		}
		if got.Changes && strings.Contains(x.want, "脸") && !AgentRemakeEdit(got.Prompt, true) {
			t.Errorf("%q is no longer read as a swap", got.Prompt)
		}
	}
}

// 做两个视频 counts those to be made, 第一个视频号 is no video, and what a line
// says is not of the project.
func TestVideosCountedAreNotAlwaysThere(t *testing.T) {
	said := saidVideos{own: []string{"视频1", "视频2"}, last: []string{"视频2"}}
	for q, want := range map[string]string{
		"做两个视频": "", "分成三段视频": "", "给我两个视频": "", "第一个视频号怎么发": "", "她说：“第一个视频好看”": "", "12个视频": "",
		"第一个视频": "视频1", "第二条视频": "视频2", "这两个视频": "视频1 视频2", "前两个视频": "视频1 视频2", "所有视频": "视频1 视频2", "另一个视频": "视频1",
	} {
		if _, called, _, _ := said.call(q); strings.Join(called, " ") != want {
			t.Errorf("%q: %v, not %q", q, called, want)
		}
	}
	// More than three are more than a message is told of: none is picked for it.
	many := saidVideos{own: []string{"视频1", "视频2", "视频3", "视频4"}, sent: []string{"视频1", "视频2", "视频3", "视频4"}}
	for q, want := range map[string]string{"所有视频都分析一下": "", "刚才发的视频讲了什么": "", "前三个视频": "视频1 视频2 视频3", "第四个视频": "视频4"} {
		if _, called, unclear, _ := many.call(q); unclear == (want != "") || want != "" && strings.Join(called, " ") != want {
			t.Errorf("%q: %v %v", q, called, unclear)
		}
	}
	// With videos made here as well, only what is said to be the user's is told by its place.
	said.made = 1
	if _, called, unclear, beyond := said.call("第一个视频"); len(called) > 0 || !unclear || beyond {
		t.Error("one made here may be the first", called, unclear, beyond)
	}
	said.mine = true
	if _, called, _, beyond := said.call("我发的第一个视频"); strings.Join(called, " ") != "视频1" || beyond {
		t.Error(called, beyond)
	}
	if _, _, _, beyond := said.call("我发的第三个视频"); !beyond {
		t.Error("the user sent two")
	}
}

// A project without any video: the user who speaks of one is told so, and
// nobody who asks for one to be made.
func TestAVideoSpokenOfThatWasNeverSent(t *testing.T) {
	none := talkOf().said("这是我的照片", "收到。", "p")
	none.check(t, "none", map[string]string{
		"分析一下视频": "没有视频", "换视频中的脸": "没有视频", "提取视频文案": "没有视频", "复刻这个视频": "没有视频", "我发的视频你看了吗": "没有视频", "把视频背景换成海边": "没有视频",
		"视频讲的啥": "没有视频", "帮我看看视频": "没有视频", "按这个视频再拍一条": "没有视频", "视频里的人穿什么衣服": "没有视频",
		"帮我换脸": "", "做一条咖啡广告视频": "", "做一条视频内容是卖货的": "", "视频里加入一点剧情": "", "复刻这个视频 https://v.douyin.com/x/": "", "台词呢？": "",
		"视频怎么下载": "", "生成15秒视频": "", "帮我做个同款视频": "", "视频要竖屏": "", "把我上传的图片做成视频": "", "视频要多少积分": "", "用图片1做一条视频": "", "用我发的照片做一条视频": "",
		"分析一下短视频行业": "", "视频拍摄技巧分析一下": "", "参考抖音爆款视频写一个脚本": "", "帮我分析一下同行的视频": "", "看看这个视频号怎么样": "", "视频怎么做": "", "我想做视频带货": "",
		"你能分析视频吗": "没有视频",
	})
	// A video is planned or made there: that is the one spoken of.
	talkOf().said("做一条咖啡广告", videoPlan("女孩走进咖啡店")).check(t, "planned", map[string]string{"把视频里的人换成图片1": "", "分析一下视频": ""})
	talkOf().made("video").check(t, "made", map[string]string{"分析一下视频": "", "换视频中的脸": ""})
	for _, turn := range []VideoTurn{{None: true}, {Missing: []string{"视频1"}, Made: 1}} {
		if note := turn.Note(); !strings.Contains(note, "上传") && !strings.Contains(note, "发上来") || turn.Told(none.names) != "" {
			t.Error(note)
		}
	}
	missing := &VideoTurn{Missing: []string{"视频1", "视频2"}, Made: 1}
	if got := missing.Absent(videoPlan("编辑@视频1，把女主换成@图片1")); !strings.Contains(got, "项目里现在有视频1、视频2，和在这里生成的 1 条") || !strings.Contains(got, "比如「视频2」") {
		t.Error(got)
	}
	if got := missing.Absent(videoPlan("女孩走进咖啡店")) + missing.Absent("项目里只有两个视频。") + (*VideoTurn)(nil).Absent(videoPlan("编辑@视频1")); got != "" {
		t.Error("nothing is taken for it:", got)
	}
	// One of two, and nothing tells which: asked, not picked.
	which := &VideoTurn{Which: []string{"视频1", "视频2"}}
	if got := which.Absent(videoPlan("编辑@视频1，把女主换成@图片1")); got != "项目里有视频1、视频2，要用的是哪一段视频？说一下编号就行，比如「视频2」。" || !strings.Contains(which.Note(), "先问要用哪一段") || which.Told(none.names) != "" {
		t.Error(got, which.Note())
	}
}

func TestAPlanGetsTheVideoMeant(t *testing.T) {
	plan := func(more string) string {
		return "用@视频1来换。\n```plan\n{\"kind\":\"video\",\"prompt\":\"编辑@视频1，把女主换成@图片1。\"" + more + "}\n```"
	}
	meant := &VideoTurn{Names: []string{"视频2"}, Changes: true}
	if got := PutVideoRight(plan(""), meant); strings.Contains(got, "视频1") || strings.Count(got, "@视频2") != 2 || !strings.Contains(got, "图片1") {
		t.Error(got)
	}
	for name, same := range map[string]string{
		"told by shots": plan(`,"shots":[{"scene":"她在店里卖面"}]`),
		"two videos":    plan(`,"editVideo":"@视频3"`),
		"no plan":       "用@视频1来换。",
	} {
		if got := PutVideoRight(same, meant); got != same {
			t.Error(name, got)
		}
	}
	for name, other := range map[string]*VideoTurn{"nothing meant": nil, "asked about": {Names: []string{"视频2"}, Reads: true}, "two meant": {Names: []string{"视频2", "视频3"}, Changes: true}} {
		if got := PutVideoRight(plan(""), other); got != plan("") {
			t.Error(name, got)
		}
	}
	if got := PutVideoRight(strings.ReplaceAll(plan(""), "视频1", "视频10"), &VideoTurn{Names: []string{"视频1"}, Changes: true}); strings.Contains(got, "视频10") || !strings.Contains(got, "编辑@视频1，") {
		t.Error("视频10 is not 视频1 and a nought:", got)
	}
}
