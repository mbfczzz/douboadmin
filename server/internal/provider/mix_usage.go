package provider

import (
	"context"
	"doubo/server/internal/core"
	"doubo/server/internal/media"
	"doubo/server/internal/mixplan"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"time"
)

// 跨任务去重: the parts of a video each of the user's mixes showed
// (mix_usage, per user and video), so the next mix shows others.
type mixUse struct {
	Job   string       `json:"job"`
	Batch string       `json:"batch,omitempty"`
	At    time.Time    `json:"at"`
	Spans [][2]float64 `json:"spans"`
}

const (
	usesKept  = 20                  // the latest mixes of a video remembered
	usesFresh = 30 * 24 * time.Hour // older ones no longer steer a new mix
)

func usageID(user, asset string) string { return core.Digest(user + "\x00" + asset)[:32] }

// used is what the user's mixes finished before this one was made showed of
// a video: the same every time this one renders.
func (p *Mix) used(ctx context.Context, j core.Job, assetID string) [][2]float64 {
	row, err := p.Store.Get(ctx, "mix_usage", usageID(j.UserID, assetID))
	if err != nil {
		return nil
	}
	var v struct {
		Uses []mixUse `json:"uses"`
	}
	_ = json.Unmarshal(row.Data, &v)
	out := [][2]float64{}
	made := j.CreatedAt
	if made.IsZero() { // a board preview, not a job: what is finished by now
		made = time.Now()
	}
	for _, u := range v.Uses {
		if j.Input.Mix != nil && j.Input.Mix.Pool != nil && u.Batch != "" && u.Batch == j.Input.Mix.Batch {
			continue // a batch of a 素材库 deals its slices out itself
		}
		if u.Job != j.ID && !u.At.After(made) && made.Sub(u.At) < usesFresh {
			out = append(out, u.Spans...)
		}
	}
	return out
}

// remember keeps what this mix showed of each video (best effort), one
// entry per video however many times the mix lists it.
func (p *Mix) remember(ctx context.Context, j core.Job, assets []media.MixAsset, pieces []mixplan.Piece) {
	shown, order := map[string][][2]float64{}, []media.MixAsset{}
	for i, a := range assets {
		for _, piece := range pieces {
			if piece.Clip.Path == fmt.Sprint(i) && !piece.Clip.Image {
				if _, seen := shown[a.ID]; !seen {
					order = append(order, a)
				}
				shown[a.ID] = append(shown[a.ID], [2]float64{piece.In, piece.Out})
			}
		}
	}
	for _, a := range order {
		spans := shown[a.ID]
		for range 3 { // another mix of the video may write at once
			id := usageID(j.UserID, a.ID)
			row, err := p.Store.Get(ctx, "mix_usage", id)
			if err != nil && !errors.Is(err, core.ErrNotFound) {
				break
			}
			var v struct {
				Uses []mixUse `json:"uses"`
			}
			_ = json.Unmarshal(row.Data, &v)
			if slices.ContainsFunc(v.Uses, func(u mixUse) bool { return u.Job == j.ID }) {
				break // kept already (this mix saved before, then rendered again)
			}
			v.Uses = append(v.Uses, mixUse{Job: j.ID, Batch: j.Input.Mix.Batch, At: time.Now().UTC(), Spans: spans})
			if len(v.Uses) > usesKept {
				v.Uses = v.Uses[len(v.Uses)-usesKept:]
			}
			if _, err = p.Store.Put(ctx, "mix_usage", core.Record{ID: id, Owner: j.UserID, Data: core.Data(v)}, row.Version); !errors.Is(err, core.ErrConflict) {
				break
			}
		}
	}
}
