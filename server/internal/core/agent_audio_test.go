package core

import (
	"strings"
	"testing"
)

// The Agent knows the project's audio by name and length, and how to use it;
// a plan's loose 音频 mentions are written as @音频N like the others.
func TestAgentNamesAudio(t *testing.T) {
	prompt := AgentSystemPrompt(AgentSkills[3], map[string]int{"image": 1, "audio": 2}, nil, 12.31, 0)
	for _, want := range []string{"本项目素材：图片1、音频1（12.4 秒）、音频2。", "@音频1", "听不到"} {
		if !strings.Contains(prompt, want) {
			t.Fatal(want)
		}
	}
	reply := "好的\n```plan\n{\"prompt\":\"背景音乐用音频1，人物用 @图片1\"}\n```"
	if got := MarkMaterials(reply, map[string]bool{"音频1": true, "图片1": true}); !strings.Contains(got, "背景音乐用@音频1") {
		t.Fatal(got)
	}
}
