package billing

import (
	"doubo/server/internal/core"
	"testing"
)

func TestWritingCapIncludesSystemAndAttachments(t *testing.T) {
	in := core.JobInput{Kind: "chat", Purpose: "prompt-optimize", Prompt: "品牌广告片", Assets: []string{"pic", "video"}}
	want := len([]rune(in.Prompt+core.WritingDirection(in))) + 2*tokensPerImage
	if got := ChatInputCap(in); got != want {
		t.Fatalf("got %d want %d", got, want)
	}
}
