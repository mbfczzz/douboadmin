package provider

import (
	"doubo/server/internal/core"
	"slices"
	"strings"
	"testing"
)

// reelAsk is a message from a mini-program that takes 后期 plans.
func (d *drama) reelAsk(q string, assets ...string) core.Job {
	j := d.ask(q, assets...)
	j.Input.AgentTurn.Post = &core.PostTools{Erase: true, Hear: true, Dub: true}
	return j
}

func (d *drama) told(j core.Job) (system, note string) { return d.system(j), d.request(j) }

const postBlock = "好，给第2条加上雨声。\n```plan\n{\"kind\":\"post\",\"title\":\"加雨声\",\"clips\":[{\"video\":\"成片2\"}],\"effects\":\"雨声\"}\n```"

// Every video of the project can be worked over without being uploaded: it is
// listed, and a plan over it is a job as it stands.
func TestFinishedVideosAreAtHand(t *testing.T) {
	d := filmProjectOf(t)
	first := d.make(0, "一只猫在窗台上看雨。")
	failed := d.turn("失败的一条")
	failed.Input.Kind, failed.Input.Purpose = "video", ""
	if _, err := d.CreateJob(t.Context(), failed); err != nil {
		t.Fatal(err)
	}
	c, err := d.Claim(t.Context())
	if err == nil {
		err = d.Finish(t.Context(), c, "", "生成失败")
	}
	if err != nil {
		t.Fatal(err)
	}
	last := d.make(0, "猫跳下窗台。")
	j := reelTurn(t.Context(), d, d.reelAsk("给它配上雨声"))
	system, note := d.told(j)
	if r := reelOf(j); r == nil || !r.Told || len(r.Videos) != 4 || len(d.seen) > 0 || !strings.Contains(system, "【后期】") {
		t.Fatalf("%+v %v", r, d.seen)
	}
	for _, want := range []string{"视频1：用户上传", "成片1：按「一只猫在窗台上看雨。」生成，30秒", "成片3：按「猫跳下窗台。」生成"} {
		if !strings.Contains(note, want) {
			t.Error("missing", want, note)
		}
	}
	if strings.Contains(note, "失败的一条") {
		t.Error(note)
	}
	for name, turn := range map[string]core.Job{"as asked": j, "picked up": d.reelAsk("给它配上雨声")} {
		answer := markedPlan(t.Context(), d, turn, strings.Replace(postBlock, "成片2", "成片3", 1))
		if !strings.Contains(answer, `"assets":["`+last+`"]`) || !strings.Contains(answer, `"steps":["配音效"]`) || !strings.Contains(answer, "成片3") {
			t.Error(name, answer)
		}
	}
	// What failed has no video, whatever its number.
	if answer := markedPlan(t.Context(), d, j, postBlock); core.HasPostPlan(answer) || !strings.Contains(answer, "没找到要处理的是哪条视频") {
		t.Error(answer)
	}
	if answer := markedPlan(t.Context(), d, j, "成片1更安静，成片3的声音更满。"); answer != "之前的那条更安静，最新的那条的声音更满。" {
		t.Error(answer)
	}
	_ = first
}

// What the user made of a video in an editor is a version of it, as 后期 is:
// the next change is made to it, and a drama is joined with it.
func TestAnEditorsWorkIsAtHand(t *testing.T) {
	d := filmProjectOf(t)
	part := d.begin()
	score := d.turn("一段钢琴曲")
	score.Input.Kind, score.Input.Purpose, score.Input.Assets, score.Input.Mix = "mix", "", []string{part}, &core.MixInput{Style: "sound", Sound: &core.SoundTrack{Action: "music"}}
	scored := d.finish(score, 30)
	j := reelTurn(t.Context(), d, d.reelAsk("给它加上字幕"))
	if _, note := d.told(j); !strings.Contains(note, "（配乐后的一版，拼接用它）") || strings.Contains(note, "钢琴曲") {
		t.Fatal(note)
	}
	answer := markedPlan(t.Context(), d, j, strings.Replace(postBlock, `"effects":"雨声"`, `"subtitles":true`, 1))
	if !strings.Contains(answer, `"assets":["`+scored+`"]`) || !strings.Contains(answer, `"steps":["加字幕"]`) {
		t.Fatal(answer)
	}
}

// To judge a video, or to cut it by what is in it, the Agent sees it first.
func TestAVideoIsSeenBeforeItIsJudged(t *testing.T) {
	d := filmProjectOf(t)
	first, last := d.make(0, "一只猫在窗台上看雨。"), d.make(0, "猫跳下窗台。")
	d.reads[first], d.reads[last] = reading(""), reading("3")
	for _, x := range []struct {
		q     string
		seen  []string
		rules bool
	}{
		{"加个钢琴曲", nil, true}, {"看看刚才那条有没有问题", []string{last}, true}, {"太拖了，剪成10秒的精华", []string{last}, true},
		{"只分析一下刚生成的视频怎么样，先别生成", []string{last}, false}, {"帮我看看提示词有没有问题", nil, false}, {"你好", nil, true},
		{"有没有问题", []string{last}, true}, {"再做一条视频，内容讲一只狗，画面要自然", nil, true},
	} {
		d.seen = nil
		j := reelTurn(t.Context(), d, d.reelAsk(x.q))
		if !slices.Equal(d.seen, x.seen) || strings.Contains(d.system(j), "【后期】") != x.rules {
			t.Errorf("%s: %v %+v", x.q, d.seen, reelOf(j))
		}
		if len(x.seen) > 0 && !strings.Contains(d.request(j), "看完整条成片2后的记录") {
			t.Error(x.q, d.request(j))
		}
	}
	// Once something else was said, a bare 有没有问题 may be about that.
	d.seen = nil
	d.save(d.reelAsk("写三个标题"), "1. 猫与雨")
	if reelTurn(t.Context(), d, d.reelAsk("有没有问题")); len(d.seen) > 0 {
		t.Error(d.seen)
	}
}

