package mixrender

import (
	"context"
	"os/exec"
	"slices"
	"strconv"
)

// Looks are small grey pictures of a video, a few a second: what burned-in
// subtitles are found in, and what shows whether a repair took them out.

const (
	findSide   = 320 // the shorter side of a look, in points: small letters in a wide picture are still letters
	findLong   = 720 // …and its longer one, at most
	findFrames = 240 // looked at, at most
	roundAt    = 5   // seconds before and after a moment looked at, for a preview
	strokeStep = 80  // of 255, between a letter and what is round it
	strokeDark = 80  // as dark as the edge drawn round a subtitle's letters, at most
	strokeRow  = 8   // strokes that make a row of letters
)

type looks struct {
	data                  []byte
	width, height, frames int
	from, rate, seconds   float64 // the second of the first, how many a second, how long the video is
}

func (l looks) picture(i int) []byte {
	return l.data[i*l.width*l.height : (i+1)*l.width*l.height]
}

// second is when look i was taken.
func (l looks) second(i int) float64 { return l.from + float64(i)/l.rate }

func lookSize(frame SubtitleFrame) looks {
	scale := min(float64(findSide)/float64(min(frame.Width, frame.Height)), float64(findLong)/float64(max(frame.Width, frame.Height)))
	return looks{width: max(16, int(float64(frame.Width)*scale)/2*2), height: max(16, int(float64(frame.Height)*scale)/2*2), rate: 1}
}

// look takes them: all through the video, or (at >= 0) the one at that
// second. before: filters the pictures go through first, each ending in a
// comma.
func (t Tools) look(ctx context.Context, src string, frame SubtitleFrame, at float64, before string) (looks, error) {
	l := lookSize(frame)
	args, filter := []string{"-nostdin", "-v", "error"}, before+"scale="+strconv.Itoa(l.width)+":"+strconv.Itoa(l.height)+",format=gray"
	if at >= 0 {
		l.from = at
		args = append(args, "-ss", num(at), "-i", src, "-frames:v", "1")
	} else {
		var err error
		if l.seconds, err = t.Duration(ctx, src); err != nil {
			return l, err
		}
		l.rate = min(2, findFrames/l.seconds)
		args, filter = append(args, "-i", src), "fps="+num(l.rate)+","+filter
	}
	return t.taken(ctx, l, args, filter)
}

// lookRound takes two a second for a few seconds round a moment.
func (t Tools) lookRound(ctx context.Context, src string, frame SubtitleFrame, at float64) (looks, error) {
	l := lookSize(frame)
	l.rate, l.from = 2, max(0, at-roundAt)
	args := []string{"-nostdin", "-v", "error", "-ss", num(l.from), "-t", num(2 * roundAt), "-i", src}
	return t.taken(ctx, l, args, "fps=2,scale="+strconv.Itoa(l.width)+":"+strconv.Itoa(l.height)+",format=gray")
}

func (t Tools) taken(ctx context.Context, l looks, args []string, filter string) (looks, error) {
	data, err := exec.CommandContext(ctx, t.FFmpeg, append(args, "-an", "-vf", filter, "-f", "rawvideo", "-")...).Output()
	if err != nil && len(data) == 0 {
		return l, &InputError{Cause: "读不出画面"}
	}
	l.data, l.frames = data, len(data)/(l.width*l.height)
	return l, nil
}

type textBand struct {
	look                  int
	top, foot, left, side int // rows and columns, both ends in
}

// strokes are the bright strokes with hard edges on one row of a look
// between two columns, their other side no lighter than dark: how many, and
// where the first and the last are.
func (l looks) strokes(i, y, from, to, dark int) (n, left, right int) {
	row, inside := l.picture(i)[y*l.width:(y+1)*l.width], false
	left = l.width
	for x := max(1, from); x < min(l.width-1, to); x++ {
		a, b := int(row[x-1]), int(row[x+1])
		hard := max(a-b, b-a) >= strokeStep && max(a, b, int(row[x])) >= 180 && min(a, b) <= dark
		if hard && !inside {
			n, left, right = n+1, min(left, x), max(right, x)
		}
		inside = hard
	}
	return n, left, right
}

// bands are the rows of a look, between two of them, that look like a line
// or two of letters: many strokes on each.
func (l looks) bands(i, from, to, dark int) (out []textBand) {
	band, gap := textBand{look: i, top: -1}, 0
	done := func() {
		if tall := band.foot - band.top + 1; band.top >= 0 && tall*1000 >= l.height*12 && tall*100 <= l.height*16 {
			out = append(out, band)
		}
		band, gap = textBand{look: i, top: -1}, 0
	}
	for y := max(0, from); y < min(l.height, to); y++ {
		n, left, right := l.strokes(i, y, 0, l.width, dark)
		if n < strokeRow {
			if gap++; gap > 2 {
				done()
			}
			continue
		}
		if band.top < 0 {
			band.top, band.left, band.side = y, left, right
		}
		band.foot, band.left, band.side, gap = y, min(band.left, left), max(band.side, right), 0
	}
	done()
	return out
}

// thick is how wide the light parts of a band are, most of them: the strokes
// of its letters, in points of the look.
func (l looks) thick(b textBand) int {
	runs := []int{}
	for y := b.top; y <= b.foot; y++ {
		row, run := l.picture(b.look)[y*l.width:(y+1)*l.width], 0
		for x := max(0, b.left-1); x <= min(l.width-1, b.side+1); x++ {
			if row[x] >= 160 {
				run++
			} else if run > 0 {
				runs, run = append(runs, run), 0
			}
		}
	}
	if len(runs) == 0 {
		return 0
	}
	slices.Sort(runs)
	return runs[len(runs)/2]
}

// lettered: a few rows together, between these rows and columns of a look,
// have strokes as letters do.
func (l looks) lettered(i, top, foot, left, right int) bool {
	run := 0
	for y := max(0, top); y < min(l.height, foot); y++ {
		if n, _, _ := l.strokes(i, y, left, right, 255); n < 4 {
			run = 0
		} else if run++; run >= 3 {
			return true
		}
	}
	return false
}
