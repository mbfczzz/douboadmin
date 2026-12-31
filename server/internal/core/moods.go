package core

import (
	"regexp"
	"slices"
)

// axes are what a film can be only one way of, by the words for its two ends: its tone, its
// light, how it is to feel.
var axes = [][2]*regexp.Regexp{
	{regexp.MustCompile(`[冷蓝绿]`), regexp.MustCompile(`[暖黄橙红]`)},
	{regexp.MustCompile(`亮|高调`), regexp.MustCompile(`[暗昏]|低调`)},
	{regexp.MustCompile(`柔`), regexp.MustCompile(`[^生]硬|^硬|强对比`)},
	{regexp.MustCompile(`真实|写实|真人|像真`), regexp.MustCompile(`假|夸张|梦幻|卡通`)},
	{regexp.MustCompile(`搞笑|幽默|活泼|俏皮|轻松|欢快`), regexp.MustCompile(`严肃|正经|沉稳|庄重`)},
	{regexp.MustCompile(`高级|大气|高端`), regexp.MustCompile(`接地气|土气|廉价|朴[实素]`)},
	{regexp.MustCompile(`温馨|温暖|治愈|热闹|温柔|亲[和切]`), regexp.MustCompile(`冷清|高冷|冷艳|霸气|冷酷`)},
	{regexp.MustCompile(`正式|职业|商务`), regexp.MustCompile(`休闲|随意|日常|居家`)},
}

// ofMood: a wish is on one of these, not on the thing that has the colour ("红色的杯子").
var (
	ofMood = regexp.MustCompile(`色调|色彩|[冷暖](?:色|光)|偏[冷暖黄蓝绿红]|光线|打光|灯光|光影|亮度|[柔硬]光|气质|真实|写实|真人感|[太那这]么?假|像真|搞笑|幽默|严肃|活泼|正经|俏皮|沉稳|高级|接地气|土气|廉价|温馨|温暖|冷清|治愈|热闹|` +
		`(?:穿|打扮|衣服|服装|造型|^(?:不要|别|更|再|要)?(?:那么|这么|太)?)[^` + clauseEnd + `]{0,4}(?:正式|休闲|随意|时尚|日常)`)
	tint = regexp.MustCompile(`偏([红橙黄绿青蓝紫粉])`)
)

// sameMood: of two such wishes a later message ends the earlier one's, where they are for
// opposite ends, or one takes the other back. "光线柔和" and "光线亮一点" both hold.
func sameMood(a, b string) bool {
	if ofLook(a, hairWords) || ofLook(b, hairWords) || !ofMood.MatchString(a) || !ofMood.MatchString(b) {
		return false
	}
	if x, y := tint.FindStringSubmatch(a), tint.FindStringSubmatch(b); x != nil && y != nil && x[1] != y[1] {
		return true
	}
	return slices.ContainsFunc(axes, func(axis [2]*regexp.Regexp) bool {
		wants := func(wish string) int {
			first, other := axis[0].MatchString(wish), axis[1].MatchString(wish)
			switch {
			case first == other:
				return 0
			case first != refuses(wish):
				return 1
			}
			return -1
		}
		return wants(a)*wants(b) < 0 && !(refuses(a) && refuses(b))
	})
}
