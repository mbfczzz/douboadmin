package core

import (
	"fmt"
	"math"
	"slices"
	"strings"
	"unicode/utf8"
)

// 后期: everything asked for on finished videos, done in one job (kind "mix",
// Style PostStyle): cut and joined, subtitles taken off or put on, sounds
// added. The picture is edited on this server and costs nothing; the sounds
// are made by the job's SoundModel or TTSModel, each at its own price.
const (
	PostStyle      = "post"
	PostFade       = "fade"       // out to black and in again between clips
	MaxPostVideos  = MaxPostClips // a drama is joined whole
	MaxPostClips   = 30
	MaxPostSeconds = 360
	MaxPostNote    = 200 // characters: what a sound should be
	MaxPostTitle   = 20
	MaxPostLines   = 300 // six minutes of talk
	postClipMin    = 0.3 // seconds
	readPerSecond  = 5.5 // characters, a little faster than a calm read
)

// PostRatios are the frames a video can be turned into.
var PostRatios = []string{"9:16", "16:9", "1:1", "3:4", "4:3"}

// PostEdit is what is done, in this order whatever order it was asked in.
type PostEdit struct {
	Clips     []PostClip     `json:"clips"`               // as they play
	Tight     bool           `json:"tight,omitempty"`     // the pauses in what is said cut out (post_moves.go, as the rest down to Clean)
	Joint     string         `json:"joint,omitempty"`     // PostFade, PostDissolve, PostSlide, PostWipe; "": cut
	Speed     float64        `json:"speed,omitempty"`     // 0.5–2; 0: as it is
	Reverse   bool           `json:"reverse,omitempty"`   // played backwards, its sound too
	Flip      bool           `json:"flip,omitempty"`      // mirrored, left to right
	Turn      int            `json:"turn,omitempty"`      // turned clockwise by 90, 180 or 270 degrees
	Fades     string         `json:"fades,omitempty"`     // in, out, both: from black as it begins, to black as it ends
	Clean     bool           `json:"clean,omitempty"`     // the hiss under its own sound taken down
	Texts     []PostText     `json:"texts,omitempty"`     // words shown on the picture for a while
	Crop      bool           `json:"crop,omitempty"`      // a new ratio fills the frame, what is too much cropped away; else the whole picture is set over a blurred copy of itself
	Erase     bool           `json:"erase,omitempty"`     // the subtitles burned into the picture
	Voice     string         `json:"voice,omitempty"`     // kept of its own sound: vocal, backing, mute (none); "": all
	Translate string         `json:"translate,omitempty"` // its speech in another language
	Effects   string         `json:"effects,omitempty"`   // sounds made to its picture, as said here
	Narration string         `json:"narration,omitempty"` // read over it, from the start
	Subtitles *PostSubtitles `json:"subtitles,omitempty"`
	Title     string         `json:"title,omitempty"` // shown over its first seconds
	Look      []string       `json:"look,omitempty"`  // its colours, postLooks
	Logo      *PostLogo      `json:"logo,omitempty"`
	Levels    PostLevels     `json:"levels,omitzero"`
	// Made are sounds an earlier 后期 of this user had made, used again
	// instead of being made and paid for once more: its part of the job
	// (provider.postSounds) -> "asset:<id>".
	Made map[string]string `json:"made,omitempty"`
}

// PostClip is a stretch of one of the job's videos.
type PostClip struct {
	Asset int     `json:"asset"`          // which of JobInput.Assets
	From  float64 `json:"from,omitempty"` // seconds
	To    float64 `json:"to,omitempty"`   // 0: to its end
}

type PostSubtitles struct {
	Lines    []PostLine `json:"lines,omitempty"`    // none: what is said, as it is heard
	Position string     `json:"position,omitempty"` // top, middle, bottom ("")
	Size     string     `json:"size,omitempty"`     // small, normal (""), large
}

type PostLine struct {
	Text string  `json:"text"`
	At   float64 `json:"at"`
	To   float64 `json:"to"`
}

// Post is the job's 后期 edit, nil for any other job.
func (in JobInput) Post() *PostEdit {
	if in.Kind != "mix" || in.Mix == nil {
		return nil
	}
	return in.Mix.Post
}

func (c PostClip) end(seconds float64) float64 {
	if c.To <= 0 || c.To > seconds {
		return seconds
	}
	return c.To
}

// Span is a clip in seconds of a video this long.
func (c PostClip) Span(seconds float64) (from, to float64) { return c.From, c.end(seconds) }

// Whole: the clip is the whole video.
func (c PostClip) Whole() bool { return c.From <= 0 && c.To <= 0 }

