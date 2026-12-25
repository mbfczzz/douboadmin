package core

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"
)

// More of what 后期 does with a finished video, all of it on this server and
// free: the pauses in what is said cut out, the film played backwards,
// mirrored or turned, brought in from black and out to it, its clips made to
// melt or slide into each other, words shown on it for a while, and the hiss
// under its own sound taken down.

const (
	PostDissolve = "dissolve" // one clip melts into the next
	PostSlide    = "slide"    // the next pushes it out to the left
	PostWipe     = "wipe"     // the next is drawn over it from the left
	PostOverlap  = 0.4        // seconds two clips share at such a joint
	MaxPostTexts = 8
	maxPostText  = 30  // characters of one
	postTextMin  = 0.3 // seconds one shows at least
)

// PostText is words shown on the picture from one second of the film to
// another.
type PostText struct {
	Text     string  `json:"text"`
	At       float64 `json:"at"`
	To       float64 `json:"to"`
	Position string  `json:"position,omitempty"` // top (""), middle, bottom
	Size     string  `json:"size,omitempty"`     // small, normal (""), large
}

// Overlaps: its clips share PostOverlap where one becomes the next.
func (p PostEdit) Overlaps() bool {
	return p.Joint == PostDissolve || p.Joint == PostSlide || p.Joint == PostWipe
}

// Moved: its picture is not as its clips have it (played backwards, mirrored
// or turned), its time not as they are cut (pauses out), or one of the other
// moves here is asked for.
func (p PostEdit) Moved() bool {
	return p.Tight || p.Reverse || p.Flip || p.Turn != 0 || p.Fades != "" || p.Clean || len(p.Texts) > 0
}

// Laid is where each piece begins in the film, and how long the film is, by
// the seconds each takes of its video. parts says which clip a piece is of
// (nil: each a clip): the pieces of one clip follow each other at once, and
// two clips share PostOverlap at an overlapping joint.
func (p PostEdit) Laid(spans []float64, parts []int) (starts []float64, total float64) {
	starts = make([]float64, len(spans))
	for i, long := range spans {
		if i > 0 && p.Overlaps() && (parts == nil || parts[i] != parts[i-1]) {
			total -= PostOverlap
		}
		starts[i] = total
		total += long / p.Rate()
	}
	return starts, max(total, 0)
}

// checkMoves keeps them to what can be made of clips this long (seconds of
// their videos), in a film total seconds long.
func (p *PostEdit) checkMoves(spans []float64, total float64) error {
	written := p.Subtitles != nil && len(p.Subtitles.Lines) > 0
	switch {
	case !slices.Contains([]int{0, 90, 180, 270}, p.Turn):
		return fmt.Errorf("画面只能旋转 90、180 或 270 度")
	case !slices.Contains([]string{"", "in", "out", "both"}, p.Fades):
		return fmt.Errorf("淡入淡出只能加在片头、片尾或两头")
	case p.Reverse && p.Subtitles != nil && !written:
		return fmt.Errorf("倒放后话是倒着的，不能自动配字幕，可以自己写字幕")
	case p.Tight && (written || len(p.Texts) > 0):
		return fmt.Errorf("剪掉停顿后时间会变，自己写的字幕和画面文字请等剪好后再加")
	case len(p.Texts) > MaxPostTexts:
		return fmt.Errorf("画面文字最多 %d 处", MaxPostTexts)
	}
	for i, long := range spans {
		if p.Overlaps() && long/p.Rate() < 2*PostOverlap+0.2 {
			return fmt.Errorf("第 %d 段太短，用叠化、滑动或擦除转场时每段至少要 1 秒", i+1)
		}
	}
	for i := range p.Texts {
		t := &p.Texts[i]
		t.Text, t.To = strings.Join(strings.Fields(t.Text), " "), min(t.To, total)
		switch {
		case t.Text == "" || utf8.RuneCountInString(t.Text) > maxPostText || strings.ContainsRune(t.Text, 0):
			return fmt.Errorf("第 %d 处画面文字要在 %d 字以内", i+1, maxPostText)
		case t.At < 0 || t.To-t.At < postTextMin:
			return fmt.Errorf("第 %d 处画面文字的显示时间不对，成片长 %s 秒", i+1, trimNumber(total))
		case !slices.Contains([]string{"", "top", "middle", "bottom"}, t.Position) || !slices.Contains([]string{"", "small", "normal", "large"}, t.Size):
			return fmt.Errorf("第 %d 处画面文字的位置或字号不对", i+1)
		}
	}
	return nil
}

// moveSteps names them, as the user reads it: those of its time and frame
// first (said with the cutting), then those laid on its picture and sound.
func (p PostEdit) moveSteps() (shape, laid []string) {
	add := func(list *[]string, yes bool, name string) {
		if yes {
			*list = append(*list, name)
		}
	}
	add(&shape, p.Tight, "剪掉停顿")
	add(&shape, p.Joint != "", map[string]string{PostFade: "淡出淡入转场", PostDissolve: "叠化转场", PostSlide: "滑动转场", PostWipe: "擦除转场"}[p.Joint])
	add(&shape, p.Reverse, "倒放")
	add(&shape, p.Flip, "镜像")
	add(&shape, p.Turn != 0, "旋转 "+strconv.Itoa(p.Turn)+" 度")
	add(&laid, p.Clean, "降噪")
	add(&laid, len(p.Texts) > 0, "加画面文字")
	add(&laid, p.Fades != "", map[string]string{"in": "片头淡入", "out": "片尾淡出", "both": "片头片尾淡入淡出"}[p.Fades])
	return shape, laid
}
