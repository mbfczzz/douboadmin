package mixrender

import (
	"context"
	"doubo/server/internal/core"
	"math"
	"os/exec"
	"slices"
	"strconv"
)

// Burned-in subtitles are repaired in a box, and the smaller and shorter the
// box, the less of the picture is lost. The video model says about where they
// are; here the box is drawn round the strokes themselves.

const (
	findWidth  = 320
	findFrames = 240 // looked at, at most
	findSlack  = 10  // hundredths of the height the model may be off by
	strokeStep = 80  // of 255, between a letter and what is round it
	strokeRow  = 8   // strokes that make a row of letters
	maxAreas   = 12  // stretches of time repaired apart; more: all of it
)

type textBand struct {
	at                    float64
	top, foot, left, side int // rows and columns, both ends in
}

// FindSubtitles boxes the subtitles between top and foot (hundredths of the
// height) and when they show. Nothing found there: that band, all the time.
func (t Tools) FindSubtitles(ctx context.Context, src string, top, foot float64) ([]core.SubtitleRemoval, error) {
	frame, err := t.subtitleInfo(ctx, src)
	if err != nil {
		return nil, err
	}
	seconds, err := t.Duration(ctx, src)
	if err != nil {
		return nil, err
	}
	rate := min(2, findFrames/seconds)
	height := max(2, findWidth*frame.Height/frame.Width/2*2)
	data, err := exec.CommandContext(ctx, t.FFmpeg, "-nostdin", "-v", "error", "-i", src, "-an", "-vf",
		"fps="+num(rate)+",scale="+strconv.Itoa(findWidth)+":"+strconv.Itoa(height)+",format=gray", "-f", "rawvideo", "-").Output()
	if err != nil && len(data) == 0 {
		return nil, &InputError{Cause: "读不出画面"}
	}
	from, to := int(max(0, top-findSlack))*height/100, int(min(100, foot+findSlack))*height/100
	bands := []textBand{}
	for i := 0; (i+1)*findWidth*height <= len(data); i++ {
		picture := data[i*findWidth*height : (i+1)*findWidth*height]
		bands = append(bands, textBands(picture, from, to, height, (float64(i)+0.5)/rate)...)
	}
	area, spans := oneArea(bands, height, seconds, 0.75/rate)
	if len(spans) == 0 {
		return []core.SubtitleRemoval{boxOf(5, 95, top-1, foot+1)}, nil
	}
	out := []core.SubtitleRemoval{}
	for _, span := range spans {
		area.Start, area.End = span[0], span[1]
		if span[1] >= seconds-0.3 {
			area.End = 0
		}
		out = append(out, area)
	}
	return out, nil
}

// textBands are the rows of one grey picture that look like a line or two of
// letters: many bright strokes with hard edges.
func textBands(picture []byte, from, to, height int, at float64) (out []textBand) {
	band, gap := textBand{at: at, top: -1}, 0
	done := func() {
		if tall := band.foot - band.top + 1; band.top >= 0 && tall*1000 >= height*12 && tall*100 <= height*16 {
			out = append(out, band)
		}
		band, gap = textBand{at: at, top: -1}, 0
	}
	for y := from; y < to; y++ {
		row := picture[y*findWidth : (y+1)*findWidth]
		strokes, left, right, inside := 0, findWidth, 0, false
		for x := 1; x < findWidth-1; x++ {
			a, b := int(row[x-1]), int(row[x+1])
			hard := max(a-b, b-a) >= strokeStep && max(a, b, int(row[x])) >= 180
			if hard && !inside {
				strokes++
				left, right = min(left, x), max(right, x)
			}
			inside = hard
		}
		if strokes < strokeRow {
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

// oneArea is the place most bands share, and when it holds one.
func oneArea(bands []textBand, height int, seconds, reach float64) (core.SubtitleRemoval, [][2]float64) {
	rows := make([]int, height)
	for _, b := range bands {
		for y := b.top; y <= b.foot; y++ {
			rows[y]++
		}
	}
	most := slices.Max(rows)
	if most < 2 {
		return core.SubtitleRemoval{}, nil
	}
	top := slices.Index(rows, most)
	foot := top
	for top > 0 && rows[top-1]*4 >= most {
		top--
	}
	for foot < height-1 && rows[foot+1]*4 >= most {
		foot++
	}
	lefts, rights, spans := []int{}, []int{}, [][2]float64{}
	for _, b := range bands {
		if b.foot < top || b.top > foot {
			continue
		}
		lefts, rights = append(lefts, b.left), append(rights, b.side)
		from, to := max(0, b.at-reach), min(seconds, b.at+reach)
		if n := len(spans); n > 0 && from <= spans[n-1][1]+0.5 {
			spans[n-1][1] = max(to, spans[n-1][1])
		} else {
			spans = append(spans, [2]float64{from, to})
		}
	}
	if len(spans) > maxAreas {
		spans = [][2]float64{{0, seconds}}
	}
	slices.Sort(lefts)
	slices.Sort(rights)
	stray := len(lefts) / 20 // a picture's own strokes beside the words now and then
	percent := func(v, of int) float64 { return float64(v) * 100 / float64(of) }
	return boxOf(percent(lefts[stray], findWidth)-2, percent(rights[len(rights)-1-stray], findWidth)+2, percent(top, height)-1, percent(foot+1, height)+1), spans
}

func boxOf(left, right, top, foot float64) core.SubtitleRemoval {
	x, y := int(max(0, math.Floor(left))), int(max(0, math.Floor(top)))
	width, tall := int(min(100, math.Ceil(right)))-x, int(min(100, math.Ceil(foot)))-y
	if width < 5 {
		width = 5
	}
	if width, tall = min(width, 100), min(max(tall, 2), 25); x+width > 100 {
		x = 100 - width
	}
	return core.SubtitleRemoval{X: x, Y: min(y, 100-tall), Width: width, Height: tall}
}
