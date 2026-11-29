package provider

import (
	"context"
	"doubo/server/internal/core"
	"doubo/server/internal/store"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
)

// videoLengths tells the Agent the lengths the published video models make
// (as the mini-program lists them), so a plan asks for one that exists: a
// length no model has is generated at the nearest one instead.
func videoLengths(ctx context.Context, s store.Store) string {
	rows, err := store.AllRecords(ctx, s, "models", "")
	if err != nil {
		return ""
	}
	seen := []int{}
	for _, row := range rows {
		var m core.Model
		if json.Unmarshal(row.Data, &m) != nil || !m.Usable() || m.Kind != "video" {
			continue
		}
		if m = m.Effective(); !m.Usable() {
			continue
		}
		for _, d := range m.Durations {
			if d >= 1 && d <= 30 && !slices.Contains(seen, d) {
				seen = append(seen, d)
			}
		}
	}
	if len(seen) == 0 {
		return ""
	}
	return "\n现在能生成的视频时长（秒）：" + lengthRuns(seen) + "。视频方案的 duration 和时间轴只能用这些时长；用户要的时长不在其中时，用最接近的一个，并在回复里说明。"
}

// lengthRuns: 4,5,…,15,30 → 4–15、30.
func lengthRuns(lengths []int) string {
	slices.Sort(lengths)
	parts := []string{}
	for i := 0; i < len(lengths); {
		j := i
		for j+1 < len(lengths) && lengths[j+1] == lengths[j]+1 {
			j++
		}
		switch {
		case j == i:
			parts = append(parts, fmt.Sprint(lengths[i]))
		case j == i+1:
			parts = append(parts, fmt.Sprint(lengths[i]), fmt.Sprint(lengths[j]))
		default:
			parts = append(parts, fmt.Sprintf("%d–%d", lengths[i], lengths[j]))
		}
		i = j + 1
	}
	return strings.Join(parts, "、")
}
