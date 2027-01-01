package core

import (
	"fmt"
	"math"
	"strings"
)

// The duration chosen on the generation page can differ from the card.
// Don't bill for a second run of the last shots. Only the reference
// template for an unqualified person swap has this constraint.
func CheckSwapDuration(in JobInput, seconds float64, lengths []int) error {
	if in.Kind != "video" || NormalizeGenerationMode(in.Mode) == VideoEdit ||
		seconds <= 0 || float64(in.Duration) <= seconds+1.5 || in.RecastMode != "" || in.TemplateID != "" {
		return nil
	}
	prompt := in.Prompt
	if !strings.Contains(prompt, "参考@视频1的场景、"+ShotOrder) ||
		!strings.Contains(prompt, "【动作】替换后的人物接替原角色的动作") ||
		containsAny(prompt, "【修改】", "【声音】", "延长", "加长", "放慢", "慢动作", "补拍", "续拍", "续写", "扩展", slower) ||
		SwapsForATime(prompt) {
		return nil
	}
	if people, video := SwappedOut(prompt); video != 1 || len(people) == 0 {
		return nil
	}
	best, distance := 0, math.Inf(1)
	for _, n := range lengths {
		if d := math.Abs(float64(n) - seconds); n > 0 && d < distance {
			best, distance = n, d
		}
	}
	choice := "请换用支持原片时长的模型"
	if distance <= 1.5 {
		choice = fmt.Sprintf("只换人物请选择 %d 秒", best)
	}
	return fmt.Errorf("原片约 %s 秒，生成 %d 秒可能重复镜头。%s。如需加长，请注明如何延长，比如放慢动作。", trimNumber(math.Round(seconds*10)/10), in.Duration, choice)
}
