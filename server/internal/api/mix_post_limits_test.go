package api

import (
	"doubo/server/internal/core"
	"doubo/server/internal/vision"
	"encoding/json"
	"strings"
	"testing"
)

// What 后期 cannot take is said before any points are held: in the user's
// words, whatever sent it.
func TestAPostJobSaysWhatIsWrongWithIt(t *testing.T) {
	a, user := mixFixture(t, true)
	ctx := t.Context()
	row, _ := a.Store.Get(ctx, "assets", "clip")
	big := map[string]any{"key": "u/b.mp4", "type": "video/mp4", "duration": 9, "size": vision.FileLimit + 1}
	if _, err := a.Store.Put(ctx, "assets", core.Record{ID: "big", Owner: row.Owner, Data: core.Data(big)}, 0); err != nil {
		t.Fatal(err)
	}
	many := make([]string, core.MaxPostVideos+1)
	for i := range many {
		many[i] = "clip"
	}
	faster := func(in *core.JobInput) { in.Mix.Post.Speed = 2 }
	lines := make([]core.PostLine, core.MaxPostLines+1)
	for i := range lines {
		lines[i] = core.PostLine{Text: "字", At: float64(i) / 100, To: float64(i)/100 + 0.005}
	}
	for want, edit := range map[string]func(*core.JobInput){
		"请选择 1 至 30 条视频": func(in *core.JobInput) { in.Assets = many },
		"请选择 1 至":        func(in *core.JobInput) { in.Assets = nil },
		"请选择字幕样式":        func(in *core.JobInput) { faster(in); in.Mix.CaptionStyle = "neon" },
		"请重新选择背景音乐":      func(in *core.JobInput) { faster(in); in.Mix.Music = "song" },
		"第 1 条视频太大，去不了字幕，请压缩后再试": func(in *core.JobInput) { in.Assets, in.Mix.Post.Erase = []string{"big"}, true },
		"旁白太长，13 秒最多读 68 字，请精简":  func(in *core.JobInput) { in.Mix.Post.Narration = strings.Repeat("很", 69) },
		"内容里有无法识别的字符":            func(in *core.JobInput) { in.Mix.Post.Title = "片\x00名" },
		"片名最多":                   func(in *core.JobInput) { in.Mix.Post.Title = strings.Repeat("名", core.MaxPostTitle+1) },
		"音效要求最多":                 func(in *core.JobInput) { in.Mix.Post.Effects = strings.Repeat("雨", core.MaxPostNote+1) },
		"字幕最多 300 句，请精简":         func(in *core.JobInput) { in.Mix.Post.Subtitles = &core.PostSubtitles{Lines: lines} },
		"不支持这种转场": func(in *core.JobInput) {
			in.Mix.Post.Clips, in.Mix.Post.Joint = []core.PostClip{{From: 0, To: 4}, {From: 6, To: 10}}, "spin"
		},
		"请选择保留人声、去掉人声或去掉原声": func(in *core.JobInput) { in.Mix.Post.Voice = "loud" },
		"字幕的位置或字号不对": func(in *core.JobInput) {
			in.Mix.Post.Subtitles = &core.PostSubtitles{Position: "left", Lines: []core.PostLine{{Text: "你好", At: 0, To: 2}}}
		},
	} {
		if w := call(a, "POST", "/api/jobs/quote", user, "", postInput(edit)); w.Code != 400 || !strings.Contains(w.Body.String(), want) {
			t.Error(want, w.Code, w.Body.String())
		}
	}
	// The voice model reads no more than it is set to: a 旁白 over that is said to be too long, not sent to fail.
	read := postInput(func(in *core.JobInput) {
		in.Mix.Post.Narration, in.Voice = "很久很久以前，山里有一座庙。", "温柔女声"
	})
	if w := call(a, "POST", "/api/jobs/quote", user, "", read); w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	old, _ := a.Store.Get(ctx, "models", "tts")
	var tts core.Model
	if err := json.Unmarshal(old.Data, &tts); err != nil {
		t.Fatal(err)
	}
	tts.Settings.MaxPromptChars = 10
	if _, err := a.Store.Put(ctx, "models", core.Record{ID: "tts", Data: core.Data(tts)}, old.Version); err != nil {
		t.Fatal(err)
	}
	if w := call(a, "POST", "/api/jobs/quote", user, "", read); w.Code != 400 || !strings.Contains(w.Body.String(), "旁白太长，请精简后再试") {
		t.Error(w.Code, w.Body.String())
	}
	// With no voice model on sale the sound model reads it, in a voice described in a sentence: no more than one.
	old, _ = a.Store.Get(ctx, "models", "tts")
	tts.Published = false
	if _, err := a.Store.Put(ctx, "models", core.Record{ID: "tts", Data: core.Data(tts)}, old.Version); err != nil {
		t.Fatal(err)
	}
	putSound(t, a, 3)
	for voice, code := range map[string]int{"低沉的男声": 200, "": 200, "温柔\n女声": 400, "他说“你好”的声音": 400, strings.Repeat("很", 41): 400} {
		described := postInput(func(in *core.JobInput) {
			in.Mix.Post.Narration, in.Voice = "很久很久以前，山里有一座庙。", voice
		})
		w := call(a, "POST", "/api/jobs/quote", user, "", described)
		if w.Code != code || code == 400 && !strings.Contains(w.Body.String(), "旁白的声音请用一句话描述") {
			t.Errorf("%q: %d %s", voice, w.Code, w.Body.String())
		}
	}
}
