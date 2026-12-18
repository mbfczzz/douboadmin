package core

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestVideoSubtitlePreference(t *testing.T) {
	for _, text := range []string{
		"不要字幕", "不要加字幕", "不添加字幕", "全程不要生成任何字幕", "不显示对白字幕", "禁用字幕", "字幕关掉",
		"不需要 字幕", "视频不要带字幕", "严禁出现任何形式的字幕", "无字幕版", "不要有字幕",
		"别加字幕", "去掉原视频中的字幕", "移除原片自带的字幕", "字幕不要", "取消字幕",
		"不要在画面中添加字幕", "請勿顯示字幕", "No subtitles", "without captions",
		"之前要加字幕，现在不要字幕", "只保留人声，不加字幕，保留商品包装文字",
	} {
		in := JobInput{Kind: "video", Prompt: "编辑 @视频2，女主用 @图片3。" + text}
		want := noSubtitlePrefix + "\n" + in.Prompt
		PrepareVideoPrompt(&in)
		PrepareVideoPrompt(&in)
		if in.Prompt != want {
			t.Errorf("%q: expected the exact prefix once, got %q", text, in.Prompt)
		}
	}
	for _, text := range []string{
		"拍一段街景", "不要水印", "保留字幕", "请添加中文字幕", "不移除字幕", "不用移除原片字幕", "不要移除原视频中的字幕", "保留原片字幕", "不要删除字幕", "不要去掉字幕",
		"字幕不要太大", "不要字幕特效", "不要字幕挡住人物", "不要字幕，改成添加双语字幕",
		"原视频有字幕", "口播：“不要字幕”", "她说“不要添加字幕”", "字幕为白色", "不要加背景音乐，保留字幕",
		"台词： “不要字幕”", "不要去除字幕", "开头不要字幕，结尾加字幕",
	} {
		if got := videoPrompt(text, ""); got != text {
			t.Errorf("unexpected change to %q: %q", text, got)
		}
	}
	for _, kind := range []string{"image", "mix", "chat", "audio"} {
		in := JobInput{Kind: kind, Prompt: "不要字幕"}
		PrepareVideoPrompt(&in)
		if in.Prompt != "不要字幕" {
			t.Errorf("changed %s", kind)
		}
	}
}

func TestVideoSubtitleRemakeOnlyOnRequest(t *testing.T) {
	prompt := "编辑@视频1。" + RemakeCleanFrame
	in := JobInput{Kind: "video", Feature: "remake", Prompt: prompt}
	PrepareVideoPrompt(&in)
	if in.Prompt != prompt {
		t.Fatal("automatic remake text alone must not opt in")
	}
	in.Prompt += "去掉字幕"
	PrepareVideoPrompt(&in)
	if in.Prompt != noSubtitlePrefix+"\n"+prompt+"去掉字幕" {
		t.Fatal(in.Prompt)
	}
}

func TestAgentNoSubtitlesBeforeEditAndFaceBindings(t *testing.T) {
	have := map[string]bool{"图片2": true, "视频1": true}
	plan := func(prompt, question, extra string) string {
		t.Helper()
		reply := "```plan\n" + `{"kind":"video","prompt":` + string(Data(prompt)) + extra + "}\n```"
		got := PrepareAgentVideoPlan(reply, question, have)
		block := planFence.FindStringSubmatch(got)
		var p facePlan
		if block == nil || json.Unmarshal([]byte(block[2]), &p) != nil {
			t.Fatal(got)
		}
		return p.Prompt
	}
	const spoken = "女主轻声说“早上好”，保留包装文字。"
	if got := plan(spoken, "不要字幕，保留原声", ""); got != noSubtitlePrefix+"\n"+spoken {
		t.Fatal("lost a request omitted from the model's answer", got)
	}
	extra := `,"faceReplacement":{"videoMode":"motion","faces":[{"role":"女主","image":"@图片2"}]}`
	got := plan(noSubtitlePrefix+"\n编辑@视频1。"+spoken, "复刻视频，把女主换成图片2，不要字幕", extra)
	if !strings.HasPrefix(got, noSubtitlePrefix+"\n参考@视频1。") || strings.Count(got, noSubtitlePrefix) != 1 ||
		strings.Count(got, "参考@视频1") != 1 || !strings.Contains(got, "以@图片2为准") || !strings.Contains(got, spoken) {
		t.Fatal(got)
	}
	if got := plan(noSubtitlePrefix+"\n"+spoken, "改为添加字幕", ""); got != spoken {
		t.Fatal("explicit change of mind", got)
	}
	image := "```plan\n" + `{"kind":"image","prompt":"街景"}` + "\n```"
	if PrepareAgentVideoPlan(image, "不要字幕", nil) != image {
		t.Fatal("image plan changed")
	}
}

func TestOptionalRemovalKeepsReviewedText(t *testing.T) {
	for _, prompt := range []string{"编辑@视频1。" + RemakeCleanFrame, "参考@视频1。" + legacyCleanFrame, "编辑@视频1。\n" + removeCaptionLine} {
		in := JobInput{Kind: "video", Feature: "remake", Prompt: prompt}
		PrepareVideoPrompt(&in)
		PrepareVideoPrompt(&in)
		if in.Prompt != prompt {
			t.Fatal(in.Prompt)
		}
	}
	if subtitlePreference("不移除字幕") != 1 || subtitlePreference("移除字幕") != -1 {
		t.Fatal("subtitle choice reversed")
	}
}

func TestSubtitleAnswersOnlyFollowVideo(t *testing.T) {
	m := AgentMemory{Draft: MemoryWork{Kind: "video", JobID: "v", Edit: "视频1", EditMode: true}}
	for _, tc := range []struct {
		answer string
		choice int
	}{{"移除", -1}, {"不移除", 1}, {"移除字幕", -1}, {"不要移除字幕", 1}} {
		if !m.follows(tc.answer) {
			t.Fatal(tc)
		}
		m.updateRules(tc.answer)
		if m.Subtitle != tc.choice {
			t.Fatal(tc, m.Subtitle)
		}
	}
	if (AgentMemory{}).SubtitleReply("移除") != "移除" {
		t.Fatal("unrelated removal")
	}
}

func TestAgentDoesNotInventSubtitleRemoval(t *testing.T) {
	for _, q := range []string{"编辑视频1", "不要移除字幕"} {
		got := agentSubtitleText("编辑视频1。移除原片叠加字幕，保留原声。她说“不要字幕”。", q)
		if got != "编辑视频1。保留原声。她说“不要字幕”。" {
			t.Fatal(got)
		}
	}
}

func TestSubtitleOptOutHandlesAdjacentRulesAndQuotedSpeech(t *testing.T) {
	prompt := "编辑@视频1。移除原片字幕。不要字幕。她说“台词，去掉字幕。继续。”"
	want := "编辑@视频1。她说“台词，去掉字幕。继续。”"
	got := agentSubtitleText(noSubtitlePrefix+"\n"+prompt, "不移除字幕")
	if got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
	if subtitlePreference("不要去掉原视频已有的字幕") != 1 {
		t.Fatal("keep incorrectly parsed")
	}
}
