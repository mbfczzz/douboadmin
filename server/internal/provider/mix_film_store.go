package provider

import (
	"context"
	"doubo/server/internal/core"
	"doubo/server/internal/media"
	"doubo/server/internal/mixplan"
	"doubo/server/internal/store"
	"encoding/json"
	"errors"
)

// A worker may lose the storage acknowledgement, or stop between SaveMix
// and the final transaction. Only reuse the original job's own MP4.
func (p *Mix) recoverFilm(ctx context.Context, j core.Job, row core.Record, e Execution) (string, error) {
	id := media.ResultID(j.ID)
	saved, err := p.Store.Get(ctx, "assets", id)
	if errors.Is(err, core.ErrNotFound) {
		return "", nil
	}
	if err != nil {
		return "", ErrRetryLater
	}
	var file media.Asset
	if saved.Owner != j.UserID || json.Unmarshal(saved.Data, &file) != nil ||
		file.Key != "results/"+j.UserID+"/"+id+".mp4" || file.Type != "video/mp4" ||
		file.Size <= 0 || file.SecCheck == "risky" {
		return "", p.fail(ctx, &row, e, 0, "成片文件无法核对，请重新制作", "")
	}
	if file.Duration <= 0 {
		return "", nil // legacy asset without a duration: measure during render
	}
	var film mixplan.Film
	if json.Unmarshal(e.MixPicks, &film) == nil && film.Voice == "" { // a silent film made no 配音 to pay for
		options := *j.Input.Mix
		options.Narration = false
		j.Input.Mix = &options
	}
	if j.Input.Mix.CutSounds && (len(film.Scenes) < 2 || !p.made(ctx, soundID(j, "cut"))) { // nor a 转场音效 with no cut to lay it on, or not made
		options := *j.Input.Mix
		options.CutSounds = false
		j.Input.Mix = &options
	}
	ref := "asset:" + id
	if err := p.completeMix(ctx, j, row, e, ref); err != nil {
		return "", ErrPending
	}
	return ref, nil
}

// Even a delayed failure must not overwrite the new worker's progress.
func (p *Mix) saveFilmState(ctx context.Context, j core.Job, row *core.Record, e Execution) error {
	var updated core.Record
	err := p.Store.Atomic(ctx, func(tx store.Transaction) error {
		if err := tx.ProgressJob(j, 0); err != nil {
			return err
		}
		var err error
		updated, err = tx.Put("executions", core.Record{ID: row.ID, Data: core.Data(e)}, row.Version)
		return err
	})
	if err == nil {
		*row = updated
	}
	return err
}

// made: that audio turn succeeded.
func (p *Mix) made(ctx context.Context, id string) bool {
	r, err := p.Store.Get(ctx, "executions", id)
	var turn Execution
	return err == nil && json.Unmarshal(r.Data, &turn) == nil && turn.Phase == "succeeded"
}
