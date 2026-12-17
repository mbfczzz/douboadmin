package mixplan

import (
	"math"
	"math/rand/v2"
	"testing"
)

func TestFilmStartsWithShortHighlightAndSkipsWaste(t *testing.T) {
	clips := []Clip{
		{Path: "long", Seconds: 60, Shots: []Shot{{0, 48, 0}, {48, 60, 0}}},
		{Path: "result", Seconds: 10, Shots: []Shot{{0, 6, 0}}},
		{Path: "blur", Seconds: 50, Shots: []Shot{{0, 50, 0}}},
		{Path: "picture", Image: true, Shots: []Shot{{}}},
	}
	f := Sequence(clips, []Selection{
		{Asset: 2, Shot: 1, Offset: 1, Seconds: 4, Score: 10, Text: "切开看，里面还冒着热气"},
		{Asset: 3, Shot: 1, Seconds: 20, Score: 1, Text: "黑屏"},
		{Asset: 1, Shot: 2, Seconds: 3, Score: 7, Text: "翻面煎一会儿"},
		{Asset: 4, Shot: 1, Seconds: 3, Score: 8, Text: "开饭啦"},
	}, 30)
	if f.Duration() != 10 || len(f.Scenes) != 3 {
		t.Fatal(f)
	}
	for i := 0; i < 100; i++ {
		pieces, caps := f.Timeline(clips, nil, 0, []float64{3.5 + float64(i)/100, 7.3})
		if len(pieces) != 3 || pieces[0].Clip.Path != "result" || pieces[1].In != 48 || pieces[2].Clip.Path != "picture" ||
			pieces[0].In != 1 || pieces[0].Out > 6 || Length(pieces, 0) != 10 || len(caps) != 3 || caps[2].Out != 10 ||
			math.Abs(caps[1].In-pieces[0].Seconds()) > 0.001 {
			t.Fatal(pieces, caps)
		}
	}
}

func TestFilmRejectsInvalidAndDuplicateSelections(t *testing.T) {
	clips := []Clip{{Seconds: 5, Shots: []Shot{{0, 3, 0}, {2, 4, 0}, {4, 7, 0}}}}
	for _, c := range []Selection{
		{Asset: 2, Shot: 1, Seconds: 3, Score: 9, Text: "错素材"},
		{Asset: 1, Shot: 0, Seconds: 3, Score: 9, Text: "错镜头"},
		{Asset: 1, Shot: 1, Offset: 3, Seconds: 2, Score: 8, Text: "越界"},
		{Asset: 1, Shot: 1, Seconds: 1, Score: 8, Text: "读不完的很长一段文字"},
	} {
		if f := Sequence(clips, []Selection{c}, 10); len(f.Scenes) != 0 {
			t.Fatal(c)
		}
	}
	a := Selection{Asset: 1, Shot: 1, Seconds: 3, Score: 9, Text: "开门"}
	b, c := a, a
	b.Shot, c.Shot = 2, 3
	f := Sequence(clips, []Selection{a, a, b, c}, 10)
	if len(f.Scenes) != 2 || f.Duration() != 4 {
		t.Fatal(f)
	}
	pieces, caps := f.Timeline(clips, nil, 4.4, nil)
	if len(pieces) != 2 || pieces[1].Out > 5 || caps[1].Out != 4 {
		t.Fatal(pieces, caps)
	}
}

func TestFilmPartialTranscriptCannotHideLinesOrDistortCuts(t *testing.T) {
	clips := []Clip{{Seconds: 60, Shots: []Shot{{0, 20, 0}, {20, 40, 0}, {40, 60, 0}}}}
	f := Sequence(clips, []Selection{
		{Asset: 1, Shot: 1, Seconds: 3, Text: "剥开外皮", Score: 9},
		{Asset: 1, Shot: 2, Seconds: 3, Text: "果肉透亮", Score: 8},
		{Asset: 1, Shot: 3, Seconds: 3, Text: "挤出果汁", Score: 7},
	}, 10)
	pieces, caps := f.Timeline(clips, []Word{{Text: "剥", Start: 0, End: 0.2}}, 8, nil)
	if len(caps) != 3 || len(pieces) != 3 || caps[2].Out != 8 {
		t.Fatal(caps, pieces)
	}
	for i, c := range caps {
		if c.In >= c.Out || math.Abs(pieces[i].Seconds()-3) > 1 {
			t.Errorf("line %d: %+v, duration %v", i, c, pieces[i].Seconds())
		}
	}
}

