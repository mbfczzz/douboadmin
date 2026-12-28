package provider

import (
	"context"
	"doubo/server/internal/core"
	"doubo/server/internal/media"
	"doubo/server/internal/mixplan"
	"doubo/server/internal/mixrender"
	"doubo/server/internal/relay"
	"doubo/server/internal/store"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"time"
)

// Set the usage and success together only after storage accepted the video.
// ProgressJob locks the running job and checks the active worker lease.
func (p *Mix) completeMix(ctx context.Context, j core.Job, row core.Record, e Execution, result string) error {
	in := j.Input
	var film mixplan.Film
	if in.Mix.Style == core.AutoFilm && json.Unmarshal(e.MixPicks, &film) == nil && film.Duration() > 0 {
		in.Duration = min(in.Duration, int(math.Ceil(film.Duration()))) // its music is as long as it came out
	}
	charges, err := MixVoiceUsed(ctx, p.Store, j, in)
	if err != nil && !errors.Is(err, core.ErrNotFound) {
		return err // prices unreadable for now: never settled as free
	}
	if e.MixAskUnits > 0 {
		charges = append(charges, MixCharge{Part: "plan", Units: e.MixAskUnits})
	}
	e.MixCharges = charges
	used := chargedUnits(charges)
	return p.Store.Atomic(ctx, func(tx store.Transaction) error {
		if j.Input.Mix.Style == core.AutoFilm {
			if err := tx.ProgressJob(j, 99); err != nil {
				return err
			}
		}
		if err := recordUsage(tx, j, used); err != nil {
			return err
		}
		e.Phase, e.Note, e.Result = "succeeded", checkNote(e.Note), result
		_, err := tx.Put("executions", core.Record{ID: row.ID, Data: core.Data(e)}, row.Version)
		return err
	})
}

// recordUsage settles the mix on the models it called (used: its 配音 and
// planning), at most the hold: the cut itself is free. Free or settled jobs
// are left alone.
func recordUsage(tx store.Transaction, j core.Job, used int64) error {
	row, err := tx.Get("job_billing", j.ID)
	if errors.Is(err, core.ErrNotFound) {
		return nil
	}
	var bill core.JobBilling
	if err == nil {
		err = json.Unmarshal(row.Data, &bill)
	}
	if err != nil || bill.State != "reserved" || bill.UsedUnits != nil && j.Input.Mix.Style != core.AutoFilm {
		return err
	}
	used = min(max(used, 0), bill.Units)
	bill.UsedUnits = &used
	row.Data = core.Data(bill)
	_, err = tx.Put("job_billing", row, row.Version)
	return err
}

// narrationFailed ends the mix with the 配音's own reason (its code read
// from the tts turn's record: content review, an unusable voice …).
func (p *Mix) narrationFailed(ctx context.Context, j core.Job, row *core.Record, e Execution, err error) error {
	return p.voiceFailed(ctx, Narration(j).ID, row, e, err)
}

func (p *Mix) voiceFailed(ctx context.Context, id string, row *core.Record, e Execution, err error) error {
	return p.audioFailed(ctx, id, row, e, "配音生成失败，请修改文案或换个音色后再试", "配音："+err.Error())
}

func (p *Mix) audioFailed(ctx context.Context, id string, row *core.Record, e Execution, message, cause string) error {
	code := 0
	if r, e2 := p.Store.Get(ctx, "executions", id); e2 == nil {
		var tts Execution
		if json.Unmarshal(r.Data, &tts) == nil {
			code = tts.ErrorCode
		}
	}
	return p.fail(ctx, row, e, code, message, cause)
}

// narrate makes one of the mix's audio turns, its calls logged as the mix's.
func (p *Mix) narrate(ctx context.Context, j, turn core.Job) (string, error) {
	return p.Narrate(relay.WithParent(ctx, j.ID), turn)
}

// audioSending: a batch's shared 配音 or AI 配乐 (its turn's id) is being sent by another of its
// versions (not yet known to the relay): this one waits for it, a few
// minutes at most (that worker may have stopped: then it ends as uncertain).
func (p *Mix) audioSending(ctx context.Context, id string) bool {
	r, err := p.Store.Get(ctx, "executions", id)
	var tts Execution
	return err == nil && json.Unmarshal(r.Data, &tts) == nil && tts.Phase == "submitting" && time.Since(tts.StartedAt) < narrationSend
}

const narrationSend = 3 * time.Minute

// fail ends the job; code is the relay-style code the user's message comes
// from (5002 审核, 5003 参数, 5103 素材无法解析; 0 a system error). The
// user's to fix is shown as written.
func (p *Mix) fail(ctx context.Context, row *core.Record, e Execution, code int, message, cause string) error {
	e.Phase, e.Error, e.ErrorCode, e.ErrorCause = "failed", message, code, cause
	e.ErrorEditable, e.ErrorRetryable = code != 0, code == 0
	if e.ErrorType = ChatInputError; code == 0 {
		e.ErrorType = ChatNoticeError // our own words, not the cause: shown as written
	}
	if p.checkpoint(context.WithoutCancel(ctx), row, e) != nil {
		return ErrPending
	}
	return errors.New(message)
}

