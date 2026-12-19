package core

import (
	"fmt"
	"slices"
	"strings"
)

// VideoEdit must be requested explicitly. Never infer it from attachments.
const VideoEdit = "video_edit"

type EditOrigin uint8

const (
	InvalidEdit EditOrigin = iota
	CreateEdit
	AgentEdit
	RemakeEdit
)

// VideoEditOrigin keeps API validation and worker submission in sync.
// Ownership and duration are checked separately against the original video.
func (in JobInput) VideoEditOrigin() EditOrigin {
	if in.TemplateID != "" {
		return InvalidEdit
	}
	switch {
	case in.Feature == VideoEdit && in.SessionID == "" && in.SourceID == "":
		return CreateEdit
	case in.Feature == "" && in.SessionID != "" && in.SourceID == "":
		return AgentEdit
	case in.Feature == "remake" && in.SourceID != "":
		return RemakeEdit
	default:
		return InvalidEdit
	}
}

// Remake edits may have no numbered mentions. Explicit ones must resolve to
// a file of that kind, even for a pasted instruction or a retried job.
func RemakeEditReferences(prompt string, images int) (string, error) {
	for _, ref := range explicitFile.FindAllStringSubmatch(prompt, -1) {
		n := materialNumber(ref[2], "")
		if n < 1 || ref[1] == "音频" || ref[1] == "视频" && n != 1 ||
			strings.HasPrefix(ref[1], "图") && n > images {
			return "", fmt.Errorf("视频编辑的素材编号 %s 与所选素材不符", ref[0])
		}
	}
	return canonicalFiles(prompt), nil
}

// NormalizeGenerationMode keeps provider aliases out of the shared editor.
func NormalizeGenerationMode(mode string) string {
	mode = strings.NewReplacer("-", "_", " ", "_", "/", "_").Replace(strings.ToLower(strings.TrimSpace(mode)))
	switch mode {
	case "t2v", "text2video", "text_video", "text_to_video":
		return "t2v"
	case "i2v", "image2video", "image_video", "image_to_video", "first_frame":
		return "i2v"
	case "keyframe", "key_frame", "first_last", "first_last_frame", "start_end", "start_end_to_video":
		return "keyframe"
	case "omni_ref", "omni_reference", "multi_ref", "multi_reference", "reference_image", "reference_to_video", "subject_reference":
		return "omni_ref"
	default:
		return mode
	}
}

func NormalizeGenerationModes(modes []string) []string {
	out, seen := make([]string, 0, len(modes)), map[string]bool{}
	for _, raw := range modes {
		mode := NormalizeGenerationMode(raw)
		if mode != "" && !seen[mode] {
			seen[mode] = true
			out = append(out, mode)
		}
	}
	return out
}

func GenerationMode(kind string, modes []string, counts map[string]int, total int) string {
	modes = NormalizeGenerationModes(modes)
	if kind == "chat" {
		return ""
	}
	text := "t2v"
	if kind == "image" {
		text = "t2i"
	}
	if kind == "audio" {
		return "t2a"
	}
	if total == 0 {
		if len(modes) == 0 || slices.Contains(modes, text) {
			return text
		}
		return modes[0]
	}
	if kind == "image" {
		return "i2i"
	}
	// A video with any reference is 全能参考 whenever the model offers it;
	// 图生视频 / 首尾帧 remain only for models without it.
	if len(modes) == 0 || slices.Contains(modes, "omni_ref") {
		return "omni_ref"
	}
	if counts["image"] == 1 && total == 1 && slices.Contains(modes, "i2v") {
		return "i2v"
	}
	if counts["image"] == total && slices.Contains(modes, "keyframe") {
		return "keyframe"
	}
	if counts["image"] == 1 && total == 1 {
		return "i2v"
	}
	return "omni_ref"
}
