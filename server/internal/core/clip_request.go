package core

import (
	"fmt"
	"regexp"
	"strings"
)

// Read how many clips, how long the whole film is, and the durations
// attached to particular parts separately. Never infer a per-part request
// from the length of a shot or a number in the script.
const clipNumber = `[0-9一二两三四五六七八九十]+`
const clipTiming = `(?:都|各|分别)?(?:再|按|是|要|为|做成|做|拍|用|给|改成|改为|调整为|时长|时间|长度|控制在|[：:])*`

var (
	orderedCount       = regexp.MustCompile(`(?:分|拆|切成|切为|共计|一共|总共|共|用|拍|做|只要|我要|想要)(?:成|为|开|出来|拍|做)?(` + clipNumber + `)(段|集|条)`)
	joinedCount        = regexp.MustCompile(`(` + clipNumber + `)(段|条)(?:合在一起|加起来|拼在一起|合起来)`)
	equalClips         = regexp.MustCompile(`(?:^|[，,。；;、\n]|分成?|拆成?|总共|一共|共|做|拍)(` + clipNumber + `)(段|集|条)[，,]?各` + clipTiming + `(` + clipNumber + `)(?:秒钟?|s\b)`)
	clipDurationPrefix = regexp.MustCompile(`(?:段|集|镜头|开头|结尾|最后)` + clipTiming + `$`)
	countFirst         = regexp.MustCompile(`(?:^|[，,。；;\n])(` + clipNumber + `)(段|集|条)(?:分别|分开|单独|依次|连续|逐一|各自|[，,]?每)`)
	orderedEach        = regexp.MustCompile(`(?:每一?[个条]?(?:段|集|条)|[单一][段集])` + clipTiming + `(` + clipNumber + `)(?:秒钟?|s\b)`)
	orderedTime        = regexp.MustCompile(`(?:第(` + clipNumber + `)[段集]|前(` + clipNumber + `)[段集]|最后(?:一[段集])?|末[段集])` + clipTiming + `(` + clipNumber + `)(?:秒钟?|s\b)`)
	orderedTotal       = regexp.MustCompile(`(?:总共|合计|共计|总计|总长|总时长|一共|整条|整部|全片|成片|片长|合在一起|加起来)(?:片子|视频|时长|长度|是|为|才|只|要|控制在|[：:])*(` + clipNumber + `)(?:秒钟?|s\b)`)
	beforeSplit        = regexp.MustCompile(`(` + clipNumber + `)(?:秒钟?|s\b)(?:的|钟|视频|片子|短片|成片|短剧|广告|片|整|要|请|帮我|[，,。；;])*[分拆](?:开|为|成)?` + clipNumber + `(?:段|条|集)`)
	rejectedSeries     = regexp.MustCompile(`(?:不(?:要|用|想|做)|不是(?:让你)?|别|取消)(?:再|分|拆|做|生成|拍|改|成|为|开|把|视频|我)*(?:` + clipNumber + `)(?:集|条|段)(?:视频)?(?:` + clipNumber + `(?:秒钟?|s\b))?`)
	independentClips   = regexp.MustCompile(`(?:分|拆)(?:开|为|成)?` + clipNumber + `条(?:视频)?(?:分别|连续|来拍|独立拍摄|分开拍)|` + clipNumber + `段(?:分开|分别|逐一|各自)(?:制作|生成|拍|出方案)`)
)

type clipRequest struct {
	count, each, total int
	low, high          int
	fixed              map[int]int // one-based
	conflict           bool
}

func positiveLength(text string, h []int, group int) int {
	if rejectsTime(text[:h[0]], text[h[1]:]) || refusedTime.MatchString(text[:h[0]]) {
		return 0
	}
	return filmNumber(sub(text, h, group))
}

