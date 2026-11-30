package billing

import (
	"doubo/server/internal/core"
	"fmt"
	"strings"
)

// 火山方舟 Seedream is 后付费 like Seedance: a job holds the most it can cost
// (one picture at its resolution's price plus each input picture) and is
// charged what 方舟 reports, never more than the hold, the rest returned.

// ArkImageHold is the most a job can cost.
func ArkImageHold(m core.Model, in core.JobInput) (int64, error) {
	return ArkImageUnits(m, in, 1, len(in.Assets))
}

// ArkImageUnits prices pictures made and read at the model's rates: points
// per picture by resolution (定价表) and per input picture.
func ArkImageUnits(m core.Model, in core.JobInput, images, inputImages int) (int64, error) {
	price, ok := m.Settings.PriceMatrix["default"][strings.ToLower(in.Resolution)]
	if !ok {
		return 0, fmt.Errorf("%s 尚未定价，请联系管理员", strings.ToUpper(in.Resolution))
	}
	each, err := core.PointUnits(price)
	if err != nil {
		return 0, err
	}
	ref := int64(0)
	if m.Settings.RefImagePrice != nil {
		if ref, err = core.PointUnits(*m.Settings.RefImagePrice); err != nil {
			return 0, err
		}
	}
	return int64(max(images, 0))*each + int64(max(inputImages, 0))*ref, nil
}
