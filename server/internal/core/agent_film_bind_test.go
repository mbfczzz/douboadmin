package core

import (
	"strings"
	"testing"
)

func bound(t *testing.T, m AgentMemory, s *FilmStep, q string, fields map[string]any) (prompt string, plan map[string]any) {
	t.Helper()
	if fields["kind"] == nil {
		fields["kind"] = "video"
	}
	in := filmInput(q, s)
	reply := filmReply(fields)
	if got := m.PlannedPart(reply, in); got != s.Part {
		t.Fatalf("%s: taken for part %d", q, got)
	}
	plan = planFields(t, m.BindFilm(reply, in, filmHave))
	prompt, _ = plan["prompt"].(string)
	return prompt, plan
}

// Whatever the chat model wrote, the next part starts from the end of the
// one before, and nothing else is called its first frame.
func TestThePartStartsWhereTheLastOneEnded(t *testing.T) {
	step := func(change func(*FilmStep)) *FilmStep {
		s := partTwo()
		if change != nil {
			change(s)
		}
		return s
	}
	later := step(func(s *FilmStep) { s.Part, s.Frame, s.Tails = 3, "图片3", []string{"图片2", "图片3"} })
	for _, c := range []struct {
		name, q string
		step    *FilmStep
		prompt  string
		want    string // the first row
	}{
		{"said rightly", "接着拍", step(nil), "【衔接】以@图片2为首帧，林晚从回头的姿势跑出去。\n她追到街角。", "【衔接】以@图片2为首帧，林晚从回头的姿势跑出去。"},
		{"in its own words", "接着拍", step(nil), "以@图片2为首帧，林晚（@图片1）跑出去。", "以@图片2为首帧，林晚（@图片1）跑出去。"},
		{"forgotten", "接着拍", step(nil), "她追到街角，扶着墙喘气。", "【衔接】以@图片2为首帧，从画面中人物当前的姿势、位置、朝向和光线接着往下演，不重复上一段的动作和台词。"},
		{"the lead's portrait instead", "接着拍", step(nil), "【衔接】以@图片1为首帧，林晚跑出去。\n她追到街角。", "【衔接】以@图片2为首帧，林晚跑出去。"},
		{"the last part's picture copied", "接着拍", later, "【衔接】以@图片2为首帧，她推开门。\n沿用@图片2里的衣服。", "【衔接】以@图片3为首帧，她推开门。"},
		{"no picture in the row", "接着拍", step(nil), "【衔接】林晚从回头的姿势跑出去。\n她追到街角。", "【衔接】以@图片2为首帧，林晚从回头的姿势跑出去。"},
		{"another place", "接着拍", step(nil), "【约束】全片写实。\n第二天清晨，她走进医院。", "【衔接】人物的长相、发型和服装沿用@图片2，场景按下面描述。"},
		{"written the old way", "接着拍", step(nil), "从首帧@图片1开始。她追到街角。", "【衔接】以@图片2为首帧，从画面中人物当前的姿势、位置、朝向和光线接着往下演，不重复上一段的动作和台词。"},
		{"the user's own first frame", "用@图片3做首帧接着拍", step(nil), "以@图片3为首帧，她推开门。", "以@图片3为首帧，她推开门。"},
	} {
		prompt, _ := bound(t, filmMemory(), c.step, c.q, map[string]any{"prompt": c.prompt})
		first, rest, _ := strings.Cut(prompt, "\n")
		if first != c.want {
			t.Errorf("%s: %q", c.name, prompt)
		}
		if firsts := MaterialRoles(prompt)["首帧"]; len(firsts) > 1 || c.step.Part == 3 && strings.Contains(rest, "图片2") {
			t.Errorf("%s: a second first frame in %q", c.name, prompt)
		}
	}
	// Nothing to start from: the end of some other part is not used instead.
	first := &FilmStep{Part: 1, Tails: []string{"图片2"}, Lengths: []int{30}}
	if prompt, _ := bound(t, filmMemory(), first, "第一段重新写", map[string]any{"prompt": "【衔接】以@图片2为首帧，她回头。\n雨夜，林晚（@图片1）站在路灯下。", "part": 1}); prompt != "雨夜，林晚（@图片1）站在路灯下。" {
		t.Fatalf("%q", prompt)
	}
	if prompt, _ := bound(t, filmMemory(), first, "第一段重新写", map[string]any{"prompt": "【衔接】以@图片3为首帧，她回头。\n林晚（@图片1）站在路灯下。", "part": 1}); !strings.HasPrefix(prompt, "【衔接】以@图片3为首帧") {
		t.Fatalf("the user's own picture was dropped: %q", prompt)
	}
}

func TestTheCastKeepsItsPictures(t *testing.T) {
	m := filmMemory()
	s := partTwo()
	s.Portraits = map[string]string{"陈默": "图片3"}
	prompt, plan := bound(t, m, s, "接着拍", map[string]any{"prompt": "【衔接】以@图片2为首帧，林晚追出去。\n陈默拉住她。"})
	if want := "【人物】林晚的长相和发型以@图片1为准，陈默的长相和发型以@图片3为准。"; strings.Split(prompt, "\n")[1] != want {
		t.Fatalf("%q", prompt)
	}
	cast := plan["film"].(map[string]any)["cast"].([]any)
	if cast[1].(map[string]any)["image"] != "图片3" {
		t.Fatalf("%v", cast)
	}
	// Said already, or not in this part: nothing is added.
	if prompt, _ = bound(t, m, s, "接着拍", map[string]any{"prompt": "【衔接】以@图片2为首帧，林晚（@图片1）追出去。"}); strings.Contains(prompt, "【人物】") {
		t.Fatalf("%q", prompt)
	}
	// The end of a part is no picture of a person, whatever the model wrote.
	film := map[string]any{"title": "雨夜来电", "cast": []any{map[string]any{"name": "林晚", "image": "图片2"}}, "parts": []any{map[string]any{"title": "雨夜", "story": "不变"}, map[string]any{"title": "追赶", "story": "不变"}}}
	if _, plan = bound(t, m, s, "接着拍", map[string]any{"prompt": "林晚追出去。", "part": 2, "film": film}); plan["film"].(map[string]any)["cast"].([]any)[0].(map[string]any)["image"] != nil {
		t.Fatalf("%v", plan["film"])
	}
	m.WithoutImage = true
	if prompt, _ = bound(t, m, s, "接着拍", map[string]any{"prompt": "林晚追出去。"}); strings.Contains(prompt, "图片1") {
		t.Fatalf("pictures the user excluded came back: %q", prompt)
	}
}

