package provider

import (
	"strings"
	"testing"
)

func TestARecordingIsNotATranscript(t *testing.T) {
	for _, s := range []string{"这句就在 @音频3 原声里，不动它的内容。", "这句话已经在录音里了。", "我已经听过你上传的录音，内容没错。", "@音频1里说的是“明天见。”", "原声一定精准同步录音。", "我听了音频2，里面是说话声。", "这句台词本身就在音频1里。", "我核对过音频1的内容。"} {
		if out := honestAudio(s); !strings.Contains(out, audioLimitNote) || out != honestAudio(out) {
			t.Errorf("%s: %s", s, out)
		}
	}
	for _, s := range []string{"我没听过这条录音。", "@音频2是这次的配乐参考。", "画面从街角开始，口播使用@音频1。", "你希望这句话在录音里吗？", "我无法核实这句就在音频3里。", "我听了视频里的对话。", "沿用原声，录音内容不会改动。", "你给的台词是“我听了录音，决定回家。”", "说的是你给的原文，配音参考@音频1。", "这条音频1的时长是10秒。", "画面里打开录音机，听到门铃声。", "按@音频1的节奏做剪辑，尽量对齐。", "女主说：“我听过录音。”"} {
		if got := honestAudio(s); got != s {
			t.Errorf("%s -> %s", s, got)
		}
	}
	s := story(t)
	job := s.turn("杯子落桌时用这段口播", "music")
	if !strings.Contains(s.request(job), audioGuide) {
		t.Error("missing audio guide")
	}
	plan := memoryPlan("声音参考@音频1。镜头1：她开口说：“我听过这段录音。”")
	reply := "杯子放在木桌上。这句就在 @音频1 原声里。\n" + plan + "\n我听了音频1。"
	got := markedPlan(t.Context(), s, job, reply)
	if strings.Count(got, audioLimitNote) != 1 || !strings.Contains(got, "我听过这段录音。") || !strings.Contains(got, "杯子放在木桌上。") || !strings.Contains(got, "@音频1") || strings.Contains(got, "这句就在") {
		t.Fatal(got)
	}
	if !strings.Contains(honestAudio(reply), plan) {
		t.Fatal("touched the plan")
	}
}

func TestAudioStreamOnlyAppends(t *testing.T) {
	s := story(t)
	j := s.turn("口播", "music")
	body := map[string]any{"messages": []any{map[string]any{"role": "user", "content": "口播"}}}
	if err := chatHistory(t.Context(), s, j, body, nil); err != nil {
		t.Fatal(err)
	}
	if !hasRecordings(body["messages"].([]any)) || hasRecordings([]any{map[string]string{"role": "user", "content": "音频"}}) {
		t.Fatal("audio marker")
	}
	text := "沿用你选的音频1。这句就在 @音频1 原声里。人物说：“我听了这段录音。”下一镜切远景。\n" + memoryPlan("参考@音频1。")
	var prior string
	for i := range text {
		got := recordingPreview(text[:i])
		if !strings.HasPrefix(got, prior) || strings.Contains(got, "这句就在") || strings.Contains(got, "prompt") {
			t.Fatalf("%q -> %q", prior, got)
		}
		prior = got
	}
	if !strings.Contains(prior, audioLimitNote) || !strings.Contains(prior, "人物说") || !strings.HasPrefix(honestAudio(text), prior) {
		t.Fatal(prior)
	}
}
