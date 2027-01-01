package core

import (
	"regexp"
	"strings"
)

const clipUnit = `(?:每一?[个条]?[段集条]|单[段集])` + clipTiming

var (
	clipWindow   = regexp.MustCompile(clipUnit + `(` + clipNumber + `)(?:秒钟?|s)?[-—–~～到至](` + clipNumber + `)(?:秒钟?|s\b)`)
	clipCeiling  = regexp.MustCompile(clipUnit + `(?:(?:最多|最长|(?:不|别|不要)超过)(` + clipNumber + `)(?:秒钟?|s\b)|(` + clipNumber + `)(?:秒钟?|s)(?:以内|之内))`)
	clipMinutes  = regexp.MustCompile(clipUnit + `(半|` + clipNumber + `)分钟`)
	previousPart = regexp.MustCompile(`第(` + clipNumber + `)[段集][、和与，,]$`)
)

func (c *clipRequest) readBounds(text string) {
	if g := clipWindow.FindStringSubmatch(text); g != nil {
		c.low, c.high = filmNumber(g[1]), filmNumber(g[2])
		c.conflict = c.low < 1 || c.low > c.high
	}
	if g := clipCeiling.FindStringSubmatch(text); g != nil {
		if n := filmNumber(g[1] + g[2]); c.high == 0 || c.high > n {
			c.high = n
		}
		c.conflict = c.conflict || c.high < 1 || c.low > c.high
	}
	if g := clipMinutes.FindStringSubmatchIndex(text); g != nil && !refusedTime.MatchString(text[:g[0]]) {
		raw := sub(text, g, 1)
		if raw == "半" {
			c.each = 30
		} else if n := filmNumber(raw); n > 0 && n <= MaxVideoSeconds/60 {
			c.each = n * 60
		} else {
			c.conflict = true
		}
	}
}

// “最后5秒定格” belongs to the closing shot. “前两段各十秒，最后五秒”
// explicitly accounts for the remaining part.
func (c clipRequest) isClipDuration(phrase, rest string) bool {
	if startsWithAny(rest, "后", "时", "处", "内", "以内", "之后", "之内", "以前", "开始", "结束时") {
		return false
	}
	if !strings.HasPrefix(phrase, "最后") || containsAny(phrase, "段", "集") {
		return true
	}
	return len(c.fixed) == c.count-1 && (rest == "" || startsWithAny(rest, "，", ",", "。", "；", "！", "\n", "钟"))
}

func (c *clipRequest) sharesDuration(prefix string, n int) {
	for {
		match := previousPart.FindStringSubmatchIndex(prefix)
		if match == nil {
			return
		}
		i := filmNumber(sub(prefix, match, 1))
		if i < 1 || i > c.count || c.fixed[i] != 0 && c.fixed[i] != n {
			c.conflict = true
			return
		}
		c.fixed[i] = n
		prefix = prefix[:match[0]]
	}
}

func (c clipRequest) accepts(i, n int) bool {
	return (c.at(i) == 0 || c.at(i) == n) && n >= c.low && (c.high == 0 || n <= c.high)
}

// No total was specified. Keep any acceptable model proposal for the
// other parts. For a bound, prefer the nearest supported value inside it.
func (c clipRequest) fill(parts []FilmPart, allowed []int) bool {
	if c.count != len(parts) || len(parts) < 2 {
		return false
	}
	for i, p := range parts {
		if usablePart(p.Seconds, allowed) && c.accepts(i+1, p.Seconds) {
			continue
		}
		want := min(max(0, p.Seconds), MaxVideoSeconds)
		best, gap := 0, MaxVideoSeconds+1
		for n := 1; n <= MaxVideoSeconds; n++ {
			if !c.accepts(i+1, n) || !usablePart(n, allowed) || len(allowed) == 0 && n < shortestFilm {
				continue
			}
			if dist := max(n-want, want-n); dist < gap {
				gap, best = dist, n
			}
		}
		if best == 0 {
			return false
		}
		parts[i].Seconds = best
	}
	return true
}
