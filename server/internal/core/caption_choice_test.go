package core

import "testing"

// How captions are to look, and one of them that is to go, turn none of the others off.
func TestOnlyAWordOnAllCaptionsTurnsThemOff(t *testing.T) {
	for q, want := range map[string]int{
		"字幕不要有黑框": 0, "字幕不要有感叹号": 0, "字幕不要有繁体字": 0, "字幕不要有重影": 0, "字幕去掉黑框": 0, "镜头2的字幕删掉": 0, "第2个镜头的字幕删掉": 0, "0-3秒的字幕删掉": 0, "字幕删掉“欢迎光临”这句": 0, "“欢迎光临”的字幕删掉": 0, "片尾不要文字": 0, "结尾画面不要文字": 0,
		"字幕删掉": -1, "字幕删掉吧": -1, "字幕全部删掉": -1, "字幕不要有": -1, "字幕不出现": -1, "把字幕删掉就可以了": -1, "字幕清除干净，背景换成海边": -1, "字幕去掉就可以了": -1, "不要花字": -1, "不要文字": -1, "画面里不要有文字": -1, "要字幕，不要花字": 1,
	} {
		if got := subtitlePreference(q); got != want {
			t.Errorf("%s: %d, not %d", q, got, want)
		}
	}
	// 不要花字 is on other letters, where there are captions already.
	asked, written, none := AgentMemory{Subtitle: 1}, AgentMemory{Draft: MemoryWork{JobID: "a", Kind: "video", Prompt: "镜头1：她走来，底部配白色字幕。"}}, AgentMemory{}
	for _, m := range []*AgentMemory{&asked, &written, &none} {
		m.updateRules("不要花字，其他不变")
	}
	if asked.Subtitle != 1 || written.Subtitle != 0 || none.Subtitle != -1 {
		t.Error(asked.Subtitle, written.Subtitle, none.Subtitle)
	}
	for prompt, stays := range map[string]bool{"镜头1：她走来，底部配白色字幕。": true, "镜头1：她走来。": false} {
		if got := videoPrompt(prompt, "不要花字"); (got == prompt) != stays {
			t.Errorf("%s: %s", prompt, got)
		}
	}
}
