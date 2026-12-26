package core

import (
	"strings"
	"testing"
)

// videoTalk is the talk of a project with a noodle shop's video (视频1), a
// café's (视频2) and a photo (图片1), as the tests below tell it.
type videoTalk struct {
	names  map[string]string
	newest []Job
}

func talkOf(videos ...string) *videoTalk {
	v := &videoTalk{names: map[string]string{"p": "图片1"}}
	for i, id := range videos {
		v.names[id] = "视频" + string(rune('1'+i))
	}
	return v
}

func (v *videoTalk) job(j Job) *videoTalk {
	v.newest = append([]Job{j}, v.newest...)
	return v
}

func (v *videoTalk) said(q, answer string, assets ...string) *videoTalk {
	return v.job(Job{Status: "succeeded", Result: answer, Input: JobInput{Kind: "chat", Purpose: "agent", Prompt: q, Assets: assets}})
}

func (v *videoTalk) made(kind string, assets ...string) *videoTalk {
	return v.job(Job{Status: "succeeded", Input: JobInput{Kind: kind, Assets: assets}})
}

// later: the talk went on about other things, for long.
func (v *videoTalk) later() *videoTalk {
	for range 40 {
		v.said("直播怎么做", "可以这样做。")
	}
	return v
}

func videoPlan(prompt string) string {
	return "好的。\n```plan\n" + string(Data(map[string]any{"kind": "video", "title": "t", "prompt": prompt})) + "\n```"
}

// means is what a message is taken to mean, in a few words.
func (v *videoTalk) means(q string, assets ...string) string {
	t := VideosMeant(JobInput{Kind: "chat", Purpose: "agent", Prompt: q, Assets: assets}, v.names, v.newest)
	switch {
	case t.None:
		return "没有视频"
	case len(t.Missing) > 0:
		return "不在"
	case len(t.Which) > 0:
		return "问哪段"
	case len(t.Names) == 0:
		return ""
	}
	out := strings.Join(t.Names, "+") + map[bool]string{true: " 改", false: " 看"}[t.Changes]
	if !t.Changes && !t.Reads {
		out = strings.Join(t.Names, "+") + " 名"
	}
	if t.Told(v.names) != "" {
		out += " 说明"
	}
	return out
}

func (v *videoTalk) check(t *testing.T, state string, want map[string]string) {
	t.Helper()
	for q, meant := range want {
		if got := v.means(q); got != meant {
			t.Errorf("%s「%s」: %q, not %q", state, q, got, meant)
		}
	}
}

