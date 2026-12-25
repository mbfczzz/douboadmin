package core

import (
	"encoding/json"
	"testing"
	"time"
)

// project is a drama of six parts with the first made and the second's plan
// waiting, beside a video and two pictures of another work.
type project struct {
	AgentMemory
	names map[string]string
	at    time.Time
}

func twoWorks() *project {
	p := &project{names: map[string]string{"lead": "图片1", "tail": "图片2", "actor": "图片3", "other": "图片4", "mine": "视频1", "yours": "视频2"}, at: time.Now().Add(-time.Hour)}
	p.say("做一个3分钟的短剧，不要字幕", p.part(1, "雨夜，林晚站在路灯下"), "lead")
	p.make("video", 1, noSubtitlePrefix+"\n雨夜，林晚（@图片1）站在路灯下", "lead")
	p.say("接着拍", p.part(2, "【衔接】以@图片2为首帧，林晚追出去"))
	return p
}

func (p *project) part(n int, prompt string) string {
	return filmReply(map[string]any{"kind": "video", "title": "雨夜", "duration": 30, "ratio": "9:16", "prompt": prompt, "part": n, "film": filmMemory().Film})
}

func (p *project) input(q string, assets ...string) JobInput {
	return JobInput{Kind: "chat", Purpose: "agent", SessionID: "p", Prompt: q, Assets: assets,
		AgentTurn: &AgentTurn{Film: true, Editors: []string{"Seedance 编辑"}, EditVideos: []string{"视频1", "视频2"}}}
}

func (p *project) see(j Job) {
	p.at = p.at.Add(time.Minute)
	j.ID, j.Status, j.CreatedAt = "j"+p.at.Format("150405"), "succeeded", p.at
	p.Observe(j, p.names)
}

func (p *project) say(q, answer string, assets ...string) {
	in := p.input(q, assets...)
	in.AgentTurn = nil // the job is kept without it
	p.see(Job{Input: in, Result: answer})
}

func (p *project) make(kind string, part int, prompt string, assets ...string) {
	p.see(Job{Input: JobInput{Kind: kind, SessionID: "p", Prompt: prompt, Assets: assets, Part: part, Duration: 10, Ratio: "16:9", Resolution: "720p"}})
}

func (p *project) asideOn(q string, assets ...string) bool {
	return p.ForTurn(p.input(q, assets...), p.names).Aside()
}

const swapPlan = "好的。\n```plan\n" + `{"kind":"video","title":"换女主","prompt":"参考@视频2，女主主体替换为@图片3。","editVideo":"@视频2","duration":10,"ratio":"16:9","resolution":"720p","faceReplacement":{"videoMode":"motion","faces":[{"role":"女主","image":"@图片3"}]}}` + "\n```"

