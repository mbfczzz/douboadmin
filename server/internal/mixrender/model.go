package mixrender

import (
	"context"
	"doubo/server/internal/core"
	"doubo/server/internal/store"
	"encoding/json"
	"errors"
	"strconv"
)

// What the fixed AI混剪 row offers: target lengths, frames and the
// default price (points per second of the cut; the operator sets their own
// in 模型管理 → 积分矩阵). Rendering costs this server's CPU; the 配音 is the
// relay's.
var (
	MixDurations   = []int{10, 15, 20, 30, 45, 60}
	MixResolutions = []string{"720p", "1080p"}
	MixRatios      = []string{"9:16", "16:9", "1:1"}
	defaultPerSec  = map[string]float64{"720p": 1, "1080p": 2}
)

// apply sets the fixed capabilities on the row.
func apply(m *core.Model) {
	labels := []string{}
	for _, d := range MixDurations {
		labels = append(labels, strconv.Itoa(d))
	}
	m.Key, m.Kind = core.MixKey, "mix"
	m.Resolutions, m.Ratios, m.Durations, m.Qualities = append([]string{}, MixResolutions...), append([]string{}, MixRatios...), append([]int{}, MixDurations...), []string{}
	m.Modes, m.Operations, m.ReferenceTypes = []string{}, []string{"mix"}, []string{"image", "video", "audio"}
	m.ParamsSchema, _ = json.Marshal(map[string]any{"aspect": MixRatios, "resolution": MixResolutions, "duration": labels})
	m.PriceModifiers, m.Points, m.CreditCost = json.RawMessage("{}"), 0, 0
}

func defaults() core.ModelSettings {
	matrix := map[string]map[string]float64{}
	for _, d := range MixDurations {
		row := map[string]float64{}
		for res, rate := range defaultPerSec {
			row[res] = rate * float64(d)
		}
		matrix[strconv.Itoa(d)+"s"] = row
	}
	return core.ModelSettings{Description: "在本站服务器上剪辑用户自己的素材，按成片秒数计费（素材不足目标时长时按实际成片时长结算）", PriceMatrix: matrix}
}

// Ensure lists AI混剪 in 模型管理 at start. Its capabilities are restored
// every time; the operator's name, order, shelf state and settings (prices
// included) are kept, and a deleted row stays deleted. It is usable only
// while this server can render (FFmpeg installed: ready).
func Ensure(ctx context.Context, s store.Store, ready bool) error {
	row, err := s.Get(ctx, "models", core.MixModelID)
	if errors.Is(err, core.ErrNotFound) {
		m := core.Model{ID: core.MixModelID, Name: "AI混剪", Published: true, Available: ready, Sort: 900, Settings: defaults()}
		apply(&m)
		if _, err = s.Put(ctx, "models", core.Record{ID: m.ID, Data: core.Data(m)}, 0); err != nil && !errors.Is(err, core.ErrConflict) {
			return err
		}
		return nil
	}
	if err != nil {
		return err
	}
	var m core.Model
	if json.Unmarshal(row.Data, &m) != nil {
		return nil
	}
	before := string(core.Data(m))
	apply(&m)
	m.Available = ready
	if len(m.Settings.PriceMatrix) == 0 {
		m.Settings.PriceMatrix = defaults().PriceMatrix
	}
	if string(core.Data(m)) == before {
		return nil
	}
	if _, err = s.Put(ctx, "models", core.Record{ID: m.ID, Data: core.Data(m)}, row.Version); err != nil && !errors.Is(err, core.ErrConflict) {
		return err
	}
	return nil
}
