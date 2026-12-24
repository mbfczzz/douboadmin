package core

import (
	"encoding/json"
	"testing"
	"time"
)

func filmReply(fields map[string]any) string {
	return "好的。\n```plan\n" + string(Data(fields)) + "\n```"
}

func planFields(t *testing.T, reply string) map[string]any {
	t.Helper()
	blocks := planFence.FindAllStringSubmatch(reply, -1)
	if len(blocks) != 1 {
		t.Fatalf("no plan: %s", reply)
	}
	fields := map[string]any{}
	if err := json.Unmarshal([]byte(blocks[0][2]), &fields); err != nil {
		t.Fatal(err)
	}
	return fields
}

// 3 minutes in six parts; the second goes on from 图片2, the end of the first.
func filmMemory() AgentMemory {
	parts := []FilmPart{}
	for _, title := range []string{"雨夜", "追赶", "医院", "真相", "和解", "清晨"} {
		parts = append(parts, FilmPart{title, 30, title + "的故事"})
	}
	m := AgentMemory{FilmState: FilmState{Film: &Film{"雨夜来电", []FilmRole{{"林晚", "短发，米色风衣", "清亮", "图片1"}, {"陈默", "寸头，黑夹克", "", ""}}, parts}}}
	m.take(1, "video1", FilmStart{})
	return m
}

func partTwo() *FilmStep {
	return &FilmStep{Part: 2, Before: FilmMade, Frame: "图片2", Seen: true, From: "video1", Tails: []string{"图片2"}, Lengths: []int{5, 10, 15, 30},
		Last: MemoryWork{JobID: "gen1", Title: "雨夜", Kind: "video", Prompt: "雨夜，林晚站在路灯下回头。", Ratio: "9:16", Resolution: "720p", Duration: 30}}
}

func filmInput(q string, s *FilmStep) JobInput {
	return JobInput{Kind: "chat", Purpose: "agent", SessionID: "p", Prompt: q, AgentTurn: &AgentTurn{Film: true, Step: s}}
}

var filmHave = map[string]bool{"图片1": true, "图片2": true, "图片3": true}

func TestReadFilmAsModelsWriteIt(t *testing.T) {
	f := readFilm(json.RawMessage(`{"title":"雨夜来电","cast":["陈默",{"name":"林晚（女主）","look":"短发","image":"@图片１"},{"role":"母亲","appearance":"白发"}],
		"parts":[{"title":"雨夜","seconds":"30秒","story":"她接到电话"},{"title":"追赶","duration":15,"content":"追出门"},"真相大白",{"seconds":30}]}`))
	if f == nil || len(f.Cast) != 3 || len(f.Parts) != 3 {
		t.Fatalf("%+v", f)
	}
	if f.Cast[0].Name != "陈默" || f.Cast[1] != (FilmRole{"林晚", "短发", "", "图片1"}) || f.Cast[2].Name != "母亲" || f.Cast[2].Look != "白发" {
		t.Fatalf("cast %+v", f.Cast)
	}
	if f.Parts[0].Seconds != 30 || f.Parts[1] != (FilmPart{"追赶", 15, "追出门"}) || f.Parts[2].Story != "真相大白" {
		t.Fatalf("parts %+v", f.Parts)
	}
	for _, raw := range []string{``, `null`, `"长剧"`, `{"parts":[]}`, `[1]`} {
		if readFilm(json.RawMessage(raw)) != nil {
			t.Fatalf("%s is no outline", raw)
		}
	}
}

