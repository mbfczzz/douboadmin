package provider

import (
	"os"
	"path/filepath"
	"slices"
)

// The background music an AI混剪 film may pick by its mood: the operator's
// own tracks in MusicDir.
var filmMoods = []string{"warm", "bright", "calm", "pulse"}

// Only the operator's licensed tracks are candidates. Neither a prompt
// nor the model may provide a path or an external URL.
func (p *Mix) soundtrack(mood string) string {
	if !filepath.IsAbs(p.MusicDir) || !slices.Contains(filmMoods, mood) {
		return ""
	}
	path := filepath.Join(p.MusicDir, mood+".mp3")
	if info, err := os.Lstat(path); err == nil && info.Mode().IsRegular() && info.Size() > 0 {
		return path
	}
	return ""
}

func (p *Mix) MusicChoices() []string {
	var moods []string
	for _, m := range filmMoods {
		if p.soundtrack(m) != "" {
			moods = append(moods, m)
		}
	}
	return moods
}
