package core

import (
	"maps"
	"math"
	"slices"
	"strconv"
	"strings"
)

func trimNumber(v float64) string {
	return strconv.FormatFloat(math.Round(v*10)/10, 'f', -1, 64)
}

// PostTools is what 后期 can do besides cutting, as this server and
// 模型管理 are set up now: nil, no 后期 at all.
type PostTools struct {
	Erase     bool     `json:"erase,omitempty"`     // find and take off burned-in subtitles
	Hear      bool     `json:"hear,omitempty"`      // subtitle what is said
	Dub       bool     `json:"dub,omitempty"`       // make effects, music and a 旁白
	Translate bool     `json:"translate,omitempty"` // speak another language
	Separate  bool     `json:"separate,omitempty"`  // keep the voices only, or all but them
	Tight     bool     `json:"tight,omitempty"`     // cut the pauses out of what is said (post_moves.go)
	Clean     bool     `json:"clean,omitempty"`     // take the hiss under a video's sound down
	Voices    []string `json:"voices,omitempty"`    // of the 配音 model that reads a 旁白; none: a voice is described
	ReadMost  int      `json:"readMost,omitempty"`  // characters that model reads at once; 0: no such model
}

// Reads: a 旁白 can be read aloud.
func (t PostTools) Reads() bool { return t.Dub || len(t.Voices) > 0 }

// VoiceNamed is the 配音 model's voice for one described: that one, else the
// first of the same sex, else the first. With no such model it stays as said.
func (t PostTools) VoiceNamed(asked string) string {
	if len(t.Voices) == 0 || slices.Contains(t.Voices, asked) {
		return asked
	}
	for _, sex := range []string{"男", "女"} {
		if strings.Contains(asked, sex) {
			if i := slices.IndexFunc(t.Voices, func(v string) bool { return strings.Contains(v, sex) }); i >= 0 {
				return t.Voices[i]
			}
		}
	}
	return t.Voices[0]
}

// SoundModelOf is the model that makes one of a job's sounds ("translate-0").
func (m *MixInput) SoundModelOf(part string) string {
	if kind, _, _ := strings.Cut(part, "-"); m.Post != nil && m.VoicesModel != "" && (kind == "translate" || kind == "separate") {
		return m.VoicesModel
	}
	return m.SoundModel
}

// PostSteps names what the job does, as the user reads it.
func (in JobInput) PostSteps() []string {
	p := in.Post()
	if p == nil {
		return in.editorSteps()
	}
	steps := []string{}
	add := func(yes bool, name string) {
		if yes {
			steps = append(steps, name)
		}
	}
	cut := slices.ContainsFunc(p.Clips, func(c PostClip) bool { return !c.Whole() })
	shape, laid := p.moveSteps()
	add(len(in.Assets) > 1, "拼接 "+strconv.Itoa(len(p.Clips))+" 段")
	add(cut, "剪辑")
	steps = append(steps, shape...)
	add(p.Rate() != 1, "变速 "+strconv.FormatFloat(p.Rate(), 'g', 3, 64)+" 倍")
	add(in.Ratio != "", "改成 "+in.Ratio)
	add(p.Erase, "去字幕")
	add(p.Voice == "vocal", "只留人声")
	add(p.Voice == "backing", "去掉人声")
	add(p.Voice == "mute", "去掉原声")
	add(p.Translate != "", "翻译成"+p.Translate)
	add(p.Effects != "", "配音效")
	add(in.Mix.AIMusic || in.Mix.Music != "", "配乐")
	add(p.Narration != "", "旁白")
	add(p.Subtitles != nil, "加字幕")
	add(p.Title != "", "加片名")
	sound, picture := p.layerSteps()
	return append(append(append(steps, sound...), picture...), laid...)
}

// SoundParts names the sounds an edit of so many videos has made for it: what
// is made of a video or to its picture by the video's place, "effects-0".
func (p PostEdit) SoundParts(videos int, music bool) (parts []string) {
	for i := range videos {
		n := "-" + strconv.Itoa(i)
		if p.Translate != "" {
			parts = append(parts, "translate"+n)
		} else if p.Voice == "vocal" || p.Voice == "backing" {
			parts = append(parts, "separate"+n)
		}
		if p.Effects != "" {
			parts = append(parts, "effects"+n)
		}
	}
	if music {
		parts = append(parts, "music")
	}
	if p.Narration != "" {
		parts = append(parts, "reading")
	}
	return parts
}

// words are what the user (or the Agent for them) wrote in the edit, which
// 内容安全 reads.
func (p *PostEdit) words() []string {
	texts := []string{p.Effects, p.Narration, p.Title}
	for _, t := range p.Texts {
		texts = append(texts, t.Text)
	}
	if p.Logo != nil {
		texts = append(texts, p.Logo.Text)
	}
	if p.Subtitles != nil {
		lines := []string{}
		for _, l := range p.Subtitles.Lines {
			lines = append(lines, l.Text)
		}
		texts = append(texts, strings.Join(lines, "\n"))
	}
	return slices.DeleteFunc(texts, func(t string) bool { return t == "" })
}

// Words are a mix's texts besides its prompt.
func (m *MixInput) Words() []string {
	if m == nil {
		return nil
	}
	texts := []string{}
	if m.MusicNote != "" {
		texts = append(texts, m.MusicNote)
	}
	if m.Post != nil {
		texts = append(texts, m.Post.words()...)
	}
	return texts
}

// Clone is a copy that shares nothing with it.
func (p *PostEdit) Clone() *PostEdit {
	if p == nil {
		return nil
	}
	c := *p
	c.Clips, c.Look, c.Made, c.Texts = slices.Clone(p.Clips), slices.Clone(p.Look), maps.Clone(p.Made), slices.Clone(p.Texts)
	if p.Logo != nil {
		logo := *p.Logo
		c.Logo = &logo
	}
	if p.Subtitles != nil {
		s := *p.Subtitles
		s.Lines = slices.Clone(s.Lines)
		c.Subtitles = &s
	}
	return &c
}
