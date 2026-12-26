package core

import "testing"

// An editor's answer is its prompt: what it says of its own work is no part of
// that, whatever is said in the film.
func TestAnEditorsTextIsOnlyItsPrompt(t *testing.T) {
	const prompt = "【主体】面馆老板。\n【动作】老板抬头说：“系统忙，请稍后再试。”"
	in := JobInput{Kind: "chat", Purpose: "prompt-optimize", Prompt: "改写\n类型：视频，时长 10 秒。\n原提示词：\n面馆老板抬头说话"}
	for _, tc := range [][2]string{
		{prompt, prompt},
		{"这次没能读取@视频1的画面，请稍后再试。\n\n" + prompt + "\n\n本段为未完成稿。", prompt},
		{"【主体】面馆老板。\n\n待视频可读取后再补镜头。\n\n【动作】老板抬头。", "【主体】面馆老板。\n\n【动作】老板抬头。"},
		{"视频无法读取，请稍后再试。", "视频无法读取，请稍后再试。"}, // nothing else is there: the page refuses it
	} {
		if got := Written(in, tc[0]); got != tc[1] {
			t.Errorf("got %q, want %q", got, tc[1])
		}
	}
	// A film of a screen that says so, and a chat, which is to say so.
	in.Prompt = "改写\n类型：视频。\n原提示词：\n电脑弹出无法读取的提示，他一脸懵"
	const screen = "【动作】电脑弹出无法读取的提示，他愣住。\n【镜头】特写。"
	if got := Written(in, screen); got != screen {
		t.Error(got)
	}
	in.Prompt, in.Purpose = "看看这个视频", "agent"
	if got := Written(in, "视频无法读取，请稍后再试。\n可以先说说内容。"); got != "视频无法读取，请稍后再试。\n可以先说说内容。" {
		t.Error(got)
	}
}
