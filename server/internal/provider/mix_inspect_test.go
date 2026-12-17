package provider

import (
	"context"
	"doubo/server/internal/core"
	"doubo/server/internal/mixplan"
	"doubo/server/internal/mixrender"
	"doubo/server/internal/store"
	"encoding/json"
	"strings"
	"testing"
	"time"
)

// inspectingRenderer reports a fatal finding for its first `bad` checks.
type inspectingRenderer struct {
	fakeRenderer
	slow        bool          // the check itself runs out of time
	delay       time.Duration // each render takes this long
	bad, checks int
	dark        [][2]float64
	expected    []mixrender.Expect
}

func (r *inspectingRenderer) Inspect(_ context.Context, _ string, x mixrender.Expect) (mixrender.Report, error) {
	r.checks++
	r.expected = append(r.expected, x)
	if r.slow {
		return mixrender.Report{}, context.DeadlineExceeded
	}
	if r.checks <= r.bad {
		return mixrender.Report{Findings: []mixrender.Finding{{Kind: "配音几乎无声", Fatal: true}}}, nil
	}
	return mixrender.Report{Findings: []mixrender.Finding{{Kind: "黑屏", From: 1, Until: 1.6}}}, nil
}

func (r *inspectingRenderer) Join(ctx context.Context, j mixrender.Job, segs []string, lengths []float64, out string) (float64, error) {
	time.Sleep(r.delay)
	return r.fakeRenderer.Join(ctx, j, segs, lengths, out)
}

func (r *inspectingRenderer) Dark(context.Context, string, float64, float64) ([][2]float64, error) {
	return r.dark, nil
}

// A cut that fails its check is rendered once more from the same plan and
// 配音, then saved once and charged once; failing again ends the job (the
// failure refunds) with the finding for administrators, never the user.
func TestACheckedCutIsRenderedAgainAtMostOnce(t *testing.T) {
	for _, bad := range []int{0, 1, 2} {
		s := store.NewMemory()
		r, m := &inspectingRenderer{fakeRenderer: fakeRenderer{voice: 6, produced: 18.4}, bad: bad}, &fakeMixMedia{}
		voices := 0
		p := &Mix{Renderer: r, Store: s, Media: m, Narrate: func(context.Context, core.Job) (string, error) {
			voices++
			return "asset:voice", nil
		}}
		j := mixJob(t, s)
		result, err := p.Generate(t.Context(), j)
		e := execution(t, s, j.ID)
		if r.renders != min(bad+1, 2) || r.checks != r.renders || voices != 1 {
			t.Fatal(bad, "renders", r.renders, "checks", r.checks, "voices", voices)
		}
		if !r.expected[0].Voice || r.expected[0].VoiceSeconds != 6 || r.expected[0].Width != 720 || r.expected[0].Seconds <= 0 {
			t.Fatal("expectation", r.expected[0])
		}
		if bad < 2 {
			row, _ := s.Get(t.Context(), "job_billing", j.ID)
			var bill core.JobBilling
			if err != nil || m.saved != 1 || e.Phase != "succeeded" || json.Unmarshal(row.Data, &bill) != nil || bill.UsedUnits == nil || *bill.UsedUnits != 1900 {
				t.Fatal(bad, result, err, m.saved, e.Phase, string(row.Data))
			}
			if !strings.HasPrefix(e.Note, "成片检查") || !strings.Contains(e.Note, "黑屏（1.0–1.6秒）") || bad == 1 && !strings.Contains(e.Note, "重新剪辑后") {
				t.Fatal("the administrators' note", e.Note)
			}
			continue
		}
		if err == nil || m.saved != 0 || e.Phase != "failed" || !strings.Contains(err.Error(), "剪辑失败") || strings.Contains(err.Error(), "配音几乎无声") || !strings.Contains(e.ErrorCause, "配音几乎无声") {
			t.Fatal("a cut failing twice", err, m.saved, e)
		}
	}
}

