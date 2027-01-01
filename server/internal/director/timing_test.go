package director

import (
	"encoding/json"
	"math"
	"math/rand/v2"
	"strings"
	"testing"
)

func seconds(shots []Shot) (out []float64) {
	for _, s := range shots {
		out = append(out, s.Seconds)
	}
	return out
}

// Any plan, fitted to any length, runs for just that long, every shot for some
// time, and no words are rushed while there is time for all of them.
func TestShotsAlwaysAddUp(t *testing.T) {
	r := rand.New(rand.NewPCG(7, 27))
	for range 20000 {
		shots, total := make([]Shot, 1+r.IntN(12)), 4+r.IntN(57)
		for i := range shots {
			shots[i].Seconds = float64(r.IntN(20)) / 2
			shots[i].Kept = r.IntN(5) == 0
			if r.IntN(2) == 0 {
				shots[i].Lines = []Line{{Text: strings.Repeat("话", r.IntN(30))}}
			}
		}
		got := Fit(shots, total)
		sum, needed, spare, rushed := 0.0, 0.0, 0.0, false
		for i, s := range got {
			if s.Seconds <= 0 || len(s.Lines) != len(shots[i].Lines) {
				t.Fatal(shots, total, seconds(got))
			}
			sum, needed = sum+s.Seconds, needed+s.needs()
			if !shots[i].Kept {
				spare, rushed = max(spare, s.Seconds-s.needs()), rushed || s.Seconds < s.fast()-0.76
			}
		}
		if math.Abs(sum-float64(total)) > 0.01 {
			t.Fatal(total, seconds(got))
		}
		if needed < float64(total)*0.8 && rushed && spare > 1.51 {
			t.Fatal("words are squeezed beside idle time", total, seconds(shots), seconds(got))
		}
	}
}

