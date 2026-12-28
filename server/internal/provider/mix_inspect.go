package provider

import (
	"context"
	"doubo/server/internal/core"
	"doubo/server/internal/media"
	"doubo/server/internal/mixplan"
	"doubo/server/internal/mixrender"
	"errors"
	"fmt"
	"strings"
	"time"
)

// Optional renderer abilities (mixrender.Tools has them; test fakes and
// older builds may not): checking a finished cut and finding black frames.
type cutInspector interface {
	Inspect(ctx context.Context, path string, x mixrender.Expect) (mixrender.Report, error)
}

type darkFinder interface {
	Dark(ctx context.Context, path string, from, to float64) ([][2]float64, error)
}

const inspectLimit = 2 * time.Minute

var errBadCut = errors.New("成片检查未通过")

// cutChecked renders, then checks the cut before it is saved or charged.
// A fatal finding (undecodable, wrong frame or length, a missing or silent
// 配音) renders once more from the same plan, 配音 and materials; a second
// failure ends the job, which refunds as any failed render. Nothing is
// saved in between, so a retry never makes a second work or charge.
func (p *Mix) cutChecked(ctx context.Context, j core.Job, job mixrender.Job, assets []media.MixAsset, pieces []mixplan.Piece, focus *focuser, out string, e *Execution) (float64, error) {
	var notes []string
	for attempt := 1; ; attempt++ {
		began := time.Now()
		// Each attempt has the whole render limit (FFmpeg's own limit is in cut).
		run, cancel := context.WithTimeout(ctx, renderLimit+focusTime)
		seconds, made, err := p.cut(run, j, job, assets, pieces, focus, out)
		cancel()
		if err != nil {
			return seconds, err
		}
		took := time.Since(began)
		inspector, ok := p.Renderer.(cutInspector)
		if !ok {
			return seconds, nil
		}
		// The check and the save share what is left of the worker's round:
		// a cut never waits for a check the round cannot finish.
		budget := min(inspectLimit, left(ctx)-saveReserve)
		if budget < minCheck {
			e.Note = strings.Join(append(notes, "成片检查跳过（本轮剩余时间不足）"), "；")
			return seconds, nil
		}
		x := expectOf(job, pieces)
		x.Seconds = made
		if job.Narration != "" {
			if d, err := p.Renderer.Duration(ctx, job.Narration); err == nil {
				x.VoiceSeconds = min(d/max(1, job.NarrationSpeed), seconds)
			}
		}
		check, cancel := context.WithTimeout(ctx, budget)
		report, err := inspector.Inspect(check, out, x)
		cancel()
		if err != nil {
			if ctx.Err() != nil { // the round ended while checking: render again next round
				return 0, ctx.Err()
			}
			// The check itself ran out of time: the cut is delivered as rendered.
			e.Note = strings.Join(append(notes, "成片检查超时，未完成检查"), "；")
			return seconds, nil
		}
		notes = append(notes, report.String())
		if attempt > 1 {
			notes[len(notes)-1] = "重新剪辑后" + notes[len(notes)-1]
		}
		e.Note = strings.Join(notes, "；") // kept on success for administrators (checkNote)
		if !report.Fatal() {
			return seconds, nil
		}
		// Render again only if this round can fit another render, check and
		// save; otherwise fail now (refunded) rather than every round again.
		if attempt > 1 || left(ctx) < took+took/5+saveReserve+minCheck {
			return 0, fmt.Errorf("%w：%s", errBadCut, e.Note)
		}
	}
}

// saveReserve is kept for saving the cut and recording its result; a check
// shorter than minCheck is not worth starting.
var saveReserve, minCheck = time.Minute, 10 * time.Second

// left is the time until the worker's round ends (a long time when unset).
func left(ctx context.Context) time.Duration {
	if deadline, ok := ctx.Deadline(); ok {
		return time.Until(deadline)
	}
	return time.Hour
}

// expectOf: the frame, 配音 and captions of the cut; a still picture holding
// is not a freeze. (Its length is what the segments made, set by the caller.)
func expectOf(job mixrender.Job, pieces []mixplan.Piece) mixrender.Expect {
	x := mixrender.Expect{Width: job.Width, Height: job.Height, Voice: job.Narration != "", CaptionStyle: job.CaptionStyle}
	for _, c := range job.Captions {
		x.Captions = append(x.Captions, c.Text)
	}
	if job.Director { // cut holds a film to exactly this length (CutDuration)
		x.Seconds = mixplan.Round(mixplan.Length(pieces, 0))
	}
	fade, at := mixplan.Overlap(job.Style, pieces), 0.0
	for i, piece := range pieces {
		if i > 0 {
			at -= fade
		}
		if piece.Clip.Image {
			x.Stills = append(x.Stills, [2]float64{at, at + piece.Seconds()})
		}
		at += piece.Seconds()
	}
	return x
}

// skipDark moves an automatic film's cut past black frames at its start,
// inside the shot the director chose and keeping its length. A cut that
// cannot avoid them stays as planned (the check after rendering notes it).
func (p *Mix) skipDark(ctx context.Context, path string, piece mixplan.Piece) mixplan.Piece {
	finder, ok := p.Renderer.(darkFinder)
	if !ok || piece.Clip.Image || len(piece.Clip.Shots) != 1 {
		return piece
	}
	shot, length := piece.Clip.Shots[0], piece.Seconds()
	look, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	// Only black frames touching the cut's start matter: look at its first
	// three seconds, not the whole shot (phone footage is slow to decode).
	window := min(shot.End, piece.In+3)
	spans, err := finder.Dark(look, path, piece.In, window)
	if err != nil {
		return piece
	}
	in := piece.In
	for _, s := range spans {
		if s[1] <= in { // over before the cut starts
			continue
		}
		if s[0] > in+0.05 { // the cut starts on a picture already
			break
		}
		in = mixplan.Round(s[1] + 0.04)
	}
	if in == piece.In || in >= window || in+length > shot.End+0.001 { // still black to the window's end: keep
		return piece
	}
	piece.In, piece.Out = in, mixplan.Round(in+length)
	return piece
}

// checkNote is what a finished mix keeps of its note: only the check of the
// cut (a waiting reason means nothing once it has succeeded).
func checkNote(note string) string {
	if strings.HasPrefix(note, "成片检查") || strings.HasPrefix(note, "重新剪辑后成片检查") {
		return note
	}
	return ""
}
