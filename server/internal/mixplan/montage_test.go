package mixplan

import (
	"math"
	"math/rand/v2"
	"slices"
	"strings"
	"testing"
)

func mixClips() []Clip {
	return []Clip{
		{Path: "a", Seconds: 20, Shots: []Shot{{0, 12, 0}, {12, 20, 0}}},
		{Path: "b", Seconds: 9, Shots: []Shot{{0, 9, 0}}},
		{Path: "p", Image: true, Shots: []Shot{{}}},
	}
}

// A long shot is cut from more than once, and one line runs on over the
// wordless cuts after it.
func TestAMixCutsAShotApartUnderOneLine(t *testing.T) {
	f, why := Repair(mixClips(), []Selection{
		{Asset: 1, Shot: 1, Offset: 2, Seconds: 1, Score: 9, Text: "毛领还是系带，你会怎么选", Key: "毛领"},
		{Asset: 3, Shot: 1, Seconds: 0.8, Score: 8},
		{Asset: 1, Shot: 1, Offset: 7, Seconds: 1.2, Score: 8},
		{Asset: 2, Shot: 1, Seconds: 2, Score: 7, Text: "都很显瘦", Key: "不在句里"},
		{Asset: 1, Shot: 1, Offset: 2, Seconds: 1, Score: 7}, // shown already: the next free part
	}, 10)
	f.Look = "outfit"
	if why != "" || len(f.Scenes) != 5 || !f.Valid(3, 10) || f.Script() != "毛领还是系带，你会怎么选\n都很显瘦" {
		t.Fatal(f, why)
	}
	if s := f.Scenes; s[0].Key != "毛领" || s[3].Key != "" || s[4].Start != 3 || s[0].End != 3 || s[4].End != 7 || len(f.Under(0)) != 3 || len(f.Under(1)) != 1 {
		t.Fatal(s)
	}
	pieces, caps := f.Montage(mixClips(), nil, 0, nil)
	if len(pieces) != 5 || len(caps) != 2 || caps[0].In != 0 || caps[0].Out != 3 || caps[1].Out != 6 || caps[0].Key != "毛领" || caps[1].In != 3 {
		t.Fatal(pieces, caps)
	}
	// Read aloud, the first line lasts its three pictures.
	pieces, caps = f.Montage(mixClips(), nil, 4.5, nil)
	if len(pieces) != 5 || len(caps) != 2 || caps[1].In < 2.5 || math.Abs(pieces[0].Seconds()+pieces[1].Seconds()+pieces[2].Seconds()-caps[1].In) > 0.51 {
		t.Fatal(pieces, caps)
	}
}

// Words nothing follows leave after a while; over a short gap they stay.
func TestWordsDoNotOutliveTheirPictures(t *testing.T) {
	f := Film{Look: "mood", Scenes: []Scene{
		{Clip: 0, Start: 0, End: 3, Seconds: 3, Score: 8, Text: "海风"}, {Clip: 0, Start: 3, End: 6, Seconds: 3, Score: 8}, {Clip: 0, Start: 6, End: 9, Seconds: 3, Score: 8}}}
	if _, caps := f.Montage([]Clip{{Image: true}}, nil, 0, nil); len(caps) != 1 || caps[0].In != 0 || caps[0].Out != longestLine {
		t.Fatal(caps)
	}
}

func TestAMixLandsOnTheBeat(t *testing.T) {
	var cuts []Selection
	for i := range 8 {
		cuts = append(cuts, Selection{Asset: 1 + i%2, Shot: 1, Offset: float64(i), Seconds: 0.93, Score: 8})
	}
	f, _ := Repair(mixClips(), cuts, 10)
	f.Look = "beat"
	beats := Loop([]float64{0, 0.5}, 1, 10)
	pieces, _ := f.Montage(mixClips(), nil, 0, beats)
	at := 0.0
	for _, p := range pieces[:len(pieces)-1] {
		if at = Round(at + p.Seconds()); !slices.Contains(beats, at) {
			t.Errorf("cut at %v, off the beat", at)
		}
	}
	if Length(pieces, 0) != f.Duration() {
		t.Fatal("the length changed")
	}
}

func TestAVoicedMixStartsWithItsWords(t *testing.T) {
	f := Film{Voice: "女声", Look: "sell", Scenes: []Scene{{Seconds: 1}, {Seconds: 2, Text: "看这里", Key: "这里"}}}
	if f.Spoken(); f.Scenes[0].Text != "看这里" || f.Scenes[0].Key != "这里" || f.Scenes[1].Text != "" {
		t.Fatal(f)
	}
	silent := Film{Voice: "女声", Scenes: []Scene{{Seconds: 1}}}
	if silent.Spoken(); silent.Voice != "" {
		t.Fatal("nothing to read")
	}
	empty := Film{Voice: "女声"}
	empty.Spoken()
}