func TestARewrittenOutlineKeepsWhatItLeavesOut(t *testing.T) {
	m := filmMemory()
	f := readFilm(json.RawMessage(`{"title":"雨夜来电","cast":[{"name":"林晚"}],"parts":[{"title":"雨夜","story":"不变"},{"title":"追赶","seconds":15,"story":"改成在地铁里追"},{"title":"医院","story":"医院…"}]}`))
	f = m.outlineFor(f, partTwo(), MemoryWork{Title: "追赶", Duration: 15}, "第二段改成在地铁里")
	if len(f.Parts) != 6 || f.Parts[0].Story != "雨夜的故事" || f.Parts[0].Seconds != 30 || f.Parts[1].Story != "改成在地铁里追" || f.Parts[1].Seconds != 15 || f.Parts[2].Story != "医院的故事" || f.Parts[5].Title != "清晨" {
		t.Fatalf("%+v", f.Parts)
	}
	if f.Cast[0].Look != "短发，米色风衣" || f.Cast[0].Image != "图片1" {
		t.Fatalf("%+v", f.Cast)
	}
	// Told to be shorter, it is.
	f = readFilm(json.RawMessage(`{"title":"雨夜来电","parts":[{"title":"雨夜","story":"不变"},{"title":"真相","story":"真相大白"}]}`))
	if f = m.outlineFor(f, partTwo(), MemoryWork{}, "缩短成两段"); len(f.Parts) != 2 || f.Cast[0].Name != "林晚" {
		t.Fatalf("%+v", f)
	}
	// Only this part was written again.
	f = readFilm(json.RawMessage(`{"title":"雨夜来电","parts":[{"title":"地铁","seconds":15,"story":"在地铁里追"}]}`))
	if f = m.outlineFor(f, partTwo(), MemoryWork{Duration: 15}, "换到地铁里"); len(f.Parts) != 6 || f.Parts[1] != (FilmPart{"地铁", 15, "在地铁里追"}) || f.Parts[0].Title != "雨夜" {
		t.Fatalf("%+v", f.Parts)
	}
	if len(m.Film.Parts) != 6 || m.Film.Parts[1].Title != "追赶" {
		t.Fatal("the remembered outline was changed in place")
	}
}

func TestPlannedPart(t *testing.T) {
	m := filmMemory()
	in := func(q string) JobInput { return filmInput(q, partTwo()) }
	plan := func(prompt string, more ...any) string {
		fields := map[string]any{"kind": "video", "prompt": prompt}
		for i := 0; i < len(more); i += 2 {
			fields[more[i].(string)] = more[i+1]
		}
		return filmReply(fields)
	}
	other := map[string]any{"title": "咖啡馆", "cast": []any{"小周"}, "parts": []any{map[string]any{"title": "开门", "story": "开门"}}}
	for _, c := range []struct {
		name, reply, q string
		want           int
	}{
		{"told", plan("雨中追赶", "part", 2), "接着拍", 2},
		{"the message wins", plan("雨中追赶", "part", 1), "接着拍第2段", 2},
		{"another part by its content", plan("真相", "part", "4"), "真相大白那里重新写", 4},
		{"no part, but asked for", plan("雨中追赶"), "接着拍", 2},
		{"no part, its people", plan("林晚追出门外"), "她追出去", 2},
		{"no part, its picture", plan("以@图片2为首帧，她追出去"), "她追出去", 2},
		{"another work", plan("一杯奶茶放在桌上，阳光照进来"), "再做一条15秒的奶茶广告", 0},
		{"a picture", filmReply(map[string]any{"kind": "image", "prompt": "林晚的定妆照", "role": "林晚"}), "先给林晚出一张定妆照", 0},
		{"a new drama", plan("小周推开咖啡馆的门", "part", 2, "film", other), "再拍一个2分钟的咖啡馆爱情故事", 1},
		{"no plan", "第二段讲她追出门。", "第二段讲什么", 0},
	} {
		if got := m.PlannedPart(c.reply, in(c.q)); got != c.want {
			t.Errorf("%s: part %d, want %d", c.name, got, c.want)
		}
	}
	first := filmInput("做一个3分钟的短剧", &FilmStep{Part: 1, Lengths: []int{30}})
	if got := (AgentMemory{}).PlannedPart(plan("雨夜"), first); got != 1 {
		t.Fatalf("a first part that says no number: %d", got)
	}
}

