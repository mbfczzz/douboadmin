package core

import (
	"fmt"
	"math"
	"strconv"
)

// MaxReferenceVideoTotal is the longest total an operator can set.
const MaxReferenceVideoTotal = 600

// validateReferenceVideoTotal: on, the total is 1–600 seconds, for a video
// model; off, the seconds are only kept for the next time it is turned on.
func (s ModelSettings) validateReferenceVideoTotal(m Model) error {
	if s.ReferenceVideoTotalSeconds < 0 || s.ReferenceVideoTotalSeconds > MaxReferenceVideoTotal {
		return fmt.Errorf("参考视频总时长上限应为 1–%d 秒", MaxReferenceVideoTotal)
	}
	if !s.ReferenceVideoTotal {
		return nil
	}
	if m.Kind != "video" {
		return fmt.Errorf("参考视频总时长限制只适用于视频模型")
	}
	if s.ReferenceVideoTotalSeconds < 1 {
		return fmt.Errorf("请填写参考视频总时长上限（1–%d 秒）", MaxReferenceVideoTotal)
	}
	return nil
}

// ReferenceVideoTotalError refuses a job whose reference videos together run
// longer than the operator's total (nil while the limit is off or kept). A
// tenth of a second is allowed for how files record their length.
func ReferenceVideoTotalError(m Model, seconds []float64) error {
	s := m.Settings
	if !s.ReferenceVideoTotal || s.ReferenceVideoTotalSeconds < 1 {
		return nil
	}
	total := 0.0
	for _, n := range seconds {
		total += n
	}
	if total <= float64(s.ReferenceVideoTotalSeconds)+0.1 {
		return nil
	}
	shown := strconv.FormatFloat(math.Ceil(total*10)/10, 'f', -1, 64)
	return ReferenceVideoError(fmt.Sprintf("参考视频合计 %s 秒，超过此模型的 %d 秒上限", shown, s.ReferenceVideoTotalSeconds))
}
