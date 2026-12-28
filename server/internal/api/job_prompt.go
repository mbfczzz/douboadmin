package api

import (
	"context"
	"fmt"
	"strings"

	"doubo/server/internal/core"
)

// nameFiles puts back what the prompt says of a video or a photo that the user
// took out in 创作 and added again: its name went with it.
func (a *Server) nameFiles(ctx context.Context, user string, in *core.JobInput) {
	if in.Kind != "video" || core.NameFiles(in.Prompt, 1, 1) == in.Prompt {
		return // nothing in it lacks a name
	}
	count := map[string]int{}
	for _, id := range in.Assets {
		kind, _ := a.fileKind(ctx, user, id)
		count[kind]++
	}
	in.Prompt = core.NameFiles(in.Prompt, count["video"], count["image"])
}

// finalPrompt makes a job's prompt the text that its model gets. Quote and
// submit must validate the same final text seen by both video providers.
// Never truncate the description or its references.
func finalPrompt(in *core.JobInput, m core.Model) error {
	core.FitTimes(in)
	original := in.Prompt
	core.PrepareVideoPrompt(in)
	if limit := m.Settings.PromptLimit(m.Kind); len([]rune(in.Prompt)) > limit {
		if in.Prompt != original && strings.HasPrefix(in.Prompt, "【画面文字限制】") {
			return fmt.Errorf("添加无字幕约束后超过此模型的 %d 字上限，请精简提示词", limit)
		}
		return fmt.Errorf("此模型的提示词最多 %d 字", limit)
	}
	return nil
}
