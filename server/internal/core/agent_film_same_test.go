package core

import (
	"strings"
	"testing"
)

// The rows that hold for the whole drama are the same in every part, word for
// word, whatever the chat model made of them.
func TestTheRowsOfADramaStayTheSame(t *testing.T) {
	const (
		rules  = "【约束】人物长相、发型、服装全程一致，画面写实。"
		people = "【主体】林晚（@图片1），短发，米色风衣，左眉有一颗痣。"
	)
	step := func() *FilmStep {
		s := partTwo()
		s.Last.Prompt = rules + "\n【规格】9:16，30秒。\n" + people + "\n雨夜，她站在路灯下。"
		return s
	}
	write := func(rows ...string) map[string]any {
		return map[string]any{"prompt": "【衔接】以@图片2为首帧，她跑出去。\n" + strings.Join(rows, "\n") + "\n她追到街角。", "duration": 15, "part": 2}
	}
	drifted := write("【约束】全程写实风格。", "【规格】16:9，30 秒。", "【主体】林晚（@图片1），齐耳短发，卡其色大衣。")
	prompt, _ := bound(t, filmMemory(), step(), "接着拍", drifted)
	if !strings.Contains(prompt, rules+"\n【规格】9:16，15秒。\n"+people+"\n她追到街角。") {
		t.Fatalf("%q", prompt)
	}
	if prompt, _ = bound(t, filmMemory(), step(), "接着拍", write()); !strings.Contains(prompt, rules) || strings.Contains(prompt, people) {
		t.Fatalf("%q", prompt)
	}
	for q, want := range map[string]string{"接着拍，画风改成动漫": "【约束】全程写实风格。", "接着拍，她换了一件红裙子": "卡其色大衣", "接着拍，不要字幕": "【约束】全程写实风格。"} {
		if prompt, _ = bound(t, filmMemory(), step(), q, drifted); !strings.Contains(prompt, want) {
			t.Errorf("%s: %q", q, prompt)
		}
	}
	// Someone new comes in, or the story has her change: the row is the new one.
	for _, row := range []string{"【主体】林晚（@图片1），短发；陈默，黑色夹克。", "【主体】林晚（@图片1），换上白色病号服。", "【主体】林晚（@图片1），短发；撑伞的人（@图片3）。"} {
		if prompt, _ = bound(t, filmMemory(), step(), "接着拍", write(row)); !strings.Contains(prompt, row) {
			t.Errorf("%q", prompt)
		}
	}
	// What was changed in this part's own plan is not taken back.
	m := filmMemory()
	m.Draft = MemoryWork{JobID: "c", Kind: "video", Part: 2, Duration: 15, Ratio: "9:16", Prompt: "【约束】黑白画面，全程一致。\n" + people + "\n她追到街角。"}
	if prompt, _ = bound(t, m, step(), "台词短一点", drifted); !strings.Contains(prompt, "【约束】黑白画面，全程一致。") || !strings.Contains(prompt, people) {
		t.Fatalf("%q", prompt)
	}
}

func TestAFinishedDramaIsPutTogether(t *testing.T) {
	m, s := wholeFilm(), partTwo()
	s.Part = len(m.Film.Parts) + 1
	if note := m.filmNote(s, filmInput("然后呢", s), nil); !strings.Contains(note, "都生成好了") || !strings.Contains(note, "拼成完整一部") {
		t.Fatal(note)
	}
	m, s = filmMemory(), partTwo()
	s.At, s.Watched = 12.5, "0–6秒 她推开门\n结尾：她回头"
	note := m.filmNote(s, filmInput("接着拍", s), nil)
	if !strings.Contains(note, "它第 12.5 秒的画面最适合往下接") || !strings.Contains(note, "她推开门") || !strings.Contains(note, "已经演过、说过的不重复") {
		t.Fatal(note)
	}
	// Subtitles put on afterwards are not in the picture it goes on from: the user is not sent to take them off.
	// Only ones burned into that very picture are spoken of.
	if !strings.Contains(note, "不要让用户先去字幕") || strings.Contains(note, "提醒用户") {
		t.Fatal(note)
	}
	s.Captioned = true
	if note = m.filmNote(s, filmInput("接着拍", s), nil); !strings.Contains(note, "有烧录的字幕") || !strings.Contains(note, "可以先说「去字幕」") || strings.Contains(note, "不要让用户先去字幕") {
		t.Fatal(note)
	}
	s.Captioned = false
	if again := m.BindFilm(filmReply(map[string]any{"kind": "video", "prompt": "她追出去。", "part": 2, "startAt": 9}), filmInput("接着拍", s), filmHave); !strings.Contains(again, `"fromAt":12.5`) || strings.Contains(again, "startAt") || PlannedStart(filmReply(map[string]any{"prompt": "x", "startAt": "9秒"})) != 9 {
		t.Fatal(again)
	}
	if kept := WithoutFilm(filmReply(map[string]any{"prompt": "她追出去。", "film": map[string]any{}, "from": "video1", "fromAt": 12.5})); strings.Contains(kept, "from") {
		t.Fatal(kept)
	}
}