// One video, sent forty messages ago: it is the one, however it is spoken of.
func TestTheOnlyVideoIsTheOneMeant(t *testing.T) {
	one := talkOf("a").said("分析这个视频", "店里在卖面。", "a").said("这是我的照片", "收到。", "p").later()
	one.check(t, "one", map[string]string{
		// What it says or shows is asked for.
		"分析一下视频": "视频1 看", "这个视频讲了什么": "视频1 看", "提取视频文案": "视频1 看", "把视频文案发我": "视频1 看", "视频里的人穿什么衣服": "视频1 看",
		"视频用的什么音乐": "视频1 看", "台词呢？": "视频1 看", "按视频里的台词来": "视频1 看", "帮我写一个跟视频差不多的文案": "视频1 看", "帮我看看视频": "视频1 看", "视频脚本发我": "视频1 看", "视频讲的啥": "视频1 看",
		"我最开始发的那个视频是什么内容": "视频1 看", "第一个视频讲了什么": "视频1 看", "这个片子讲了什么": "视频1 看", "再读一次": "视频1 看",
		// It is to be changed, or made again.
		"换视频中的脸": "视频1 改", "把视频里的人换成图片1": "视频1 改", "帮我换脸": "视频1 改", "把脸换成这张照片": "视频1 改", "复刻这个视频": "视频1 改",
		"把视频背景换成海边": "视频1 改", "换原片里的脸": "视频1 改", "视频里的人物替换一下": "视频1 改", "给视频换张脸": "视频1 改", "照着视频拍一条": "视频1 改", "按这个视频再拍一条": "视频1 改",
		// Its sound is worked on: only its name is put right.
		"把第一个视频的背景音乐换掉": "视频1 名",
		// One that is not there is no other one.
		"第二个视频讲了什么": "不在", "两个视频有什么区别": "不在", "另一个视频讲了什么": "不在", "第三个视频里的人换掉": "不在",
	})
	for _, q := range []string{
		"视频多长", "给视频加字幕", "做一条咖啡广告视频", "视频要15秒", "视频里加入一点剧情，不要老是出现照镜子的画面", "视频怎么下载", "视频号怎么发",
		"分析刚生成的视频", "把刚生成的视频里的人换掉", "换成480p", "台词改成“换视频中的脸”", "做两个视频", "第一个视频10秒，第二个视频15秒", "把视频1里的脸换掉",
		"直播怎么做", "不要换视频中的脸", "视频中的脸换不了", "换掉视频里的脸色", "脸没换", "换脸怎么收费", "把图片1的脸换掉", "海报里的脸换掉", "重新开始，做一条咖啡广告视频",
		"帮我写一个换脸提示词", "口播和视频要同步", "视频画面再亮一点", "口播多一点", "把我发的照片做成视频", "用我发的照片做一条视频", "视频要多少积分", "视频好看吗", "我的视频呢",
		// of videos in general, or of other people's
		"分析一下短视频行业", "视频拍摄技巧分析一下", "参考抖音爆款视频写一个脚本", "帮我分析一下同行的视频", "看看这个视频号怎么样", "视频带货怎么分析数据", "短视频文案怎么写才吸引人",
		"根据视频平台的规则写文案", "视频文案给我写一个", "视频文案帮我写一个", "看看别人的视频是怎么拍的", "抖音上的视频都是怎么起标题的", "所有视频平台都分析一下",
	} {
		if got := one.means(q); got != "" {
			t.Errorf("「%s」is of no video of the project: %q", q, got)
		}
	}
	// A script of the user's own asks nothing of the video, whatever its lines say.
	if got := one.means("女 判断一个人听承诺还是看行动？\n男 看行动\n女 说得再好也不算吗？\n男 别听他说了什么，要看他做了什么"); got != "" {
		t.Error("a script:", got)
	}
	// Sent with the message, or another kind of turn: nothing is worked out.
	if got := one.means("换视频中的脸", "a"); got != "" {
		t.Error("sent with it:", got)
	}
	if got := VideosMeant(JobInput{Kind: "chat", Purpose: "extract-video", Prompt: "提取视频文案"}, one.names, one.newest); len(got.Names) > 0 {
		t.Error("文案提取:", got)
	}
}

