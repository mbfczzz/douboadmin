package provider

import (
	"context"
	"doubo/server/internal/billing"
	"doubo/server/internal/core"
	"doubo/server/internal/store"
	"encoding/json"
	"errors"
)

// MixCharge is one line of what a mix cost, for the administrator's detail:
// a made sound (music, cut, sound, translate, separate), its 配音 (voice) or
// its planning (plan).
type MixCharge struct {
	Part    string  `json:"part"`
	Seconds float64 `json:"seconds,omitempty"`
	AtMost  bool    `json:"atMost,omitempty"` // the relay did not say how long it is
	Times   int     `json:"times,omitempty"`
	Units   int64   `json:"units"`
	CostFen int64   `json:"costFen,omitempty"` // 分, at the supplier's list price
	kind    string
}

func chargedUnits(list []MixCharge) (total int64) {
	for _, c := range list {
		total += c.Units
	}
	return total
}

// supplierFen is the supplier's price: SoundPriceDefaults, at 1 元 = 10 积分.
func supplierFen(kind string, seconds float64) int64 {
	units, _ := billing.SoundUnits(core.Model{}, kind, seconds)
	return units * 10 / core.PointScale
}

// madeSound is the record of a made sound's turn, empty when there is none.
func madeSound(ctx context.Context, s store.Store, id string) (Execution, error) {
	var e Execution
	row, err := s.Get(ctx, "executions", id)
	if errors.Is(err, core.ErrNotFound) {
		return e, nil
	}
	if err == nil {
		err = json.Unmarshal(row.Data, &e)
	}
	return e, err
}

// MixBill is what a mix was settled on. Before that (or when it failed) it
// is the sounds made so far, which the supplier has charged for already:
// settled is false and their Units are 0.
func MixBill(ctx context.Context, s store.Store, j core.Job, e Execution) (list []MixCharge, settled bool, err error) {
	if len(e.MixCharges) > 0 {
		return e.MixCharges, true, nil
	}
	parts, err := soundParts(ctx, s, j.Input)
	for _, c := range parts {
		made, e := madeSound(ctx, s, soundID(j, c.Part))
		if e != nil {
			return nil, false, e
		}
		if made.Result == "" {
			continue
		}
		if c.Seconds, c.AtMost = made.SoundSeconds, made.SoundSeconds <= 0; !c.AtMost {
			c.CostFen = supplierFen(c.kind, c.Seconds)
		}
		list = append(list, c)
	}
	return list, false, err
}
