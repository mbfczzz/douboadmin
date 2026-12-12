package api

import (
	"doubo/server/internal/arkvideo"
	"doubo/server/internal/core"
	"doubo/server/internal/provider"
	"encoding/json"
	"strings"
	"testing"
)

func TestVideoSubtitlePrefixOnQuoteAndSubmission(t *testing.T) {
	a, user, _ := setup(t)
	model := core.Model{ID: "sub-test", Key: "video-test", Kind: "video", Available: true, Published: true,
		Resolutions: []string{"720p"}, Ratios: []string{"9:16"}, Durations: []int{5}, Modes: []string{"t2v"}}
	if _, err := a.Store.Put(t.Context(), "models", core.Record{ID: model.ID, Data: core.Data(model)}, 0); err != nil {
		t.Fatal(err)
	}
	in := core.JobInput{Kind: "video", Model: model.ID, Resolution: "720p", Ratio: "9:16", Duration: 5, Prompt: "两个人聊天，不添加字幕。"}
	if w := call(a, "POST", "/api/jobs/quote", user, "", in); w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	const prefix = "【画面文字限制】全程保持纯净的实拍画面。所有人物对白、旁白、解说及口播仅通过音频呈现，人物自然对口型。画面中不显示任何对白字幕、语音转写文字、解说字幕、动态花字或文字贴纸。参考视频中已有的字幕和文字叠层必须移除，不继承、不复刻。保留真实场景及商品包装本身的文字。"
	want := prefix + "\n" + in.Prompt
	var job core.Job
	for _, code := range []int{202, 200} {
		w := call(a, "POST", "/api/jobs", user, "subtitle-regression", in)
		if w.Code != code || json.Unmarshal(w.Body.Bytes(), &job) != nil || job.Input.Prompt != want {
			t.Fatalf("submit: %d %s", w.Code, w.Body.String())
		}
	}
	_, relay, err := provider.Request(job.Input, model.Key, nil)
	if err != nil || relay["prompt"] != want {
		t.Fatal("relay payload", err, relay)
	}
	ark, err := arkvideo.Body("doubao-seedance-2-0-260128", job.Input, nil)
	if err != nil || ark["content"].([]any)[0].(map[string]any)["text"] != want {
		t.Fatal("ark payload", err, ark)
	}
	model.Settings.MaxPromptChars = len([]rune(want)) - 1
	if _, err := a.Store.Put(t.Context(), "models", core.Record{ID: model.ID, Data: core.Data(model)}, 1); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{"/api/jobs/quote", "/api/jobs"} {
		w := call(a, "POST", path, user, "subtitle-over-limit", in)
		if w.Code != 400 || !strings.Contains(w.Body.String(), "无字幕约束") {
			t.Fatalf("%s: %d %s", path, w.Code, w.Body.String())
		}
	}
}
