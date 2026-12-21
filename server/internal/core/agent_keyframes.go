package core

import (
	"fmt"
	"strings"
)

// The app sends files in project order. Keyframe-only providers consume
// them by position, regardless of the labels in the text. Apply this after
// the server resolves the actual mode, identically for quote and creation.
func AlignAgentKeyframes(in *JobInput) error {
	if in.Kind != "video" || in.Mode != "keyframe" || in.SessionID == "" || in.TemplateID != "" || in.Feature != "" || len(in.Assets) != 2 {
		return nil
	}
	roles := MaterialRoles(in.Prompt)
	first, last := roles["首帧"], roles["尾帧"]
	if len(first) == 0 && len(last) == 0 {
		return nil
	}
	ambiguous := fmt.Errorf("首尾帧对应关系不明确，请分别指定哪张图片是首帧、哪张是尾帧")
	if len(first) > 1 || len(last) > 1 {
		return ambiguous
	}
	if len(first) == 0 || len(last) == 0 {
		if len(first) == 1 && first[0] == "图片1" || len(last) == 1 && last[0] == "图片2" {
			return nil
		}
		return ambiguous
	}
	if first[0] == "图片1" && last[0] == "图片2" {
		return nil
	}
	if first[0] != "图片2" || last[0] != "图片1" {
		return ambiguous
	}
	// Never change quoted dialogue or silently guess an unnumbered file.
	prompt := canonicalFiles(in.Prompt)
	plain := scopeDirections(prompt)
	for _, label := range []string{"图片1", "图片2"} {
		if strings.Count(plain, "@"+label) == 0 || strings.Count(plain, "@"+label) != strings.Count(prompt, label) {
			return ambiguous
		}
	}
	in.Prompt = explicitFile.ReplaceAllStringFunc(prompt, func(ref string) string {
		switch ref {
		case "@图片1":
			return "@图片2"
		case "@图片2":
			return "@图片1"
		}
		return ref
	})
	in.Assets = []string{in.Assets[1], in.Assets[0]}
	return nil
}
