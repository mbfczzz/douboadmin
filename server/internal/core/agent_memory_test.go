package core

import (
	"encoding/json"
	"strings"
	"testing"
)

func draftMemory() AgentMemory {
	return AgentMemory{Files: map[string]string{"视频2": "v", "图片12": "p", "音频3": "a"},
		Draft:    MemoryWork{JobID: "draft", Kind: "video", Prompt: "人物参考@图片12。配乐用@音频3。参考@视频2的运镜。"},
		Settings: MemorySpec{15, "9:16", "720p"}, Subtitle: -1}
}

func revisedMemoryPlan(m AgentMemory, q, body string) string {
	reply := "```plan\n" + body + "\n```"
	return m.RestorePlan(reply, JobInput{Kind: "chat", SessionID: "s", Prompt: q}, q)
}

func TestMemorySettingsAndChangedInstructions(t *testing.T) {
	m := draftMemory()
	const draft = `{"kind":"video","duration":5,"prompt":"近景，人物看向窗外。","extra":true}`
	for _, tc := range []struct {
		question   string
		seconds    int
		ratio, res string
		subtitles  bool
	}{
		{"把开头调整到2秒，其他不变", 15, "9:16", "720p", false},
		{"继续，时长改为8秒，横屏，改成1080p，保留字幕", 8, "16:9", "1080p", true},
		{"按这个生成", 15, "9:16", "720p", false},
		{"生成吧", 15, "9:16", "720p", false},
	} {
		reply := revisedMemoryPlan(m, tc.question, draft)
		var got struct {
			Prompt, Ratio, Resolution string
			Duration                  int
			Extra                     bool
		}
		match := planFence.FindStringSubmatch(reply)
		if match == nil || json.Unmarshal([]byte(match[2]), &got) != nil || !got.Extra || got.Duration != tc.seconds || got.Ratio != tc.ratio ||
			got.Resolution != tc.res || strings.HasPrefix(got.Prompt, noSubtitlePrefix) == tc.subtitles {
			t.Errorf("%s: %s", tc.question, reply)
			continue
		}
		for _, ref := range []string{"@图片12", "@音频3", "@视频2"} {
			if strings.Count(got.Prompt, ref) != 1 {
				t.Errorf("%s: %s", ref, got.Prompt)
			}
		}
	}
}

func TestMemoryRemovalIsSpecific(t *testing.T) {
	m := draftMemory()
	got := revisedMemoryPlan(m, "去掉字幕", `{"kind":"video","prompt":"镜头1：推门"}`)
	for _, want := range []string{"@图片12", "@音频3", "@视频2", "【画面文字限制】"} {
		if !strings.Contains(got, want) {
			t.Fatal(got)
		}
	}
}

func TestMemoryDoesNotInventOrMixSources(t *testing.T) {
	m := draftMemory()
	const draft = `{"kind":"video","prompt":"镜头1：猫进食。"}`
	for _, q := range []string{"全新作品", "换个主题", "重新开始", "只用文字分镜，不带原片", "只优化提示词：调整开场"} {
		if got := revisedMemoryPlan(m, q, draft); strings.Contains(got, "@视频2") {
			t.Errorf("%s: %s", q, got)
		}
	}
	m.Files["视频1"] = "extra"
	if got := revisedMemoryPlan(m, "继续调整", draft); strings.Contains(got, "```plan") {
		t.Fatalf("guessed one of multiple sources: %s", got)
	}
}

func TestMemoryConfirmedMaterialNumbersAreTranslatedOnce(t *testing.T) {
	names := map[string]string{"a": "图片2", "b": "图片1", "c": "视频12", "d": "音频2"}
	j := NewJob("u", "key", JobInput{Kind: "video", Assets: []string{"a", "b", "c", "d"}, Prompt: "用@图片1和@图片2，视频参考@视频1，音色参考@音频1。"})
	w, files := confirmedWork(j, names)
	if w.Prompt != "用@图片2和@图片1，视频参考@视频12，音色参考@音频2。" || files["图片2"] != "a" || files["视频12"] != "c" {
		t.Fatal(w, files)
	}
	j.Input.Assets = []string{"missing"}
	if w, _ := confirmedWork(j, names); w.JobID != "" {
		t.Fatal("lost ID silently rebound", w)
	}
}

func TestMemoryReplacementKeepsOriginalButNewBriefResets(t *testing.T) {
	m := draftMemory()
	names := map[string]string{"v": "视频2", "p": "图片12", "a": "音频3", "new": "图片13", "other": "视频1"}
	for _, tc := range []struct {
		question, id string
		keep         bool
	}{
		{"用这张人像替换原视频里的女主", "new", true},
		{"用这张猫照做宣传片", "new", false},
		{"继续分析这条新视频", "other", false},
		{"换个主题", "", false},
	} {
		in := JobInput{Kind: "chat", SessionID: "s", Prompt: tc.question}
		if tc.id != "" {
			in.Assets = []string{tc.id}
		}
		if active := m.ForTurn(in, names); (active.Files["视频2"] == "v") != tc.keep {
			t.Fatal(tc, active)
		}
	}
	names["v"] = "视频3"
	if !m.ForTurn(JobInput{Prompt: "调整开头"}, names).empty() {
		t.Fatal("stale project number was reused")
	}
}

// What a turn tells of the materials is kept for the next ones. A short
// question or refusal of ours tells nothing of them.
func TestOnlyWhatIsToldOfTheMaterialsIsKept(t *testing.T) {
	for _, tc := range []struct {
		asked, answer string
		kept          bool
	}{
		{"把女主换成图片2里的人", "没有看到图片2，请再发一次。", false},
		{"这条视频帮我改得热闹一点", strings.Repeat("老板在案板前和面，店里的灯是暖黄色的。", 8), true},
		{"分析一下这个视频", "老板在和面。", true},
	} {
		var m AgentMemory
		m.Observe(Job{ID: "j", Status: "succeeded", Result: tc.answer, Input: JobInput{Kind: "chat", SessionID: "s", Prompt: tc.asked, Assets: []string{"v"}}}, map[string]string{"v": "视频1"})
		if (m.Analysis != "") != tc.kept {
			t.Errorf("%q: %q", tc.asked, m.Analysis)
		}
	}
}