// An older mini-program, a remake and a project without videos stay as they were.
func TestAReelIsOnlyForWhomItHelps(t *testing.T) {
	d := filmProjectOf(t)
	if j := reelTurn(t.Context(), d, d.reelAsk("你好")); reelOf(j) != nil && reelOf(j).Told {
		t.Error("told of nothing")
	}
	d.make(0, "一只猫在窗台上看雨。")
	if j := reelTurn(t.Context(), d, d.ask("加个字幕")); reelOf(j) != nil || strings.Contains(d.system(j), "【后期】") {
		t.Error("an older mini-program was told of it")
	}
	if answer := markedPlan(t.Context(), d, d.ask("加个字幕"), postBlock); core.HasPostPlan(answer) {
		t.Error("an older mini-program got a plan it cannot show", answer)
	}
	remake := d.reelAsk("把视频1里的女主换成图片1的人")
	if j := reelTurn(t.Context(), d, remake); reelOf(j) != nil && reelOf(j).Told {
		t.Error("a remake was led away")
	}
	// Taking subtitles off an uploaded video generates nothing.
	j := d.reelAsk("把视频1的字幕去掉")
	j.Input.AgentTurn.Editors, j.Input.AgentTurn.EditVideos = []string{"Seedance"}, []string{"视频1"}
	if system := d.system(reelTurn(t.Context(), d, j)); !strings.Contains(system, "【后期】") || strings.Contains(system, "【本轮原片编辑】") {
		t.Error("told to generate it again")
	}
	// The plan of a generation outlives a 后期 in between.
	plan, post := "```plan\n{\"kind\":\"video\",\"prompt\":\"猫在看雨\"}\n```", core.Job{Result: postBlock}
	kept := trim([]core.Job{{Result: plan}, post}, 2000, 0)
	if newestPlan([]core.Job{{Result: plan}, post}) != 0 || kept[0].Result != plan || kept[1].Result != postBlock {
		t.Errorf("%+v", kept)
	}
}

// A mini-program that takes no 后期 (most of those in use) still has a video
// made here watched when the user asks what is in it or what went wrong:
// nothing is planned on it, cut from it or added to the project.
func TestAVideoMadeHereIsLookedAtForAnyMiniProgram(t *testing.T) {
	released := func(d *drama, q string) core.Job {
		j := d.turn(q)
		j.Input.AgentTurn = &core.AgentTurn{Skills: []string{}, Editors: []string{"Seedance 编辑"}, EditVideos: []string{"视频1", "视频2"}}
		return projectTurn(t.Context(), d, j, true)
	}
	for q, looks := range map[string]bool{
		"这个视频怎么样": true, "分析一下视频": true, "视频后半段为什么多了一个女性": true, "视频里的人不像我": true, "视频里的字幕怎么是乱码": true,
		"视频为什么生成失败": false, "视频为什么这么贵": false, "视频怎么下载": false, "视频要15秒": false, "直播怎么做": false, "给视频加字幕": false,
		"看看视频，把最后一帧截出来": true,
	} {
		d := filmProjectOf(t)
		made := d.make(0, "一只猫在窗台上看雨。")
		d.reads[made] = reading("")
		j := released(d, q)
		system, note := d.told(j)
		if r := reelOf(j); (r != nil) != looks || looks != slices.Contains(d.seen, made) || looks != strings.Contains(note, "林晚跑到桥下") {
			t.Errorf("%s: %v %s", q, d.seen, note)
		} else if r != nil && (r.Told || r.Still != nil || len(d.cut) > 0) || strings.Contains(system, "【后期】") {
			t.Errorf("%s: more than a look: %+v %v", q, r, d.cut)
		}
	}
	// Of the user's own video it is told from the note kept, and no made one is read for it.
	d := filmProjectOf(t)
	d.save(d.turn("分析这个视频", "source"), "店里在卖面。")
	made := d.make(0, "一只猫在窗台上看雨。")
	d.reads[made] = reading("")
	if j := released(d, "分析我上传的视频"); reelOf(j) != nil || len(d.seen) > 0 || !j.Input.AgentTurn.Meant.Open() {
		t.Error(d.seen, j.Input.Prompt)
	}
	// Without a video made here there is nothing to look at.
	if j := released(filmProjectOf(t), "这个视频怎么样"); reelOf(j) != nil {
		t.Error("no video was made")
	}
}
