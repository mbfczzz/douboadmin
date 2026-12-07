package api

import (
	"doubo/server/internal/core"
	"doubo/server/internal/speech"
	"doubo/server/internal/vision"
	"encoding/json"
	"strings"
	"testing"
)

// 按文案配画面 is offered once 视频理解 and a chat model are set up; it needs
// the script and never goes with 语音转文字.
func TestArrangingIsOfferedAndChecked(t *testing.T) {
	a, user := mixFixture(t, true)
	arrange := func(edit func(*core.JobInput)) core.JobInput {
		return mixInput(func(in *core.JobInput) {
			in.Mix.Arrange = true
			if edit != nil {
				edit(in)
			}
		})
	}
	if w := call(a, "POST", "/api/jobs/quote", user, "", arrange(nil)); w.Code != 400 || !strings.Contains(w.Body.String(), "按文案配画面暂不可用") {
		t.Fatal(w.Code, w.Body.String())
	}
	a.Vision, a.ChatReady, a.Speech = &vision.Client{BaseURL: "http://vision.test", Key: "k", Model: "m"}, true, &speech.Client{Key: "k"}
	var cfg struct{ Arrange bool }
	if _ = json.Unmarshal(call(a, "GET", "/api/mix/config", "", "", nil).Body.Bytes(), &cfg); !cfg.Arrange {
		t.Fatal("not offered")
	}
	if w := call(a, "POST", "/api/jobs/quote", user, "", arrange(nil)); w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	for want, edit := range map[string]func(*core.JobInput){
		"需要填写文案": func(in *core.JobInput) { in.Prompt, in.Mix.Narration, in.Mix.Captions = "", false, false },
		"不能与语音转文字同时使用": func(in *core.JobInput) {
			in.Mix.Narration, in.Mix.KeepOriginalAudio, in.Mix.Transcribe = false, true, true
		},
	} {
		if w := call(a, "POST", "/api/jobs/quote", user, "", arrange(edit)); w.Code != 400 || !strings.Contains(w.Body.String(), want) {
			t.Fatal(want, w.Code, w.Body.String())
		}
	}
}