func TestMemoryFollowsADrama(t *testing.T) {
	names := map[string]string{"cast": "图片1", "tail": "图片2"}
	at := time.Now().Add(-time.Hour)
	job := func(id, kind, q, result string, part int, assets ...string) Job {
		at = at.Add(time.Minute)
		return Job{ID: id, Status: "succeeded", CreatedAt: at, Result: result, Input: JobInput{Kind: kind, Purpose: map[string]string{"chat": "agent"}[kind], SessionID: "p", Prompt: q, Assets: assets, Part: part, Duration: 30, Ratio: "9:16", Resolution: "720p"}}
	}
	film := filmMemory().Film
	one := filmReply(map[string]any{"kind": "video", "title": "雨夜", "duration": 30, "ratio": "9:16", "prompt": "雨夜，林晚（@图片1）站在路灯下", "part": 1, "film": film})
	two := filmReply(map[string]any{"kind": "video", "title": "追赶", "duration": 15, "ratio": "9:16", "prompt": "【衔接】以@图片2为首帧，林晚追出去", "part": 2, "film": film, "from": ResultID("gen1")})
	var m AgentMemory
	see := func(jobs ...Job) {
		for _, j := range jobs {
			m.Observe(j, names)
		}
	}
	see(job("c1", "chat", "做一个3分钟的短剧，不要字幕", one, 0, "cast"))
	if m.Film == nil || len(m.Film.Parts) != 6 || m.Draft.Part != 1 || m.Settings.Duration != 30 || m.NextPart("开始吧") != 1 {
		t.Fatalf("after the outline: %+v", m)
	}
	see(job("gen1", "video", noSubtitlePrefix+"\n雨夜，林晚（@图片1）站在路灯下", "", 1, "cast"))
	if m.Video(1) != ResultID("gen1") || m.NextPart("接着拍") != 2 || m.Draft.JobID != "" {
		t.Fatalf("after the first part: %+v", m.FilmState)
	}
	see(job("c2", "chat", "下一段", two, 0))
	if m.Draft.Part != 2 || m.Draft.From != ResultID("gen1") || m.Settings.Duration != 15 || m.Subtitle != -1 || m.NextPart("接着拍下一段") != 3 {
		t.Fatalf("after the second plan: %+v", m)
	}
	// A picture of the lead between two parts leaves the drama as it was.
	see(job("c3", "chat", "先给陈默出一张定妆照", filmReply(map[string]any{"kind": "image", "prompt": "陈默，寸头，黑夹克", "ratio": "3:4", "role": "陈默"}), 0),
		job("img", "image", "陈默，寸头，黑夹克", "", 0))
	if m.Film == nil || m.Portraits["陈默"] != "img" || m.NextPart("接着拍") != 2 {
		t.Fatalf("after a portrait: %+v", m.FilmState)
	}
	// An older client's generation carries no part: the pending plan tells it.
	see(job("c4", "chat", "接着拍第2段", two, 0), job("gen2", "video", "【衔接】以@图片1为首帧，林晚追出去", "", 0, "tail"))
	if m.Video(2) != ResultID("gen2") || m.NextPart("接着拍") != 3 {
		t.Fatalf("after the second part: %+v", m.FilmState)
	}
	// The first part made again: the second goes on from the new one.
	see(job("gen3", "video", "雨夜，林晚（@图片1）站在路灯下", "", 1, "cast"))
	if m.Video(1) != ResultID("gen3") || !m.outdated(2) || m.NextPart("接着拍") != 2 {
		t.Fatalf("after the first again: %+v", m.FilmState)
	}
	// Another video of the project is no part of it.
	see(job("gen4", "video", "一杯奶茶", "", 0))
	if len(m.Takes) != 2 {
		t.Fatalf("%+v", m.Takes)
	}
	see(job("c5", "chat", "重新开始，做一条奶茶广告", filmReply(map[string]any{"kind": "video", "prompt": "一杯奶茶"}), 0))
	if m.Film != nil || len(m.Takes) != 0 {
		t.Fatalf("a new start forgets it: %+v", m.FilmState)
	}
}
