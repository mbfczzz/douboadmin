// Package arkimage generates the fixed Seedream models at 火山方舟 itself
// (key "arkimage:<id>"), with the 火山方舟官方生成 key. Parameters, sizes and
// prices follow the official docs (2026-11): 「Doubao Seedream 5.5 教程」,
// 「图片生成 API」 and 「模型价格 · 图片生成」 (元/张, ×10 for points).
package arkimage

import (
	"doubo/server/internal/core"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
)

// Spec is one fixed model as 火山方舟 documents it.
type Spec struct {
	ID, Name string
	MaxRefs  int                // input pictures (图生图), each ≤ 30 MB
	Prices   map[string]float64 // points per output picture, by resolution
	RefPrice float64            // points per input picture
}

// Seedream 5.5: output 0.13 元/张 up to 2.61M pixels, 0.23 up to 4.63M,
// 0.52 up to 8.3M (our 1K, 2K and 4K sizes fall in these tiers); each input
// picture 0.05 元.
var Models = []Spec{
	{ID: "doubao-seedream-5-5-261028", Name: "Seedream 5.5", MaxRefs: 10,
		Prices: map[string]float64{"1k": 1.3, "2k": 2.3, "4k": 5.2}, RefPrice: 0.5},
}

var (
	Resolutions = []string{"1k", "2k", "4k"}
	Ratios      = []string{"1:1", "4:3", "3:4", "16:9", "9:16", "3:2", "2:3", "21:9"}
	Modes       = []string{"t2i", "i2i"}
)

// sizes are the WxH sent for each resolution and ratio: 1K and 2K are 方舟's
// own table (「宽高像素参考值」); 4K is the largest of each ratio within the
// 2880×2880-pixel ceiling and the documented longest side, 3840 (16:9 is
// 3840×2160); 21:9 stops at that side.
var sizes = map[string]map[string]string{
	"1k": {"1:1": "1024x1024", "4:3": "1152x864", "3:4": "864x1152", "16:9": "1424x800", "9:16": "800x1424", "3:2": "1248x832", "2:3": "832x1248", "21:9": "1568x672"},
	"2k": {"1:1": "2048x2048", "4:3": "2368x1776", "3:4": "1776x2368", "16:9": "2816x1584", "9:16": "1584x2816", "3:2": "2496x1664", "2:3": "1664x2496", "21:9": "3136x1344"},
	"4k": {"1:1": "2880x2880", "4:3": "3264x2448", "3:4": "2448x3264", "16:9": "3840x2160", "9:16": "2160x3840", "3:2": "3504x2336", "2:3": "2336x3504", "21:9": "3840x1648"},
}

// Size is the WxH for a resolution and ratio.
func Size(resolution, ratio string) (string, error) {
	if size := sizes[strings.ToLower(resolution)][ratio]; size != "" {
		return size, nil
	}
	return "", fmt.Errorf("该模型不支持所选清晰度或画幅")
}

// Label is the name a new row gets, marked 官方 (made at 火山方舟 itself).
func (s Spec) Label() string { return s.Name + " 官方" }

// ModelID is the 模型管理 row of a fixed model.
func ModelID(id string) string { return "arkimage-" + id }

// Apply sets the fixed, official fields on a row (prices stay the operator's).
func (s Spec) Apply(m *core.Model) {
	m.Key, m.Kind = core.ArkImagePrefix+s.ID, "image"
	m.Resolutions, m.Ratios, m.Durations, m.Qualities = slices.Clone(Resolutions), slices.Clone(Ratios), []int{}, []string{}
	m.Modes, m.Operations, m.ReferenceTypes = slices.Clone(Modes), []string{"generation"}, []string{"image"}
	m.ParamsSchema, _ = json.Marshal(map[string]any{"modes": Modes, "aspect": Ratios, "resolution": Resolutions,
		"edit_images": map[string]int{"min": 1, "max": s.MaxRefs}})
	m.PriceModifiers = json.RawMessage("{}")
}

// Defaults are the operator-editable settings a new row starts with.
func (s Spec) Defaults() core.ModelSettings {
	ref := s.RefPrice
	// Shown under the model in the mini-program: no vendor or cost basis.
	return core.ModelSettings{Description: "支持文生图和多图参考，按实际生成张数计费",
		MaxRefImages: s.MaxRefs, MaxRefImageSizeMB: 30, RefImagePrice: &ref,
		PriceMatrix: map[string]map[string]float64{"default": prices(s)}}
}

func prices(s Spec) map[string]float64 {
	out := map[string]float64{}
	for k, v := range s.Prices {
		out[k] = v
	}
	return out
}
