package api

import (
	"fmt"
	"math"
	"strconv"

	"doubo/server/internal/core"
)

// audioLengthsError refuses reference audio the model cannot take: one
// shorter than 2 s or longer than its limit, or all together longer (火山方
// 舟 Seedance: 2.0 15 s, 2.5 30 s; 模型配置 → 参考音频时长). Audio uploaded
// before lengths were read (0) is left to the supplier.
func audioLengthsError(m core.Model, lengths []float64) error {
	// tolerance: an MP3 measures a little longer than it sounds (the
	// encoder's padding): a recording stopped at the limit still fits.
	const tolerance = 0.3
	limit, total := core.RefAudioSeconds(m), 0.0
	for i, d := range lengths {
		n := i + 1
		if d <= 0 {
			continue
		}
		total += d
		switch {
		case d < core.MinRefAudioSeconds:
			return fmt.Errorf("参考音频%d 只有 %s 秒，%s 的参考音频至少 %d 秒", n, strconv.FormatFloat(math.Floor(d*10)/10, 'f', -1, 64), m.Name, core.MinRefAudioSeconds)
		case d > float64(limit)+tolerance:
			return fmt.Errorf("参考音频%d 时长 %s 秒，%s 最长只能参考 %d 秒，请剪短后再提交", n, seconds(d), m.Name, limit)
		}
	}
	if total > float64(limit)+tolerance {
		return fmt.Errorf("参考音频总时长 %s 秒，%s 的参考音频加起来不能超过 %d 秒", seconds(total), m.Name, limit)
	}
	return nil
}

func seconds(d float64) string { return strconv.FormatFloat(math.Ceil(d*10)/10, 'f', -1, 64) }