func (p *Mix) checkpoint(ctx context.Context, row *core.Record, e Execution) error {
	if p.filmLease != nil {
		return p.saveFilmState(ctx, *p.filmLease, row, e)
	}
	v, err := p.Store.Put(ctx, "executions", core.Record{ID: row.ID, Data: core.Data(e)}, row.Version)
	if err == nil {
		*row = v
	}
	return err
}

func (p *Mix) note(ctx context.Context, row *core.Record, e Execution, note string) {
	if e.Note != note {
		e.Note = note
		_ = p.checkpoint(context.WithoutCancel(ctx), row, e)
	}
}

var errMaterialGone = errors.New("素材不可用")

// fetch is a small file of the user's (music, 配音) as a local path.
func (p *Mix) fetch(ctx context.Context, j core.Job, id, dir string, kinds ...string) (string, error) {
	a, err := p.Media.MixAsset(ctx, j.UserID, id, kinds...)
	if err != nil {
		return "", err
	}
	path, _, err := p.Media.MixFetch(ctx, a, dir)
	return path, err
}

// cut makes every piece a segment, one material at a time (fetched, its
// pieces cut, then removed: one original on disk at most), and joins them.
// Fetching and FFmpeg have renderLimit, besides the time spent placing
// subjects (ctx allows renderLimit+focusTime).
func (p *Mix) cut(ctx context.Context, j core.Job, job mixrender.Job, assets []media.MixAsset, pieces []mixplan.Piece, focus *focuser, out string) (seconds, made float64, err error) {
	segs, lengths := make([]string, len(pieces)), make([]float64, len(pieces))
	started := time.Now()
	limited := func() (context.Context, context.CancelFunc) {
		return context.WithDeadline(ctx, started.Add(renderLimit+focus.spent))
	}
	pullBack := make([]bool, len(pieces))
	if job.Director || job.Look != "" || mixplan.OnFrames(pieces) {
		job.CutDuration = mixplan.Round(mixplan.Length(pieces, 0))
		reverse := false
		for k, piece := range pieces {
			if piece.Clip.Image {
				pullBack[k] = reverse
				reverse = !reverse
			}
		}
	}
	for i, a := range assets {
		key := fmt.Sprint(i)
		var path string
		var temp bool
		for k, piece := range pieces {
			if piece.Clip.Path != key {
				continue
			}
			if path == "" {
				var err error
				fetch, cancel := limited()
				path, temp, err = p.Media.MixFetch(fetch, a, job.Dir)
				cancel()
				if err != nil {
					return 0, 0, fmt.Errorf("%w：%v", errMaterialGone, err)
				}
			}
			job.PullBack = pullBack[k]
			if job.Director { // not a confirmed board: its cuts stay exactly as approved
				piece = p.skipDark(ctx, path, piece)
				pieces[k].In, pieces[k].Out = piece.In, piece.Out // cover and 跨任务去重 see the real cut
			}
			piece.Focus = p.focus(ctx, job, path, piece, key, focus)
			piece.Clip.Path, segs[k] = path, filepath.Join(job.Dir, fmt.Sprintf("seg%03d.mp4", k))
			seg, cancel := limited()
			d, err := p.Renderer.Segment(seg, piece, job, segs[k])
			cancel()
			if err != nil {
				return 0, 0, err
			}
			lengths[k] = d
			if j.Input.Mix.Style == core.AutoFilm && d+0.12 < piece.Seconds()+piece.Tail {
				return 0, 0, &mixrender.InputError{Cause: "素材实际时长短于选中的镜头"}
			}
		}
		if temp {
			_ = os.Remove(path)
		}
		_ = p.Store.Progress(ctx, j, 20+60*(i+1)/len(assets), "正在剪辑…")
	}
	join, cancel := limited()
	defer cancel()
	// made: what the segments as measured add up to (the cut Join makes).
	for _, d := range lengths {
		made += d
	}
	if job.Look != "" || mixplan.OnFrames(pieces) { // joined on the planned frames, whatever each file came to
		job.Seams, made = mixrender.Seams(pieces), job.CutDuration
	}
	made -= mixplan.Overlap(job.Style, pieces) * float64(max(0, len(lengths)-1))
	if job.CutDuration > 0 {
		made = min(made, job.CutDuration)
	}
	seconds, err = p.Renderer.Join(join, job, segs, lengths, out)
	return seconds, made, err
}

// mixSeed: the job's own arrangement, the same every time it renders.
func mixSeed(id string) uint64 {
	seed, _ := strconv.ParseUint(core.Digest(id)[:16], 16, 64)
	return seed
}

// beats are the music's beats over the cut (the music loops), none when it
// has no clear beat or cannot be read: the cut is then left as planned.
func (p *Mix) beats(ctx context.Context, music string, length float64) []float64 {
	once, err := p.Renderer.Duration(ctx, music)
	if err != nil {
		return nil
	}
	beats, err := p.Renderer.Beats(ctx, music, min(once, length+2))
	if err != nil {
		return nil
	}
	return mixplan.Loop(beats, once, length+1)
}