func TestAnotherWorkBesideADrama(t *testing.T) {
	p := twoWorks()
	if p.Film == nil || p.Aside() || p.Draft.Part != 2 || p.Video(1) == "" {
		t.Fatalf("%+v", p.AgentMemory)
	}
	for _, q := range []string{"我想把@视频2 的女主替换为@图片3", "把视频2里的女主换成图片3", "复刻@视频2，人物换成@图片3", "参考视频2做一条一样的，女主换成图片3"} {
		if !p.asideOn(q) {
			t.Errorf("%s is another work", q)
		}
	}
	for _, q := range []string{"女主换成图片3的样子", "继续", "下一步", "冲突再强一点", "台词改短一点", "接着视频2往下拍", "把第2段的女主换成图片3", "怎么下载", "不要字幕"} {
		if p.asideOn(q) {
			t.Errorf("%s is of the drama", q)
		}
	}
	// What is said next is of that work, with and without a plan of it.
	p.say("我想把@视频2 的女主替换为@图片3", "告诉我是替换哪位？", "yours", "actor")
	if !p.Aside() || p.Draft.JobID != "" || p.Held.Draft.Part != 2 || p.Film == nil || p.Subtitle != 0 || len(p.Files) != 2 {
		t.Fatalf("%+v", p.AgentMemory)
	}
	aside := []string{"女主是深色长发的那个", "用图片4 里她的正脸试试", "下一步", "继续", "就这样出方案", "可以", "换成图片4", "时长改成8秒", "林晚也不错", "谢谢", "第2个人"}
	for _, q := range aside {
		if !p.asideOn(q) {
			t.Errorf("%s is of the swap", q)
		}
	}
	p.say("女主是深色长发的那个", swapPlan)
	if !p.Aside() || p.Draft.Part != 0 || p.Draft.Edit != "视频2" || p.Settings.Duration != 10 || p.Settings.Ratio != "16:9" {
		t.Fatalf("%+v", p.AgentMemory)
	}
	for _, q := range append(aside, "戴墨镜", "把视频1里的也换成她") {
		if !p.asideOn(q) {
			t.Errorf("with its plan, %s is of the swap", q)
		}
	}
	back := []string{"接着拍", "接着拍下一段", "第2段台词改短一点", "回到短剧", "继续拍短剧", "大纲发我看看", "雨夜来电拍完了吗", "这部剧还剩几段", "再做一个3分钟的短剧"}
	for _, q := range back {
		if p.asideOn(q) {
			t.Errorf("%s is of the drama", q)
		}
	}
	// Taken up again, it stands where it was left, nothing of the other in it.
	m := p.ForTurn(p.input("接着拍"), p.names)
	if m.Draft.Part != 2 || m.Settings != (MemorySpec{30, "9:16", ""}) || m.Subtitle != -1 || m.Files["视频2"] != "" || m.NextPart("接着拍第2段") != 2 {
		t.Fatalf("%+v", m)
	}
	// Made, that work is done: a bare 继续 is of the drama again.
	p.make("video", 0, "参考@视频1，女主主体替换为@图片1。", "yours", "actor")
	if !p.Aside() || p.Confirmed.JobID == "" || len(p.Takes) != 1 {
		t.Fatalf("%+v", p.AgentMemory)
	}
	for q, aside := range map[string]bool{"继续": false, "下一步": false, "林晚换一身衣服": false, "接着拍": false,
		"再来一条": true, "脸还是没换": true, "怎么没有声音": true, "戴墨镜": true, "换成图片4": true, "把视频1里的女主也换成图片3": true} {
		if p.asideOn(q) != aside {
			t.Errorf("after it was made, %s: aside %v", q, !aside)
		}
	}
	p.say("继续", p.part(2, "林晚追出去"))
	if p.Aside() || p.Draft.Part != 2 || p.Video(1) == "" {
		t.Fatalf("%+v", p.AgentMemory)
	}
}

// Whatever the message says, the plan it was answered with tells which work
// it was about, and so does what was made.
func TestAPlanTellsWhichWorkItIs(t *testing.T) {
	advert := filmReply(map[string]any{"kind": "video", "title": "奶茶", "duration": 5, "ratio": "1:1", "prompt": "一杯奶茶"})
	p := twoWorks()
	p.say("帮我做一条奶茶广告", advert)
	if !p.Aside() || p.Draft.Title != "奶茶" || p.Settings.Duration != 5 {
		t.Fatalf("%+v", p.AgentMemory)
	}
	p.make("video", 0, "一杯奶茶")
	if !p.Aside() || len(p.Takes) != 1 || p.Held.Draft.Part != 2 {
		t.Fatalf("%+v", p.AgentMemory)
	}
	p.make("video", 2, "林晚追出去") // confirmed from its older card
	if p.Aside() || p.Video(2) == "" || p.Draft.JobID != "" {
		t.Fatalf("%+v", p.AgentMemory)
	}
	// 后期 is of either: it moves nothing.
	p.see(Job{Input: JobInput{Kind: "mix", SessionID: "p", Assets: []string{p.Video(1)}, Mix: &MixInput{Style: PostStyle, Post: &PostEdit{Clips: []PostClip{{To: 5}}}}}})
	if p.Aside() || p.Take(1).Post == "" {
		t.Fatalf("%+v", p.FilmState)
	}
	// Someone of the cast drawn leaves the drama as it is; a poster does not.
	p.say("先给陈默出一张定妆照", filmReply(map[string]any{"kind": "image", "prompt": "陈默，寸头，黑夹克", "ratio": "3:4", "role": "陈默"}))
	p.make("image", 0, "陈默，寸头，黑夹克")
	if p.Aside() || p.Portraits["陈默"] == "" {
		t.Fatalf("%+v", p.FilmState)
	}
	p.say("帮我做一张奶茶海报", filmReply(map[string]any{"kind": "image", "prompt": "奶茶海报", "ratio": "3:4"}))
	if !p.Aside() || p.Draft.Kind != "image" {
		t.Fatalf("%+v", p.AgentMemory)
	}
}