// Two videos: the words tell which, else it is the one last spoken of, and the
// user is told so.
func TestWhichOfTwoVideosIsMeant(t *testing.T) {
	two := func() *videoTalk {
		return talkOf("a", "b").said("看看这个", "面馆。", "a").later().said("再看这个", "咖啡店。", "b").said("这是我的照片", "收到。", "p").later()
	}
	two().check(t, "two", map[string]string{
		"分析一下视频": "视频2 看 说明", "提取视频文案": "视频2 看 说明", "换视频中的脸": "视频2 改 说明", "帮我换脸": "视频2 改 说明", "分析原视频": "视频2 看 说明", "台词呢？": "视频2 看 说明",
		"第一个视频讲了什么": "视频1 看", "我最开始发的那个视频是什么内容": "视频1 看", "把第一个视频里的人换成图片1": "视频1 改", "最早的视频讲了什么": "视频1 看",
		"第二个视频讲了什么": "视频2 看", "刚才发的视频讲了什么": "视频2 看", "最后一个视频讲了什么": "视频2 看", "换第二个视频里的脸": "视频2 改",
		"另一个视频讲了什么": "视频1 看", "两个视频有什么区别": "视频1+视频2 看", "这两个视频都分析一下": "视频1+视频2 看", "把两个视频里的人都换掉": "视频1+视频2 改",
		"第三个视频讲了什么": "不在", "三个视频都分析一下": "不在",
	})
	// Named or planned since, the first one is what the talk is about.
	if got := two().said("视频1讲了什么", "卖面。").later().means("换视频中的脸"); got != "视频1 改 说明" {
		t.Error("named since:", got)
	}
	if got := two().said("换人", videoPlan("编辑@视频1，把女主换成@图片1")).means("换视频中的脸"); got != "视频1 改" {
		t.Error("planned just now: the work at hand needs no telling:", got)
	}
	// In the project, yet never sent with a message: asked about, the newest is
	// taken and said so; to change one, which is asked.
	talkOf("a", "b").said("你好", "你好。").check(t, "two never sent", map[string]string{"分析一下视频": "视频2 看 说明", "换视频中的脸": "问哪段", "第一个视频讲了什么": "视频1 看"})
	talkOf("a").said("你好", "你好。").check(t, "one never sent", map[string]string{"分析一下视频": "视频1 看", "换视频中的脸": "视频1 改"})
	// Sent together, both are asked about; to change one, which is asked.
	pair := talkOf("a", "b").said("看看这两个", "好的。", "a", "b").later()
	pair.check(t, "pair", map[string]string{
		"分析一下视频": "视频1+视频2 看", "提取视频文案": "视频1+视频2 看", "换视频中的脸": "问哪段", "复刻这个视频": "问哪段", "帮我换脸": "问哪段", "按这个视频再拍一条": "问哪段", "视频要15秒": "",
		"第一个视频讲了什么": "视频1 看", "换第二个视频里的脸": "视频2 改", "刚才发的视频讲了什么": "视频1+视频2 看",
	})
}

// A video made here, or planned from words, since: 视频 may be that one, unless
// the user says it is theirs.
func TestAWorkSinceMayBeTheVideoMeant(t *testing.T) {
	sent := func() *videoTalk {
		return talkOf("a").said("分析这个视频", "店里在卖面。", "a").said("这是我的照片", "收到。", "p")
	}
	sent().made("video", "a", "p").later().check(t, "made from it", map[string]string{
		"分析一下视频": "", "提取视频文案": "", "视频里的人穿什么衣服": "", "台词呢？": "", "第一个视频讲了什么": "", "第二个视频讲了什么": "",
		"分析原视频": "视频1 看", "分析我上传的视频": "视频1 看", "我发的第一个视频讲了什么": "视频1 看", "按原片的台词来": "视频1 看",
		"换视频中的脸": "视频1 改", "帮我换脸": "视频1 改", "把原视频里的人换成图片1": "视频1 改", "第三个视频讲了什么": "不在",
	})
	sent().made("video").later().check(t, "made from words", map[string]string{
		"分析一下视频": "", "换视频中的脸": "", "帮我换脸": "", "分析我上传的视频": "视频1 看", "把原视频里的人换成图片1": "视频1 改",
	})
	sent().made("mix", "a").later().check(t, "a mix", map[string]string{"换视频中的脸": "", "把我发的视频里的人换掉": "视频1 改"})
	sent().said("做一条咖啡广告", videoPlan("女孩走进咖啡店")).later().check(t, "planned from words", map[string]string{
		"分析一下视频": "", "换视频中的脸": "", "台词呢？": "", "第一个视频讲了什么": "", "分析我上传的视频": "视频1 看", "把原视频里的人换成图片1": "视频1 改",
		"人物换成我发的照片，画面都按视频里面的来": "", // the photo is the user's; the video may be the one planned
	})
	sent().job(Job{Status: "failed", Input: JobInput{Kind: "video"}}).later().check(t, "one that failed", map[string]string{"换视频中的脸": "视频1 改", "分析一下视频": "视频1 看"})
	sent().made("image", "p").later().check(t, "a picture since", map[string]string{"换视频中的脸": "视频1 改", "帮我换脸": ""})
	// A drama's parts are its videos.
	drama := sent().job(Job{Status: "succeeded", Input: JobInput{Kind: "video", Part: 1}}).later()
	drama.check(t, "a drama", map[string]string{"第一个视频讲了什么": "", "换视频中的脸": "", "分析我上传的视频": ""})
}