func TestDressKeepsEveryCutInPlace(t *testing.T) {
	pieces := make([]Piece, 9)
	for i := range pieces {
		pieces[i] = Piece{Out: 0.6 + float64(i%3)}
	}
	for name, look := range Looks {
		out, seen := Dress(name, pieces), 0
		for i, p := range out {
			if p.In != pieces[i].In || p.Out != pieces[i].Out || i == 0 && p.Enter != "" || i == len(out)-1 && p.Tail != 0 {
				t.Fatal(name, i, p)
			}
			if p.Enter != "" {
				if seen++; out[i-1].Tail <= 0 || out[i-1].Tail > 0.35*p.Seconds()+0.001 {
					t.Fatal(name, i, out[i-1].Tail)
				}
			} else if i > 0 && out[i-1].Tail != 0 {
				t.Fatal(name, "a tail under a plain cut")
			}
		}
		if seen == 0 || look.Name == "" {
			t.Error(name, "has no transitions")
		}
	}
	if out := Dress("", pieces); out[4].Enter != "" || out[1].Punch {
		t.Fatal("a film without a look keeps plain cuts")
	}
}

// Whatever a model proposes, the kept plan is valid and its timeline stays
// inside every shot, in order, with captions that never overlap.
func TestMontageBounds(t *testing.T) {
	rng := rand.New(rand.NewPCG(3, 14))
	words := []string{"", "", "", "花开了", "今天的风很温柔，适合出门", "一二三四五六七八九十一二三四五六七八九十一二三四五六七八"}
	unread, voiced := 0, 0
	for trial := range 20000 {
		clips := make([]Clip, 1+rng.IntN(6))
		for i := range clips {
			c := Clip{Image: rng.IntN(3) == 0}
			at := 0.0
			for range 1 + rng.IntN(4) {
				end := at + 0.4 + rng.Float64()*8
				c.Shots = append(c.Shots, Shot{Start: Round(at), End: Round(end)})
				at = end
			}
			c.Seconds = Round(at)
			clips[i] = c
		}
		var cuts []Selection
		for range 1 + rng.IntN(34) {
			k := rng.IntN(len(clips))
			cuts = append(cuts, Selection{Asset: k + 1, Shot: 1 + rng.IntN(len(clips[k].Shots)+1), Offset: rng.Float64() * 3, Seconds: rng.Float64() * 4,
				Score: 3 + rng.IntN(8), Text: words[rng.IntN(len(words))], Key: "温柔"})
		}
		limit := []int{10, 15, 30, 60}[trial%4]
		f, _ := Repair(clips, cuts, float64(limit))
		if len(f.Scenes) == 0 {
			continue
		}
		f.Look = StoryLook
		if trial%2 == 1 {
			f.Voice = "女声"
		}
		f.Spoken()
		if !f.Valid(len(clips), limit) {
			t.Fatalf("trial %d invalid: %+v", trial, f)
		}
		voice := 0.0
		if f.Voice != "" {
			voice = 0.1 + float64(len([]rune(strings.ReplaceAll(f.Script(), "\n", ""))))/(3.5+2*rng.Float64())
			if voice > f.Duration()*1.35 {
				continue // refused before planning
			}
		}
		var beats []float64
		if trial%3 > 0 {
			beats = Loop([]float64{0.1, 0.6}, 1, float64(limit)+1)
		}
		pieces, caps := f.Montage(clips, nil, voice, beats)
		if voice > 0 {
			voiced++
			if pieces == nil {
				unread++
				continue
			}
		} else if len(pieces) != len(f.Scenes) || Length(pieces, 0) != f.Duration() {
			t.Fatalf("trial %d lost cuts: %+v\n%+v", trial, f, pieces)
		}
		if Length(pieces, 0) > float64(limit)+0.001 {
			t.Fatal(trial, "too long")
		}
		for _, p := range pieces {
			s := p.Clip.Shots[0]
			if p.In < s.Start-0.001 || p.Out > s.End+0.002 || p.Seconds() < leastSpoken-0.002 {
				t.Fatalf("trial %d: %+v outside %+v", trial, p, s)
			}
		}
		for i, c := range caps {
			if c.Text == "" || c.In >= c.Out || c.Out > Length(pieces, 0)+voice && voice == 0 || i > 0 && caps[i-1].Out > c.In+0.001 {
				t.Fatalf("trial %d captions %+v", trial, caps)
			}
		}
	}
	t.Logf("%d of %d 配音 could not be fitted", unread, voiced)
	if unread*50 > voiced {
		t.Error("too many")
	}
}