func TestALongLineGetsTheTimeItTakes(t *testing.T) {
	shots := []Shot{{Seconds: 6, Lines: []Line{{Text: "到了给我发消息。"}}}, {Seconds: 7, Lines: []Line{{Text: "你每次都这么说，可是每次先忘了回消息的那个人，也都是你啊。"}}}}
	if got := Fit(shots, 13); got[1].Seconds < 7 || got[0].Seconds+got[1].Seconds != 13 {
		t.Fatal(seconds(got))
	}
	// "吃那一口多停一会儿": a shot without words is not squeezed to nothing by
	// those that have many, and seconds that add up are left alone if all can be
	// said in them.
	words := func(n int) []Line { return []Line{{Text: strings.Repeat("话", n)}} }
	if got := Fit([]Shot{{Seconds: 6, Lines: words(30)}, {Seconds: 4.5}, {Seconds: 4.5, Lines: words(24)}}, 15); got[1].Seconds < 2 {
		t.Fatal(seconds(got))
	}
	asked := []Shot{{Seconds: 2, Kept: true}, {Seconds: 2, Kept: true, Lines: words(5)}, {Seconds: 2, Kept: true}, {Seconds: 4, Kept: true, Lines: words(19)}}
	if got := Fit(asked, 10); got[0].Seconds != 2 || got[3].Seconds != 4 {
		t.Fatal(seconds(got))
	}
	// Where one of those told cannot be said in its time, the others give it a
	// little, and the one that was to linger still does.
	told := []Shot{{Seconds: 3, now: true}, {Seconds: 6, now: true, Lines: words(20)}, {Seconds: 5, now: true}, {Seconds: 3, now: true, Lines: words(22)}, {Seconds: 3, now: true}}
	if got := Fit(told, 20); got[2].Seconds < 4 || got[3].Seconds < 4 || lasts(got) != 20 {
		t.Fatal(seconds(got))
	}
	// "30秒，吃那一口多停一会儿", with more words than 30 seconds have room for:
	// the others talk as fast as can be before that one gives of its time.
	busy := []Shot{{Seconds: 5, Lines: words(10)}, {Seconds: 5, Lines: words(13)}, {Seconds: 5, Lines: words(10)}, {Seconds: 5, Lines: words(16)}, {Seconds: 9, Lines: words(29)}, {Seconds: 5, Lines: words(18)},
		{Seconds: 6, now: true, Lines: words(13)}, {Seconds: 5, Lines: words(22)}}
	if got := Fit(busy, 30); got[6].Seconds < 5 || lasts(got) != 30 {
		t.Fatal(seconds(got))
	}
	// Told in full, with more words than there is time for even so: the bite is
	// still seen, and nothing has to be asked.
	full := []Shot{{Seconds: 2, now: true}, {Seconds: 3, now: true, Lines: words(10)}, {Seconds: 3, now: true, Lines: words(13)}, {Seconds: 3, now: true, Lines: words(10)}, {Seconds: 3, now: true, Lines: words(16)}, {Seconds: 4, now: true, Lines: words(29)},
		{Seconds: 1, now: true}, {Seconds: 2, now: true, Lines: words(18)}, {Seconds: 3, now: true}, {Seconds: 2, now: true, Lines: words(13)}, {Seconds: 2, now: true, Lines: words(22)}, {Seconds: 2, now: true, Lines: words(10)}}
	for i := range full {
		full[i].Picture = "第 " + itoa(i+1) + " 个画面里的小刘和老板娘"
	}
	got := Fit(full, 30)
	if got[8].Seconds < 2 || got[5].Seconds < 4 || lasts(got) != 30 {
		t.Fatal(seconds(got))
	}
	f := storyFacts()
	if asked := f.seconds(Plan{Kind: "video", Duration: 30, FixedTotal: true, Shots: got}, Plan{}); len(asked) > 0 {
		t.Fatal(asked)
	}
	// A shot whose seconds were asked for keeps them.
	if got := Fit([]Shot{{Seconds: 4}, {Seconds: 4, Kept: true}, {Seconds: 4}}, 15); got[1].Seconds != 4 {
		t.Fatal(seconds(got))
	}
	// "吃那一口多停一会儿", told with the seconds of every shot and more words than
	// there is time for: that one has what it was given, and the others make up for it.
	e := Edit{Shots: []ShotEdit{{No: 1, Seconds: ptr(3)}, {No: 2, Seconds: ptr(3)}, {No: 3, Seconds: ptr(5), Hold: true}, {No: 4, Seconds: ptr(4)}}}
	was := Plan{Kind: "video", Duration: 20, Shots: []Shot{{Seconds: 5, Picture: "一", Lines: words(18)}, {Seconds: 5, Picture: "二", Lines: words(16)}, {Seconds: 4, Picture: "三", Lines: words(11)}, {Seconds: 6, Picture: "四", Lines: words(20)}}}
	e.Set = map[string]json.RawMessage{"duration": raw(15)}
	if p, _ := e.Apply(was); !p.Shots[2].Kept || p.Timed(was).Shots[2].Seconds != 5 || lasts(p.Timed(was).Shots) != 15 || len(lingers(was, e)) > 0 {
		t.Fatal(seconds(p.Timed(was).Shots))
	}
	if e.Shots[2].Seconds = ptr(4); len(lingers(was, e)) != 1 {
		t.Fatal("no longer than it was, and nothing said")
	}
	// A squat that is done slowly takes more than a second, however much the others
	// have to say.
	if got := Fit([]Shot{{Seconds: 4, Lines: words(15)}, {Seconds: 4}, {Seconds: 4, Lines: words(33)}, {Seconds: 3, Lines: words(8)}}, 15); got[1].Seconds < 2 || lasts(got) != 15 {
		t.Fatal(seconds(got))
	}
	// "第三镜再长2秒", of four that have 3.5 each and 14 in all.
	if got := Fit([]Shot{{Seconds: 3.5}, {Seconds: 3.5}, {Seconds: 5.5, now: true}, {Seconds: 3.5}}, 14); got[2].Seconds != 5.5 || got[1].Seconds < 2.5 || lasts(got) != 14 {
		t.Fatal(seconds(got))
	}
}

func ptr(seconds float64) *float64 { return &seconds }
