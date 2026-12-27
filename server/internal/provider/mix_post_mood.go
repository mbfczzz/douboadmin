package provider

import (
	"context"
	"doubo/server/internal/core"
	"regexp"
	"strings"
)

// The rows of a prompt that say what a video feels like; those of its rules,
// its format and its references say nothing of the music.
var (
	promptRow = regexp.MustCompile(`^\s*【([^】]{1,16})】`)
	moodRow   = regexp.MustCompile(`风格|环境|场景|动作|剧情|画面$|氛围|情绪|光线|镜头\d*$`)
)

// moodOf is what a 后期 job's first video is about, in the words it was
// generated from: the model that writes its music sees no picture. "" when it
// was not made here. No model is called for this.
func (p *Mix) moodOf(ctx context.Context, j core.Job) string {
	if !j.Input.Mix.AIMusic || j.Input.Mix.MusicNote != "" {
		return "" // told what to write
	}
	page, err := p.Store.JobPage(ctx, core.JobQuery{User: j.UserID, Kind: "video", Status: "succeeded", CreatedBefore: j.CreatedAt, Page: 1, Size: 100})
	if err != nil {
		return ""
	}
	video := strings.TrimPrefix(j.Input.Assets[0], "asset:")
	for _, made := range page.Items { // the newest first, so what one was made from comes later
		if core.ResultID(made.ID) != video {
			continue
		}
		if !made.Input.Reworked() {
			return moodWords(core.WithoutShotTimes(made.Input.Prompt))
		}
		if video, _ = made.Input.PostOf(); video == "" {
			return ""
		}
	}
	return ""
}

func moodWords(prompt string) string {
	lines := []string{}
	for _, line := range strings.Split(prompt, "\n") {
		row := promptRow.FindStringSubmatch(line)
		if row != nil && !moodRow.MatchString(row[1]) {
			continue
		}
		if row != nil {
			line = strings.TrimPrefix(strings.TrimSpace(line), "【"+row[1]+"】")
		}
		if line = strings.TrimSpace(line); line != "" {
			lines = append(lines, line)
		}
	}
	return strings.Join(lines, " ")
}
