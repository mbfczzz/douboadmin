// Package mixplan decides an AI混剪 before it is rendered: which part of
// which material goes where, in the chosen style, and when each subtitle
// shows. It knows nothing of the renderer (mixrender) and is all arithmetic,
// so it is tested without video.
package mixplan

import (
	"math"
	"strings"
	"unicode/utf8"
)

// Clip is one picture or video, in the user's order. Seconds is a video's
// length (0 not known: shown once, counted as unknownSeconds).
type Clip struct {
	Path    string
	Image   bool
	Seconds float64
	Shots   []Shot // scored by the 视频理解 model (shots.go); none: cut by length
	Words   []Word // what is said in it (speech.go), for 语音转文字
	// Used: the parts the user's earlier mixes showed (跨任务去重): a piece
	// goes where it repeats them least.
	Used [][2]float64
}

// Style is how a cut is made (cut.go): a picture's time on screen, the
// length of a video's pieces (0: one piece per video), and the cross-fade
// between pieces (it overlaps them, so the cut is that much shorter).
// Lane (批量多版本, 1–10: the version's place + 1; 0 alone) keeps the
// versions of a batch to different parts of each slot (lanes.go).
type Style struct {
	Image, Piece, Fade float64
	Lane               int
	// Exact: the pieces' length was asked for (vary.go), so none is much
	// longer, and the cut makes up for all of its fades.
	Exact bool
}

// Styles: 自然剪辑, 快节奏, 电影色调.
var Styles = map[string]Style{
	"clean":     {Image: 3},
	"rhythm":    {Image: 1.5, Piece: 2},
	"cinematic": {Image: 4, Piece: 6, Fade: 0.6},
}

// Piece is a part of a material: a video from In to Out, a picture for Out.
type Piece struct {
	Clip    Clip
	In, Out float64
	// Focus is where its subject is (0–1 from the left and the top): a
	// crop to the cut's shape keeps it in frame. nil: the middle.
	Focus *[2]float64
	// Dress (looks.go): the transition this piece comes in with ("": a cut),
	// how long it plays on under the next one's, and a quick zoom.
	Enter string
	Tail  float64
	Punch bool
	// Frames is how many its segment has, the tail included (0: by length).
	Frames int
	// Mirror and Closer (vary.go): left and right the other way round, and
	// how much closer in (1.1; 0: as it is).
	Mirror bool
	Closer float64
	// Rest is how much of the tail is still its own picture, moving on.
	Rest float64
}

func (p Piece) Seconds() float64 { return p.Out - p.In }

// Caption is one subtitle line and when it shows.
type Caption struct {
	Text    string
	Key     string // the words in it to stand out
	In, Out float64
}

// Captions spreads the sentences over span seconds from start, each by its
// length: over the 配音 when there is one (so a line shows while it is
// read), over the whole cut when there is not.
func Captions(sentences []string, start, span float64) []Caption {
	chars := 0
	for _, s := range sentences {
		chars += utf8.RuneCountInString(s)
	}
	out, at := []Caption{}, start
	for _, s := range sentences {
		n := utf8.RuneCountInString(s)
		if n == 0 || chars == 0 || span <= 0 {
			continue
		}
		end := at + span*float64(n)/float64(chars)
		out = append(out, Caption{Text: s, In: Round(at), Out: Round(end)})
		at = end
	}
	return out
}

// Sentences splits a script for subtitles: at the end of each sentence, and
// a long one again at its commas, so a line fits the screen.
func Sentences(text string) []string {
	out, line := []string{}, []rune{}
	flush := func() {
		if s := strings.TrimSpace(string(line)); s != "" {
			out = append(out, s)
		}
		line = line[:0]
	}
	for _, r := range text {
		switch {
		case r == '\n' || r == '。' || r == '！' || r == '？' || r == '!' || r == '?' || r == '；' || r == ';':
			if r != '\n' && r != '。' && r != '；' && r != ';' {
				line = append(line, r)
			}
			flush()
		case (r == '，' || r == ',') && len(line) >= 12:
			flush()
		default:
			line = append(line, r)
		}
	}
	flush()
	return out
}

// Round keeps milliseconds.
func Round(v float64) float64 { return math.Round(v*1000) / 1000 }