func TestAPartKeepsTheSettings(t *testing.T) {
	_, plan := bound(t, filmMemory(), partTwo(), "接着拍", map[string]any{"prompt": "她追出去。", "ratio": "16:9", "resolution": "1080p", "duration": 15})
	if plan["ratio"] != "9:16" || plan["resolution"] != "720p" || plan["duration"] != 15.0 || plan["part"] != 2.0 || plan["from"] != "video1" {
		t.Fatalf("%v", plan)
	}
	if parts := plan["film"].(map[string]any)["parts"].([]any); len(parts) != 6 || parts[1].(map[string]any)["seconds"] != 15.0 {
		t.Fatalf("%v", parts)
	}
	if _, plan = bound(t, filmMemory(), partTwo(), "接着拍，改成横屏1080p", map[string]any{"prompt": "她追出去。", "ratio": "16:9", "resolution": "1080p"}); plan["ratio"] != "16:9" || plan["resolution"] != "1080p" {
		t.Fatalf("%v", plan)
	}
	// Only the words of a pending plan change: its length does not.
	m := filmMemory()
	m.Draft = MemoryWork{JobID: "c", Kind: "video", Part: 2, Prompt: "她追出去。", Duration: 30, Ratio: "9:16", Resolution: "720p"}
	if _, plan = bound(t, m, partTwo(), "台词改短一点", map[string]any{"prompt": "林晚追出去。", "duration": 10, "part": 2}); plan["duration"] != 30.0 {
		t.Fatalf("%v", plan["duration"])
	}
	if _, plan = bound(t, m, partTwo(), "这段改成10秒", map[string]any{"prompt": "林晚追出去。", "duration": 10, "part": 2}); plan["duration"] != 10.0 {
		t.Fatalf("%v", plan["duration"])
	}
	m.Subtitle = -1
	if prompt, _ := bound(t, m, partTwo(), "接着拍", map[string]any{"prompt": "林晚追出去。"}); !strings.HasPrefix(prompt, noSubtitlePrefix+"\n【衔接】以@图片2为首帧") {
		t.Fatalf("%q", prompt)
	}
	// The whole drama in one plan is asked for again, never made shorter.
	whole := filmReply(map[string]any{"kind": "video", "prompt": "整部剧", "duration": 180, "part": 1})
	if got := (AgentMemory{}).BindFilm(whole, filmInput("做一个3分钟的短剧", &FilmStep{Part: 1, Lengths: []int{15, 30}}), filmHave); strings.Contains(got, "```") || !strings.Contains(got, "30 秒") {
		t.Fatalf("%s", got)
	}
}

// Going on from a video that was no part of a drama makes it the first.
func TestAnyVideoCanBeGoneOnFrom(t *testing.T) {
	s := partTwo()
	_, plan := bound(t, AgentMemory{}, s, "再生成一个30s的，接着上一个", map[string]any{"prompt": "她追出去。", "title": "追赶", "duration": 30})
	parts := plan["film"].(map[string]any)["parts"].([]any)
	if len(parts) != 2 || parts[0].(map[string]any)["title"] != "雨夜" || parts[1].(map[string]any)["title"] != "追赶" || plan["from"] != "video1" {
		t.Fatalf("%v", plan)
	}
	var m AgentMemory
	m.Observe(Job{ID: "c", Result: filmReply(plan), Input: JobInput{Kind: "chat", Purpose: "agent", Prompt: "再生成一个30s的，接着上一个"}}, map[string]string{"tail": "图片2"})
	if m.Video(1) != "video1" || m.NextPart("接着拍下一段") != 3 {
		t.Fatalf("%+v", m)
	}
}

func TestAPartWithNoPictureSaysSo(t *testing.T) {
	for before, want := range map[string]string{FilmMade: "截帧", FilmRunning: "接着拍", FilmDraft: "接着拍", FilmMissing: "接着拍"} {
		s := partTwo()
		s.Before, s.Frame, s.Tails = before, "", nil
		in := filmInput("先把第二段写出来", s)
		got := filmMemory().BindFilm(filmReply(map[string]any{"kind": "video", "prompt": "她追出去。", "part": 2}), in, filmHave)
		head, _, _ := strings.Cut(got, "```")
		if !strings.Contains(head, want) || planFields(t, got)["from"] != nil {
			t.Errorf("%s: %s", before, got)
		}
	}
	s := partTwo()
	s.Apart, s.Frame = true, ""
	if head, _, _ := strings.Cut(filmMemory().BindFilm(filmReply(map[string]any{"kind": "video", "prompt": "清晨。", "part": 2}), filmInput("第二段重新开场", s), filmHave), "```"); strings.TrimSpace(head) != "好的。" {
		t.Fatalf("%s", head)
	}
}