func requestedClips(text string) (c clipRequest) {
	if !containsAny(text, "段", "集", "条") || filmSeveral.MatchString(text) || inRows.MatchString(text) {
		return c
	}
	text = strings.ReplaceAll(rejectedSeries.ReplaceAllString(outputSettings(text), ""), " ", "")
	text = strings.ReplaceAll(text, "个片段", "段")
	var count []string
	for _, g := range orderedCount.FindAllStringSubmatch(text, -1) {
		if filmNumber(g[1]) > 1 {
			count = g
			break
		}
	}
	if m := joinedCount.FindStringSubmatch(text); m != nil {
		count = m
	}
	if h := equalClips.FindStringSubmatchIndex(text); h != nil {
		if n := positiveLength(text, h, 3); n > 0 {
			count = []string{"", sub(text, h, 1), sub(text, h, 2)}
			c.each = n
		}
	}
	if count == nil {
		count = countFirst.FindStringSubmatch(text)
	}
	if count == nil || count[2] == "条" && !filmOne.MatchString(text) && !independentClips.MatchString(text) && !containsAny(text, "连续的", "拼起来", "连起来") {
		return clipRequest{}
	}
	c.count = filmNumber(count[1])
	if c.count <= 1 || c.count > MaxFilmParts {
		return clipRequest{}
	}
	c.readBounds(text)
	for _, h := range orderedEach.FindAllStringSubmatchIndex(text, -1) {
		if rangeTo.MatchString(text[h[1]:]) || startsWithAny(text[h[1]:], "内", "以内", "后", "钟后", "之内") {
			continue
		}
		if strings.HasPrefix(text[h[0]:], "一") && endsWithAny(text[:h[0]], "第", "最后", "前", "每", "下", "上", "十") {
			continue
		}
		if n := positiveLength(text, h, 1); n > 0 {
			c.conflict = c.conflict || c.each != 0 && c.each != n
			c.each = n
		}
	}
	c.readList(text)
	for _, h := range orderedTime.FindAllStringSubmatchIndex(text, -1) {
		if !c.isClipDuration(text[h[0]:h[1]], text[h[1]:]) {
			continue
		}
		n := positiveLength(text, h, 3)
		if n == 0 {
			continue
		}
		if c.fixed == nil {
			c.fixed = map[int]int{}
		}
		a, b := filmNumber(sub(text, h, 1)), filmNumber(sub(text, h, 2))
		if a > 0 {
			b = a
		} else if b > 0 {
			a = 1
		} else {
			a, b = c.count, c.count
		}
		if b > c.count {
			c.conflict = true
			continue
		}
		if a == b && strings.Contains(text[h[0]:h[1]], "各") {
			c.sharesDuration(text[:h[0]], n)
		}
		for i := a; i <= b; i++ {
			if v := c.fixed[i]; v != 0 && v != n {
				c.conflict = true
			}
			c.fixed[i] = n
		}
	}
	c.adjustOne(text)
	for _, re := range []*regexp.Regexp{orderedTotal, beforeSplit} {
		for _, h := range re.FindAllStringSubmatchIndex(text, -1) {
			if re == beforeSplit && clipDurationPrefix.MatchString(text[:h[0]]) {
				continue
			}
			if n := positiveLength(text, h, 1); n > 0 {
				c.conflict = c.conflict || c.total != 0 && c.total != n
				c.total = n
			}
		}
	}
	sum := 0
	for i := 1; i <= c.count; i++ {
		n := c.at(i)
		if n == 0 {
			return c
		}
		if n > MaxVideoSeconds || !c.accepts(i, n) {
			c.conflict = true
			return c
		}
		sum += n
	}
	c.conflict = c.conflict || c.total != 0 && c.total != sum
	if c.total == 0 {
		c.total = sum
	}
	return c
}

func (c clipRequest) at(i int) int {
	if v := c.fixed[i]; v != 0 {
		return v
	}
	return c.each
}
func (c clipRequest) specified() bool { return c.each != 0 || len(c.fixed) > 0 || c.high != 0 }
func (c clipRequest) matches(parts []FilmPart) bool {
	if c.conflict || c.count != 0 && c.count != len(parts) {
		return false
	}
	for i, p := range parts {
		if !c.accepts(i+1, p.Seconds) {
			return false
		}
	}
	return true
}
func (c clipRequest) note() string {
	if c.high > 0 && c.low > 0 {
		return fmt.Sprintf("每段只能在 %d 到 %d 秒之间选可用的时长。", c.low, c.high)
	}
	if c.high > 0 {
		return fmt.Sprintf("每段最多 %d 秒。", c.high)
	}
	if c.each > 0 && len(c.fixed) == 0 {
		return fmt.Sprintf("每段按用户指定的 %d 秒制作。", c.each)
	}
	var parts []string
	for i := 1; i <= c.count; i++ {
		if n := c.at(i); n > 0 {
			parts = append(parts, fmt.Sprintf("第%d段%d秒", i, n))
		}
	}
	if len(parts) == 0 {
		return ""
	}
	return strings.Join(parts, "，") + "。"
}

func (m AgentMemory) requestedRun(s *FilmStep, in JobInput) int {
	base := m.splitTotal(s, in)
	if s == nil || s.Part != 1 || s.From != "" || m.made() > 0 {
		return base
	}
	order := requestedClips(filmText(in.Prompt))
	if order.specified() {
		if order.total == 0 {
			return clockEnd(scriptCuts(in.Prompt))
		}
		return order.total
	}
	return base
}