// Rate is how much faster it plays.
func (p PostEdit) Rate() float64 {
	if p.Speed <= 0 {
		return 1
	}
	return p.Speed
}

// Check keeps the edit to what can be done with videos of these lengths, and
// returns how long it comes out.
func (p *PostEdit) Check(lengths []float64) (float64, error) {
	if len(p.Clips) == 0 || len(p.Clips) > MaxPostClips {
		return 0, fmt.Errorf("请选择 1 至 %d 段视频", MaxPostClips)
	}
	spans, used := make([]float64, len(p.Clips)), make([]bool, len(lengths))
	for i := range p.Clips {
		c := &p.Clips[i]
		if c.Asset < 0 || c.Asset >= len(lengths) {
			return 0, fmt.Errorf("第 %d 段的视频已不可用，请重新选择", i+1)
		}
		seconds := lengths[c.Asset]
		if c.To > seconds-0.1 { // up to its end, as near as it was said
			c.To = 0
		}
		if c.From < 0.1 {
			c.From = 0
		}
		if c.To < 0 || c.end(seconds)-c.From < postClipMin {
			return 0, fmt.Errorf("第 %d 段的起止时间不对，这条视频长 %s 秒", i+1, trimNumber(seconds))
		}
		spans[i], used[c.Asset] = c.end(seconds)-c.From, true
	}
	if slices.Contains(used, false) {
		return 0, fmt.Errorf("有视频没有用到，请重新选择")
	}
	if p.Speed == 1 {
		p.Speed = 0
	}
	if p.Speed != 0 && (p.Speed < 0.5 || p.Speed > 2) {
		return 0, fmt.Errorf("速度只能在 0.5 到 2 倍之间")
	}
	if len(p.Clips) == 1 {
		p.Joint = ""
	}
	_, total := p.Laid(spans, nil)
	if total > MaxPostSeconds {
		return 0, fmt.Errorf("成片最长 %d 分钟，请分成几条处理", MaxPostSeconds/60)
	}
	if err := p.checkWords(total); err != nil {
		return 0, err
	}
	if err := p.checkMoves(spans, total); err != nil {
		return 0, err
	}
	return total, p.checkLayers()
}

func (p *PostEdit) checkWords(total float64) error {
	for _, text := range []*string{&p.Effects, &p.Narration, &p.Title} {
		if *text = strings.TrimSpace(*text); strings.ContainsRune(*text, 0) {
			return fmt.Errorf("内容里有无法识别的字符")
		}
	}
	switch {
	case !slices.Contains([]string{"", PostFade, PostDissolve, PostSlide, PostWipe}, p.Joint):
		return fmt.Errorf("不支持这种转场")
	case !slices.Contains([]string{"", "vocal", "backing", "mute"}, p.Voice):
		return fmt.Errorf("请选择保留人声、去掉人声或去掉原声")
	case p.Translate != "" && (p.Voice != "" || SoundLanguageCode(p.Translate) == ""):
		return fmt.Errorf("请选择目标语言，翻译时不能同时去掉原声")
	case utf8.RuneCountInString(p.Effects) > MaxPostNote:
		return fmt.Errorf("音效要求最多 %d 字", MaxPostNote)
	case utf8.RuneCountInString(p.Title) > MaxPostTitle:
		return fmt.Errorf("片名最多 %d 字", MaxPostTitle)
	}
	if most := int(total * readPerSecond); utf8.RuneCountInString(p.Narration) > min(most, MixScriptLimit) {
		return fmt.Errorf("旁白太长，%d 秒最多读 %d 字，请精简", int(math.Round(total)), min(most, MixScriptLimit))
	}
	if p.Subtitles == nil {
		return nil
	}
	s := p.Subtitles
	if !slices.Contains([]string{"", "top", "middle", "bottom"}, s.Position) || !slices.Contains([]string{"", "small", "normal", "large"}, s.Size) {
		return fmt.Errorf("字幕的位置或字号不对")
	}
	if len(s.Lines) > MaxPostLines {
		return fmt.Errorf("字幕最多 %d 句，请精简", MaxPostLines)
	}
	last := 0.0
	for i := range s.Lines {
		l := &s.Lines[i]
		l.Text, l.To = strings.Join(strings.Fields(l.Text), " "), min(l.To, total)
		if l.Text == "" || utf8.RuneCountInString(l.Text) > 100 || strings.ContainsRune(l.Text, 0) || l.At < last-0.01 || l.To-l.At < 0.1 {
			return fmt.Errorf("第 %d 行字幕的内容或时间不对", i+1)
		}
		last = l.To
	}
	return nil
}
