package provider

import (
	"context"
	"doubo/server/internal/mixplan"
	"doubo/server/internal/store"
	"reflect"
	"slices"
	"strings"
	"testing"
)

// 按文案配画面: the scorer picks a shot for each sentence in the same
// question; 春天来了 shows over the shop (12–20 s), 去公园吧 over the sign
// (6–12 s), together the 10 s cut. Kept with the scores.
func TestEachSentenceIsShownOverItsShot(t *testing.T) {
	p, s, r, _, asks := lookFixture(t, `{"videos":[{"video":1,"scores":[1,9,6]}],"lines":[{"video":1,"shot":3},{"video":1,"shot":2}]}`)
	r.cut = map[string]mixplan.Piece{}
	j := lookJob(t, s)
	j.Input.Mix.Arrange = true
	ask := p.Ask
	p.Ask = func(ctx context.Context, system, user string) (string, error) {
		if !strings.Contains(system, `"lines"`) || !strings.Contains(user, "文案分句：\n1. 春天来了\n2. 去公园吧！") {
			t.Errorf("not asked for the lines: %q", user)
		}
		return ask(ctx, system, user)
	}
	if _, err := p.Generate(t.Context(), j); err != nil {
		t.Fatal(err)
	}
	// Each from its shot, cut where the next sentence comes in (by length).
	if got := inCutOrder(r.cut); !reflect.DeepEqual(got, [][2]float64{{12, 16.444}, {6, 11.556}}) || *asks != 1 {
		t.Fatal(got)
	}
	if e := execution(t, s, j.ID); string(e.MixPicks) != `[{"Clip":0,"Shot":2},{"Clip":0,"Shot":1}]` {
		t.Fatal(string(e.MixPicks))
	}
}

// Lines that do not fit the sentences (or none) leave the cut as usual.
func TestUnfitLinesLeaveTheCutAsUsual(t *testing.T) {
	for _, reply := range []string{
		`{"videos":[{"video":1,"scores":[1,9,6]}],"lines":[{"video":1,"shot":3}]}`,
		`{"videos":[{"video":1,"scores":[1,9,6]}],"lines":[{"video":1,"shot":3},{"video":2,"shot":1}]}`,
		`{"videos":[{"video":1,"scores":[1,9,6]}],"lines":[{"video":1,"shot":3},{"video":1,"shot":4}]}`,
	} {
		p, s, r, _, _ := lookFixture(t, reply)
		j := lookJob(t, s)
		j.Input.Mix.Arrange = true
		if _, err := p.Generate(t.Context(), j); err != nil || strings.Contains(string(execution(t, s, j.ID).MixPicks), "Clip") || len(r.pieces) != 2 {
			t.Fatal(reply, err, string(execution(t, s, j.ID).MixPicks), r.pieces)
		}
	}
}

func inCutOrder(cut map[string]mixplan.Piece) [][2]float64 {
	names := []string{}
	for n := range cut {
		names = append(names, n)
	}
	slices.Sort(names)
	out := [][2]float64{}
	for _, n := range names {
		out = append(out, [2]float64{cut[n].In, cut[n].Out})
	}
	return out
}

// A 配音 read past the cut: the subtitles stop at the cut, but 按文案配画面
// still gets every sentence (timed by length) rather than giving up.
func TestEverySentenceIsTimedForArranging(t *testing.T) {
	p, s := &Mix{Renderer: &fakeRenderer{voice: 25}}, store.NewMemory()
	j := mixJob(t, s)
	j.Input.Prompt = "新店开业。第二杯半价。"
	read := []mixplan.Word{{Text: "新店开业", Start: 0, End: 4}, {Text: "第二杯半价", Start: 12, End: 20}}
	if caps := p.lines(t.Context(), j, "voice.mp3", read, 10, false); len(caps) != 1 || caps[0].In != 0 {
		t.Fatal(caps)
	}
	if caps := p.lines(t.Context(), j, "voice.mp3", read, 10, true); len(caps) != 2 || caps[1].Out > 10 {
		t.Fatal(caps)
	}
}

// A picture is described once (kept in video_notes) and asked about with
// the videos' shots: a sentence can show it.
func TestAPictureIsSeenAndCanBePicked(t *testing.T) {
	p, s, r, _, _ := lookFixture(t, `{"videos":[{"video":1,"scores":[1,9,6]},{"video":2,"scores":[8]}],"lines":[{"video":2,"shot":1},{"video":1,"shot":2}]}`)
	r.cut = map[string]mixplan.Piece{}
	j := lookJob(t, s)
	j.Input.Mix.Arrange = true
	ask := p.Ask
	p.Ask = func(ctx context.Context, system, user string) (string, error) {
		if !strings.Contains(user, "视频2（图片，只有一个画面）：\n1. 一杯奶茶摆在柜台上") {
			t.Errorf("the picture not told: %q", user)
		}
		return ask(ctx, system, user)
	}
	if _, err := p.Generate(t.Context(), j); err != nil {
		t.Fatal(err)
	}
	if row, err := s.Get(t.Context(), "video_notes", "p"); err != nil || !strings.Contains(string(row.Data), "奶茶") {
		t.Fatal("not kept", err)
	}
	first := inCutOrder(r.cut)[0]
	if e := execution(t, s, j.ID); !strings.Contains(string(e.MixShots), `"1":[{"Start":0,"End":0,"Score":8}]`) || first[0] != 0 {
		t.Fatal(string(e.MixShots), first)
	}
}