// Fractional clip lengths and edits on a beat must still land within the
// source shot, with the same total and no negative or overlapping captions.
func TestFilmTimelineBounds(t *testing.T) {
	rng := rand.New(rand.NewPCG(7, 31))
	rejected, voiced := 0, 0
	for trial := 0; trial < 10000; trial++ {
		clips := make([]Clip, 1+rng.IntN(10))
		var cuts []Selection
		for i := range clips {
			start := rng.Float64() * 10
			end := start + 1 + rng.Float64()*7
			clips[i] = Clip{Seconds: end, Image: rng.IntN(3) == 0, Shots: []Shot{{start, end, 9}}}
			cuts = append(cuts, Selection{Asset: i + 1, Shot: 1, Seconds: 1 + rng.Float64()*6, Score: 8, Text: "花开了"})
		}
		limit := []float64{10, 15, 20, 30, 45, 60}[trial%6]
		f := Sequence(clips, cuts, limit)
		voice := 0.0
		if trial%2 == 1 {
			voice = f.Duration() * (0.5 + 0.8*rng.Float64())
		}
		beats := Loop([]float64{0.25, 0.75}, 1, limit)
		pieces, caps := f.Timeline(clips, nil, voice, beats)
		if len(pieces) == 0 || len(pieces) != len(f.Scenes) || len(caps) != len(pieces) ||
			Length(pieces, 0) != f.Duration() || f.Duration() > limit {
			t.Fatalf("trial %d plan=%+v pieces=%+v", trial, f, pieces)
		}
		if voice > 0 {
			pieces = f.FitRead(pieces, caps, voice)
			if len(pieces) == 0 {
				if canPlaceLines(f, caps, voice) {
					t.Fatalf("rejected a feasible edit: trial %d, %+v, %+v", trial, f, caps)
				}
				rejected++
				continue
			}
			if len(pieces) != len(f.Scenes) {
				t.Fatal("lost shots", trial)
			}
			length := Length(pieces, 0)
			if length > f.Duration() || length < math.Min(f.Duration(), Round(voice)) {
				t.Fatal(trial, length, voice)
			}
		}
		at := 0.0
		for i, p := range pieces {
			s := f.Scenes[i]
			if voice > 0 {
				voiced++
				if caps[i].Out <= at || caps[i].In >= Round(at+p.Seconds()) {
					t.Fatalf("trial %d line %d outside picture at %v: %+v", trial, i, at, caps[i])
				}
			}
			at = Round(at + p.Seconds())
			if p.In < s.Start || p.Out > s.End+0.001 || p.In >= p.Out || caps[i].Out > f.Duration() ||
				caps[i].In >= caps[i].Out || i > 0 && caps[i-1].Out > caps[i].In {
				t.Fatalf("trial %d scene=%+v piece=%+v captions=%+v", trial, s, p, caps)
			}
		}
	}
	t.Logf("voiced cuts checked: %d, plans stopped before rendering: %d", voiced, rejected)
}

// Independent forward pass in milliseconds over every reachable cut time.
// A rejection is justified only if the interval becomes empty.
func canPlaceLines(f Film, caps []Caption, voice float64) bool {
	ms := func(v float64) int { return int(math.Round(v * 1000)) }
	lo, hi := 0, 0
	for i, s := range f.Scenes {
		lo += 800
		hi += ms(s.End - s.Start)
		if i+1 < len(caps) {
			current, next := caps[i], caps[i+1]
			margin := min(250, ms(current.Out-current.In)/2, ms(next.Out-next.In)/2)
			lo = max(lo, ms(current.In)+margin)
			hi = min(hi, ms(next.Out)-margin)
		} else {
			lo = max(lo, ms(min(voice, f.Duration())))
			hi = min(hi, ms(f.Duration()))
		}
		if lo > hi {
			return false
		}
	}
	return true
}
