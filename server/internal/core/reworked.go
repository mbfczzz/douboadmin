package core

import "strings"

// Finished videos are worked over by 后期, or in the editors of one video,
// each a page of its own: 声音, 配字幕, 去字幕. Either way a new version of the
// video comes out, and an Agent project takes both alike.

// Reworked: the job makes a new version of finished videos.
func (in JobInput) Reworked() bool { return in.Post() != nil || in.editor() }

func (in JobInput) editor() bool {
	m := in.Mix
	return in.Kind == "mix" && m != nil && len(in.Assets) == 1 && (m.Sound != nil || m.Subtitles != nil || m.RemoveSubtitles != nil)
}

// editorSteps is PostSteps for what an editor did.
func (in JobInput) editorSteps() []string {
	if !in.editor() {
		return nil
	}
	switch m := in.Mix; {
	case m.RemoveSubtitles != nil:
		return []string{"去字幕"}
	case m.Subtitles != nil:
		return []string{"加字幕"}
	case m.Sound.Action == "translate":
		return []string{"翻译成" + m.Sound.Language}
	case m.Sound.Stem == "backing":
		return []string{"去掉人声"}
	}
	return []string{map[string]string{"redub": "重新配音", "cast": "多角色配音", "effects": "配音效", "music": "配乐", "separate": "只留人声"}[in.Mix.Sound.Action]}
}

// PostOf is the one video a job is a new version of ("" when it joins
// several, or makes something new), and the second of it that one ends at
// (0: where it did).
func (in JobInput) PostOf() (video string, end float64) {
	p := in.Post()
	if !in.editor() && (p == nil || len(in.Assets) != 1 || len(p.Clips) == 0) {
		return "", 0
	}
	if p != nil {
		end = max(0, p.Clips[len(p.Clips)-1].To)
	}
	return strings.TrimPrefix(in.Assets[0], "asset:"), end
}

// SameTime: it plays second for second as its video did.
func (in JobInput) SameTime() bool {
	p := in.Post()
	return in.editor() || p != nil && len(p.Clips) == 1 && p.Clips[0].From <= 0 && p.Rate() == 1
}

// OnlySubtitled: its video is the same but for the subtitles put on it, and
// what was done to its sound. The picture under them is still that video's,
// which is shown again when they are to come off (provider/mix_clean.go).
func (in JobInput) OnlySubtitled() bool {
	if p := in.Post(); p != nil {
		_, picture := p.layerSteps()
		return p.Subtitles != nil && len(in.Assets) == 1 && in.SameTime() && in.Ratio == "" && !p.Erase && p.Title == "" && len(picture) == 0
	}
	return in.editor() && in.Mix.Subtitles != nil
}

// OnlyCleaned: its video is the same but for the subtitles taken off.
func (in JobInput) OnlyCleaned() bool {
	if p := in.Post(); p != nil {
		return p.Erase && len(in.Assets) == 1 && len(in.PostSteps()) == 1
	}
	return in.editor() && in.Mix.RemoveSubtitles != nil
}
