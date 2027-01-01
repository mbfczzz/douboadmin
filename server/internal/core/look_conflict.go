package core

import (
	"regexp"
	"strings"
)

var (
	rejectedLight = regexp.MustCompile(`(?:不用|不要|别|不许|禁止|避免|拒绝|取消|不需要)(?:打|有|用|再|使用|出现|加|开|拍|任何|明显的|强烈的)*(暖(?:色|黄|白)?[灯光]|冷(?:色|白)?[灯光]|台灯|顶光|逆光|柔光|硬光|窗光|侧光|顺光|月光|烛光|日光)`)
	brightTime    = regexp.MustCompile(`白天|白昼|日间|日出|清晨|早晨|正午|中午|午后|下午|阳光`)
	darkTime      = regexp.MustCompile(`夜[晚景色幕里间空]|深夜|雨夜|夜雨|晚上|入夜|月光`)
	colored       = regexp.MustCompile(`肤色|饱和|原色|彩色|暖色|冷色|点色|色温|[红蓝绿黄橙青紫棕粉金][灰黄绿褐白红蓝紫]?色`)
	rejectsMono   = regexp.MustCompile(`(?:不(?:要|用|做)|别|取消|避免|拒绝)(?:纯|再|用|做成|做)*(?:黑白|灰阶)|(?:改成|恢复|用回|全片|要)彩色`)
	orbitShot     = regexp.MustCompile(`绕着?(?:人物|女主|男主|主体|模特|产品|商品|她|他)(?:转|移动)?(?:半|一|小半|大半)(?:圈|周)`)
)

func localLook(q string) bool {
	return localView.MatchString(q) && !lockEvery.MatchString(q)
}

func bannedSource(q, row string) bool {
	if localLook(q) {
		return false
	}
	for _, g := range rejectedLight.FindAllStringSubmatch(q, -1) {
		switch {
		case startsWithAny(g[1], "暖", "冷"):
			if strings.Contains(row, string([]rune(g[1])[0])) {
				return true
			}
		case strings.Contains(row, g[1]):
			return true
		}
	}
	return false
}

// Apply global instructions to optional photography fields only. A
// mixed-light scene and separate directions per shot stay with the author.
func (d photography) lightConflict(value string) bool {
	q := d.brief
	if localLook(q) {
		return false
	}
	positive := absentFromFrame.ReplaceAllString(value, "")
	if bannedSource(q, positive) {
		return true
	}
	want, got := keyOf(q), keyOf(positive)
	if oppositeKey(want, got) {
		return true
	}
	if want != "" && !strings.Contains(positive, want) &&
		(containsAny(q, "改用", "改成", "只用", "换成", "改为") || strings.Contains(value, "唯一主光")) {
		return true
	}
	q = absentFromFrame.ReplaceAllString(q, "")
	day, night := brightTime.MatchString(q), darkTime.MatchString(q)
	if day != night && (day && darkTime.MatchString(positive) || night && brightTime.MatchString(positive)) {
		return true
	}
	return containsAny(q, "清晨", "早晨", "日出") && containsAny(positive, "午后", "正午", "黄昏", "夕阳") ||
		containsAny(q, "夕阳", "黄昏", "日落") && containsAny(positive, "清晨", "早晨", "日出")
}

func angleConflict(q, row string) bool {
	if localLook(q) {
		return false
	}
	want, got := chosenAngle(q), chosenAngle(row)
	if want == "" || got == "" {
		return false
	}
	if strings.Contains(want, got) || strings.Contains(got, want) {
		return false
	}
	// A low angle and an over-the-shoulder view can describe the same shot.
	for _, pair := range [][2]string{{"俯", "仰"}, {"平视", "俯"}, {"平视", "仰"}, {"低机位", "高机位"}} {
		a, b := pair[0], pair[1]
		if strings.Contains(want, a) && strings.Contains(got, b) || strings.Contains(want, b) && strings.Contains(got, a) {
			return true
		}
	}
	return false
}
