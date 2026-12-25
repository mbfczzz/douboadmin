package provider

import (
	"doubo/server/internal/core"
	"strings"
	"testing"
)

// The project has a finished video, then a plan nobody confirmed yet.
var planChanges = []string{"不要字幕", "去掉字幕", "改成竖屏", "节奏快一点", "这段节奏再快一点", "配音换成女声", "保留原声", "声音不变", "加上背景音乐", "声音再大一点", "画面亮一点", "结尾加个字幕", "生成的视频不要带字幕", "整条30秒"}

func (d *drama) fails(q, kind string) {
	j := d.turn(q)
	if j.Input.Kind = kind; kind != "chat" {
		j.Input.Purpose = ""
	}
	if _, err := d.CreateJob(d.t.Context(), j); err != nil {
		d.t.Fatal(err)
	}
	c, err := d.Claim(d.t.Context())
	if err == nil {
		err = d.Finish(d.t.Context(), c, "", "生成失败")
	}
	if err != nil {
		d.t.Fatal(err)
	}
}

func (d *drama) planned(q string) core.Reel {
	if r := reelOf(projectTurn(d.t.Context(), d, d.reelAsk(q), true)); r != nil {
		return *r
	}
	return core.Reel{}
}

// 不要字幕 changes the plan on the screen, as it always did. The video before
// it is worked over when it is the one spoken of.
func TestAPlanThatWaitsIsWhatIsChanged(t *testing.T) {
	d := filmProjectOf(t)
	d.make(0, "一只猫在窗台上看雨。")
	d.save(d.reelAsk("再做一条小狗在海边奔跑的视频"), "好的。\n"+memoryPlan("小狗在海边奔跑。"))
	for _, q := range planChanges {
		if d.planned(q).Told {
			t.Error("led away from the plan:", q)
		}
	}
	for _, q := range []string{"给刚才生成的那条视频加上字幕", "上一条加字幕", "刚生成好的那条改成竖屏", "把第1条视频的字幕去掉", "视频1去掉字幕", "拼成完整一部", "把它们合并成一条，加上转场"} {
		if !d.planned(q).Told {
			t.Error("a video that is there:", q)
		}
	}
	if !postOnly(projectTurn(t.Context(), d, d.reelAsk("加字幕", "source"), true)) {
		t.Error("a video sent with it")
	}
	// One that could not be generated is still what waits.
	d.fails("小狗在海边奔跑。", "video")
	d.fails("不要字幕", "chat")
	if d.planned("不要字幕").Told {
		t.Error("nothing came of it")
	}
	// Once the talk turns to the finished one, so do the short words.
	d.save(d.reelAsk("刚才那条视频怎么样"), "画面偏暗，我可以调亮。")
	if !d.planned("调亮一点").Told || !d.planned("加字幕").Told {
		t.Error("the one just judged")
	}
	d.save(d.reelAsk("再做一条小狗在海边奔跑的视频"), "好的。\n"+memoryPlan("小狗在海边奔跑。"))
	d.make(0, "小狗在海边奔跑。")
	for _, q := range []string{"不要字幕", "改成竖屏", "配音换成女声"} {
		if !d.planned(q).Told {
			t.Error("confirmed, it is a video:", q)
		}
	}
}

// A plan for a picture has no sound to change.
func TestAPictureThatWaits(t *testing.T) {
	d := filmProjectOf(t)
	d.make(0, "一只猫在窗台上看雨。")
	d.save(d.reelAsk("画一张海报"), "好的。\n"+strings.Replace(memoryPlan("猫咪海报，标题“听雨”。"), `"video"`, `"image"`, 1))
	for q, told := range map[string]bool{"字幕大一点": false, "改成竖屏": false, "亮一点": false, "标题换个颜色": false, "配音换成女声": true, "加一段轻快的音乐": true, "剪短一点": true, "1.5倍速": true} {
		if d.planned(q).Told != told {
			t.Error(q, !told)
		}
	}
}

// A remake waits, or its question back does: the turn is what it was before
// there was any 后期.
func TestARemakeThatWaitsIsNotLedAway(t *testing.T) {
	d := filmProjectOf(t)
	edits := func(j core.Job) core.Job {
		j.Input.AgentTurn.Editors, j.Input.AgentTurn.EditVideos = []string{"Seedance 编辑"}, []string{"视频1", "视频2"}
		return j
	}
	for _, reply := range []string{"请告诉我要换的是哪个角色，我再出方案。",
		"好的。\n```plan\n" + `{"kind":"video","title":"换杯子","prompt":"编辑@视频2。把杯子换成@图片2的水壶，保持机位。","editMode":true,"editVideo":"@视频2","duration":10,"ratio":"9:16","resolution":"720p"}` + "\n```"} {
		d.save(edits(d.reelAsk("把@视频2里的杯子换成@图片2的水壶", "source", "actor")), reply)
		for _, q := range append(planChanges, "视频2的字幕也去掉") {
			now, before := projectTurn(t.Context(), d, edits(d.reelAsk(q)), true), edits(d.ask(q))
			// But for how it is told of the tools for a finished video: by the buttons on its card, not by the pages before them.
			if strings.Replace(d.system(now), now.Input.AgentTurn.Post.Guide(), "", 1) != strings.Replace(d.system(before), core.AgentToolPages, "", 1) || d.request(now) != d.request(before) {
				t.Error("another turn than before:", q)
			}
		}
	}
	if !d.planned("把视频1的字幕去掉").Told {
		t.Error("the other video")
	}
}

