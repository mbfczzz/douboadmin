package core

import (
	"regexp"
	"strings"
)

const listedDuration = clipNumber + `(?:秒钟?|s)?`

var (
	clipList      = regexp.MustCompile(`[段集](?:拍摄?|做|生成)?[，,]?(?:时长|时间|分别|依次|各|是|为|[：:])+(` + listedDuration + `(?:[，,、/／]` + listedDuration + `)+)`)
	listedSeconds = regexp.MustCompile(clipNumber)
	relativeClip  = regexp.MustCompile(`(?:第(` + clipNumber + `)[段集]|最后一[段集]|末[段集])(?:再)?(多|加长|延长|少|减|缩短)(` + clipNumber + `)(?:秒钟?|s\b)(?:$|[，,。！；;])`)
)

// A list is meaningful only beside a clip count, with a time unit.
// A comma separating props, image numbers or shot numbers is not a list
// of durations. Never turn just the first number into a running time.
func (c *clipRequest) readList(q string) {
	h := clipList.FindStringSubmatchIndex(q)
	if h == nil {
		return
	}
	raw := sub(q, h, 1)
	if !endsWithAny(raw, "秒", "秒钟", "s") || startsWithAny(q[h[1]:], "任选", "都行", "都可以", "任选其一", "一条", "一段", "一集", "后", "出现") {
		return
	}
	numbers := listedSeconds.FindAllString(raw, -1)
	if len(numbers) != c.count {
		c.conflict = true
		return
	}
	c.each = 0
	c.fixed = make(map[int]int, c.count)
	for i, v := range numbers {
		n := filmNumber(v)
		if n < 1 || n > MaxVideoSeconds {
			c.conflict = true
		}
		c.fixed[i+1] = n
	}
}

// “每段10秒，末段多5秒” specifies a difference from a known base,
// not another five-second part.
func (c *clipRequest) adjustOne(q string) {
	if c.each == 0 {
		return
	}
	for _, h := range relativeClip.FindAllStringSubmatchIndex(q, -1) {
		index := c.count
		if h[2] >= 0 {
			index = filmNumber(sub(q, h, 1))
		}
		delta := positiveLength(q, h, 3)
		if delta == 0 {
			continue
		}
		if strings.Contains("少减缩短", sub(q, h, 2)) {
			delta = -delta
		}
		next := c.each + delta
		if index < 1 || index > c.count || next <= 0 || next > MaxVideoSeconds || c.fixed[index] != 0 && c.fixed[index] != next {
			c.conflict = true
			continue
		}
		if c.fixed == nil {
			c.fixed = map[int]int{}
		}
		c.fixed[index] = next
	}
}