func TestADramaIsForgottenOnlyWhenAsked(t *testing.T) {
	for _, q := range []string{"重新开始，做一条奶茶广告", "忘掉之前的", "换个主题，做一个3分钟的短剧"} {
		p := twoWorks()
		if m := p.ForTurn(p.input(q), p.names); m.Film != nil || m.Held != nil || len(m.Takes) != 0 {
			t.Errorf("%s: %+v", q, m.FilmState)
		}
		p.say("把@视频2 的女主替换为@图片3", swapPlan, "yours", "actor")
		if m := p.ForTurn(p.input(q), p.names); m.Film != nil || m.Held != nil {
			t.Errorf("aside, %s: %+v", q, m.FilmState)
		}
	}
	for _, q := range []string{"另做一条奶茶广告", "新任务：给这杯奶茶拍广告"} {
		p := twoWorks()
		if m := p.ForTurn(p.input(q), p.names); !m.Aside() || m.Draft.JobID != "" || m.Video(1) == "" {
			t.Errorf("%s: %+v", q, m)
		}
	}
}

// An edited part is that part's new take, and still goes on from where it did.
func TestAnEditedPartIsStillThatPart(t *testing.T) {
	p := twoWorks()
	first := p.Video(1)
	p.make("video", 2, "林晚追出去", "tail")
	p.Takes[1].FilmStart = FilmStart{first, 7}
	p.names["part2"] = "视频3"
	p.names[p.Video(2)] = "视频4"
	p.see(Job{Input: JobInput{Kind: "video", SessionID: "p", Mode: VideoEdit, Prompt: "编辑@视频1，主体替换。", Assets: []string{p.Video(2), "actor"}, Duration: 10}})
	if take := p.Take(2); p.Aside() || take.Video == "" || p.names[take.Video] != "" || take.FilmStart != (FilmStart{first, 7}) {
		t.Fatalf("%+v", p.FilmState)
	}
}

func TestAHeldDramaIsKeptAsItIs(t *testing.T) {
	p := twoWorks()
	was := p.AgentMemory
	p.say("把@视频2 的女主替换为@图片3", swapPlan, "yours", "actor")
	var m AgentMemory
	if data, err := json.Marshal(p.AgentMemory); err != nil || json.Unmarshal(data, &m) != nil || !m.Aside() {
		t.Fatal(err)
	}
	if got, want := string(Data(m.Resumed())), string(Data(was)); got != want {
		t.Fatalf("%s\n%s", got, want)
	}
	if note := m.Note(p.input("加上墨镜"), nil); !containsAny(note, "接着拍") || !containsAny(note, "换女主") || !containsAny(note, "雨夜来电") {
		t.Fatal(note)
	}
	// An older client is told nothing of a drama.
	in := p.input("加上墨镜")
	in.AgentTurn = nil
	if note := m.Note(in, nil); containsAny(note, "雨夜来电") {
		t.Fatal(note)
	}
}