// The words offered under a part's plan are said of that part.
func TestAPartThatWaitsIsWhatIsChanged(t *testing.T) {
	d := filmProjectOf(t)
	d.begin()
	ask := d.reelAsk("接着拍")
	d.save(ask, markedPlan(t.Context(), d, projectTurn(t.Context(), d, ask, true), filmPlan(map[string]any{"prompt": "她冲进雨里，追上出租车。"})))
	for _, q := range append(planChanges, "第2段不要字幕") {
		j := projectTurn(t.Context(), d, d.reelAsk(q), true)
		if s := filmStep(j); s == nil || s.Part != 2 || reelOf(j) != nil {
			t.Errorf("%s: %+v", q, s)
		}
	}
	for _, q := range []string{"第1段去掉字幕", "把第1段调亮一点", "先把前面的拼起来看看"} {
		if !d.planned(q).Told {
			t.Error("a part that is there:", q)
		}
	}
}

// A new work after a finished video, several of them at once, or a part that
// cannot be: none is taken for the next part of a drama.
func TestWhatIsNoNextPart(t *testing.T) {
	d := filmProjectOf(t)
	d.make(0, "女孩用面膜敷脸，展示面膜。")
	for _, q := range []string{"下一个视频做洗面奶的广告", "下个视频拍口红，换个主角", "帮我做4条带货视频，每条15秒", "生成3个不同的奶茶广告视频，每个10秒", "生成一张海报，分三段文字",
		"下一个视频，我想做个宠物的主题", "下一个视频我想做美食探店", "下一个视频还要扣积分吗", "接下来讲讲怎么发布", "接下来做什么"} { // a wish for something else, or a question: nothing is watched for it
		if s := filmStep(projectTurn(t.Context(), d, d.reelAsk(q), true)); s != nil {
			t.Errorf("%s: %+v", q, s)
		}
	}
	// "下一个视频" may be either: a plan that says no part and shows nothing
	// of the last one is another work.
	j := projectTurn(t.Context(), d, d.reelAsk("下一个视频，拍小狗在草地上打滚"), true)
	if s := filmStep(j); s == nil || s.Part != 2 {
		t.Fatalf("%+v", s)
	}
	if answer := markedPlan(t.Context(), d, j, memoryPlan("小狗在草地上打滚。")); strings.Contains(answer, `"part"`) || strings.Contains(answer, "【衔接】") {
		t.Error(answer)
	}
	if answer := markedPlan(t.Context(), d, projectTurn(t.Context(), d, d.reelAsk("接着拍"), true), memoryPlan("女孩洗完脸微笑。")); !strings.Contains(answer, `"part":2`) {
		t.Error(answer)
	}
}

// However large a number a message or a plan says, the outline stays small.
func TestAPartThatCannotBe(t *testing.T) {
	d := filmProjectOf(t)
	d.begin()
	j := projectTurn(t.Context(), d, d.reelAsk("拍第20241224段，现在就写"), true)
	if s := filmStep(j); s == nil || s.Part > 4 {
		t.Fatalf("%+v", s)
	}
	answer := markedPlan(t.Context(), d, j, filmPlan(map[string]any{"prompt": "她推开门。", "part": 99999999}))
	if len(answer) > 4000 || strings.Contains(answer, "99999999") {
		t.Fatal(len(answer))
	}
	d.save(d.reelAsk("写一段"), filmPlan(map[string]any{"prompt": "她推开门。", "part": 99999999}))
	if s := filmStep(projectTurn(t.Context(), d, d.reelAsk("接着拍"), true)); s != nil && s.Part > 4 {
		t.Fatalf("%+v", s)
	}
}

// 先给视频加个标题 is 后期, not a request for words only.
func TestATitleForAVideoIsNoTextRequest(t *testing.T) {
	d := filmProjectOf(t)
	d.make(0, "一只猫在窗台上看雨。")
	for q, post := range map[string]bool{"先给视频加个标题": true, "帮我写个文案配音": true, "这个视频一共60秒，帮我写个标题": false, "写三个标题": false} {
		system := d.system(projectTurn(t.Context(), d, d.reelAsk(q), true))
		if strings.Contains(system, "【后期】") != post || strings.Contains(system, "【本轮仅回复文字】") == post {
			t.Error(q, !post)
		}
	}
}

// What the Agent asked back about 后期 is answered in a few words, also of a
// video that was only sent.
func TestAnAnswerIsAboutWhatWasAsked(t *testing.T) {
	d := filmProjectOf(t)
	question := "这条视频一共 30 秒，要用的时间段对不上。请说一下从第几秒到第几秒。"
	d.save(d.reelAsk("把视频剪短，只要精彩的部分", "source"), question)
	answers := []string{"第3秒到第8秒", "前10秒", "英语", "左上角", "女声", "可以，就这样"}
	for _, q := range answers {
		if !d.planned(q).Told {
			t.Error("the answer:", q)
		}
	}
	d.save(d.reelAsk("第3秒到第8秒"), "好的。要不要也加上字幕？")
	if !d.planned("要").Told || d.planned("做一条15秒的奶茶广告").Told || d.planned("帮我写三个标题").Told {
		t.Error("answered twice, or something else is asked for")
	}
	// An offer taken up; and a question about anything else.
	d.save(d.reelAsk("帮我看看哪里可以改进", "source"), "第 8 秒有停顿，可以剪掉，再配一段轻快的音乐。需要的话我来处理。")
	if !d.planned("好的，处理一下").Told {
		t.Error("the offer")
	}
	d.save(d.reelAsk("我想拍个视频，你有什么想法"), "可以拍探店或者开箱。你想拍哪一种？")
	for _, q := range []string{"探店", "都行"} {
		if d.planned(q).Told {
			t.Error("no 后期 was spoken of:", q)
		}
	}
}