// A check that runs out of time while the round goes on delivers the cut
// as rendered (noted for administrators), never fails or renders again.
func TestASlowCheckStillDelivers(t *testing.T) {
	s := store.NewMemory()
	r, m := &inspectingRenderer{fakeRenderer: fakeRenderer{voice: 6, produced: 18.4}, slow: true}, &fakeMixMedia{}
	p := &Mix{Renderer: r, Store: s, Media: m, Narrate: func(context.Context, core.Job) (string, error) { return "asset:voice", nil }}
	j := mixJob(t, s)
	if _, err := p.Generate(t.Context(), j); err != nil || r.renders != 1 || m.saved != 1 || execution(t, s, j.ID).Note != "成片检查超时，未完成检查" {
		t.Fatal(err, r.renders, m.saved, execution(t, s, j.ID).Note)
	}
}

// Near the end of the worker's round there is no time for a check: the cut
// is delivered as rendered. With no time for a second render, a failing cut
// ends the job now (refunded) rather than rendering again every round.
func TestTheCheckFitsTheRound(t *testing.T) {
	run := func(left, delay time.Duration) (*inspectingRenderer, *fakeMixMedia, Execution, error) {
		s := store.NewMemory()
		r, m := &inspectingRenderer{fakeRenderer: fakeRenderer{voice: 6, produced: 18.4}, bad: 1, delay: delay}, &fakeMixMedia{}
		p := &Mix{Renderer: r, Store: s, Media: m, Narrate: func(context.Context, core.Job) (string, error) { return "asset:voice", nil }}
		j := mixJob(t, s)
		ctx, cancel := context.WithTimeout(t.Context(), left)
		defer cancel()
		_, err := p.Generate(ctx, j)
		return r, m, execution(t, s, j.ID), err
	}
	r, m, e, err := run(5*time.Second, 0)
	if err != nil || r.renders != 1 || r.checks != 0 || m.saved != 1 || e.Note != "成片检查跳过（本轮剩余时间不足）" {
		t.Fatal("no time to check", err, r.renders, r.checks, e.Note)
	}
	saveReserve, minCheck = 0, 0
	defer func() { saveReserve, minCheck = time.Minute, 10*time.Second }()
	r, m, e, err = run(time.Second, 600*time.Millisecond)
	if err == nil || r.renders != 1 || r.checks != 1 || m.saved != 0 || e.Phase != "failed" {
		t.Fatal("no time to render again: fail now", err, r.renders, m.saved, e.Phase)
	}
	r, m, _, err = run(time.Minute, 0)
	if err != nil || r.renders != 2 || m.saved != 1 {
		t.Fatal("time for a second render", err, r.renders, m.saved)
	}
}

// An automatic film's cut starts after black opening frames, inside its
// shot and at its planned length; a confirmed board's cut never moves.
func TestAFilmCutSkipsABlackOpening(t *testing.T) {
	r := &inspectingRenderer{dark: [][2]float64{{2, 2.6}, {5, 5.2}}}
	p := &Mix{Renderer: r}
	piece := mixplan.Piece{Clip: mixplan.Clip{Shots: []mixplan.Shot{{Start: 2, End: 8}}}, In: 2, Out: 5}
	if got := p.skipDark(t.Context(), "v", piece); got.In != 2.64 || got.Out != 5.64 {
		t.Fatal("past the black opening", got)
	}
	piece.Clip.Shots[0].End = 5.2
	if got := p.skipDark(t.Context(), "v", piece); got.In != 2 {
		t.Fatal("no room in the shot: kept", got)
	}
	piece.Clip.Shots[0].End, piece.In, piece.Out = 8, 3, 6
	if got := p.skipDark(t.Context(), "v", piece); got.In != 3 {
		t.Fatal("black later in the cut is not its opening", got)
	}
	plain := &Mix{Renderer: &fakeRenderer{}}
	if got := plain.skipDark(t.Context(), "v", mixplan.Piece{Clip: piece.Clip, In: 2, Out: 5}); got.In != 2 {
		t.Fatal("a renderer that cannot look keeps the cut", got)
	}
}
