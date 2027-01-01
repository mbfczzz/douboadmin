package director

import (
	"encoding/json"
	"regexp"
	"strconv"
	"strings"
	"unicode"
)

func raw(v any) json.RawMessage {
	b, _ := json.Marshal(v)
	return b
}

func itoa(n int) string { return strconv.Itoa(n) }

func clip(s string, n int) string {
	if r := []rune(s); len(r) > n {
		return string(r[:n])
	}
	return s
}

// The patterns here read what machines write (file labels, sizes). None reads
// a wish.
var (
	label = regexp.MustCompile(`[@＠]?\s*(图片?|视频|音频)\s*([0-9０-９]{1,3})`)
	size  = regexp.MustCompile(`(?:^|[^0-9])([0-9]{3,4})\s*[pP]?(?:$|[^0-9])|(?:^|[^0-9])([1-8])\s*[kK]`)
	sides = regexp.MustCompile(`[0-9]{1,2}\s*[:：]\s*[0-9]{1,2}`)
	// sent is a file that the app sends along for its name alone, with or without
	// its mark ("图片2张" counts some; utils/agent-plan.ts, mention).
	sent = regexp.MustCompile(`([@＠]+\s*)?(图片|视频|音频)\s*([0-9]+)(\s*[张个幅份条段秒组套])?`)
)

// name is a file's label as the project writes it ("@图 1" is 图片1).
func name(s string) string {
	if m := label.FindStringSubmatch(s); m != nil {
		return canonical(m)
	}
	return strings.TrimSpace(strings.TrimLeft(s, "@＠"))
}

// where is where somebody is found, before what they are called; 视频博主 and
// 视频1中年男士 are names from their first or second word on.
var where = regexp.MustCompile(`^(?:[@＠]?\s*视频\s*[0-9]+|(?:这个|这段|原)?(?:视频|画面|片子?))\s*(?:(?:里面?|中|内)?的|里面?|[中内])`)

// calledIn is what somebody of a video is called, without the video ("视频1里的
// 长发女主播"): the prompt names that before the name.
func calledIn(who string) string {
	who = strings.TrimSpace(who)
	at := where.FindString(who)
	rest := strings.TrimSpace(who[len(at):])
	if end := lastOf(at); (end == "中" || end == "内") && strings.ContainsAny(firstOf(rest), "年国学等式分间部央向衣侧层") {
		rest = end + rest
	}
	if at = label.FindString(rest); rest == "" || at != "" && strings.HasPrefix(rest, at) && rest != at { // "视频1长发女主播"
		rest = strings.TrimSpace(strings.TrimPrefix(rest, at))
	}
	if rest == "" {
		return who
	}
	return rest
}

func canonical(m []string) string {
	kind := strings.TrimSuffix(m[1], "片")
	if kind == "图" {
		kind = "图片"
	}
	n, _ := strconv.Atoi(strings.Map(func(r rune) rune {
		if r >= '０' && r <= '９' {
			return r - '０' + '0'
		}
		return r
	}, m[2]))
	return kind + itoa(n)
}

// several are files told by one word and a list or a range of numbers.
var several = regexp.MustCompile(`(图片?|视频|音频)\s*([0-9]+(?:\s*(?:[-–—~～至到、,，和及/]|以及)\s*[0-9]+)+)`)

// eachNamed has every one of those by its own name ("图片1、2" is 图片1、图片2).
func eachNamed(s string) string {
	return several.ReplaceAllStringFunc(s, func(m string) string {
		p, out, last := several.FindStringSubmatch(m), []string{}, 0
		numbers := number.FindAllStringIndex(strings.ReplaceAll(p[2], "-", "~"), -1)
		for i, at := range numbers {
			n, _ := strconv.Atoi(strings.ReplaceAll(p[2], "-", "~")[at[0]:at[1]])
			if i > 0 && strings.ContainsAny(p[2][numbers[i-1][1]:at[0]], "-–—~～至到") {
				for k := last + 1; k < n && k < last+30; k++ {
					out = append(out, p[1]+itoa(k))
				}
			}
			out, last = append(out, p[1]+itoa(n)), n
		}
		return strings.Join(out, "、")
	})
}

func names(list []string) []string {
	out := []string{}
	for _, s := range list {
		s = eachNamed(s)
		found := label.FindAllStringSubmatch(s, -1)
		for _, m := range found {
			out = append(out, canonical(m))
		}
		if s = strings.TrimSpace(s); found == nil && s != "" {
			out = append(out, s)
		}
	}
	return out
}

// sentAlong are the files that the app sends for a prompt with this text in it.
func sentAlong(text string) (out []string) {
	for _, m := range sent.FindAllStringSubmatch(marked(text), -1) {
		if n, _ := strconv.Atoi(m[3]); m[1] != "" || m[4] == "" {
			out = append(out, m[2]+itoa(n))
		}
	}
	return out
}

// mentions are the files that a text names with their mark (@图片1).
func mentions(text string) (out []string) {
	for _, m := range label.FindAllStringSubmatch(text, -1) {
		if strings.ContainsAny(m[0], "@＠") {
			out = append(out, canonical(m))
		}
	}
	return out
}

// marked has every mention of a file in the one form the app reads.
func marked(text string) string {
	return label.ReplaceAllStringFunc(text, func(s string) string {
		if !strings.ContainsAny(s, "@＠") {
			return s
		}
		return "@" + canonical(label.FindStringSubmatch(s))
	})
}

// tagged has every file that a text names with its mark, also where the model
// left it out ("换成图片1的口红"): only what is marked is sent along. A number of
// pictures ("图片2张") names none.
func tagged(text string) string {
	out, from := strings.Builder{}, 0
	for _, at := range label.FindAllStringSubmatchIndex(text, -1) {
		found, after := text[at[0]:at[1]], strings.TrimSpace(text[at[1]:])
		out.WriteString(text[from:at[0]])
		if from = at[1]; strings.ContainsAny(found, "@＠") || !strings.ContainsAny(firstOf(after), "张个幅份条段秒组套") {
			lead := found[:len(found)-len(strings.TrimLeft(found, " \t\n"))]
			out.WriteString(lead + "@" + canonical(label.FindStringSubmatch(found)))
		} else {
			out.WriteString(found)
		}
	}
	return out.String() + text[from:]
}

func firstOf(s string) string {
	for _, r := range s {
		return string(r)
	}
	return ""
}

func lastOf(s string) string {
	r := []rune(s)
	return string(r[max(0, len(r)-1):])
}

// ratioOf and resolutionOf are those of a text; one that they cannot read
// stays as it is, for the model to be told.
func ratioOf(s string) string {
	s = strings.TrimSpace(s)
	if found := sides.FindString(s); found != "" && !strings.ContainsAny(s, ".．") {
		return strings.ReplaceAll(strings.ReplaceAll(found, "：", ":"), " ", "")
	}
	for _, one := range []struct{ word, ratio string }{{"竖", "9:16"}, {"横", "16:9"}, {"方", "1:1"}} {
		if strings.Contains(s, one.word) {
			return one.ratio
		}
	}
	return s
}

func resolutionOf(s, kind string) string {
	if s = strings.TrimSpace(s); s == "" {
		return map[bool]string{true: "2K", false: "720p"}[kind == "image"]
	}
	if m := size.FindStringSubmatch(s); m != nil && m[1] != "" {
		return m[1] + "p"
	} else if m != nil {
		return m[2] + "K"
	}
	return s
}

// unquote is a line without the quotes around the whole of it.
func unquote(s string) string {
	s = strings.TrimSpace(s)
	for _, q := range []string{"“”", "「」", "『』", `""`, "''", "‘’"} {
		r := []rune(q)
		if t := []rune(s); len(t) > 2 && t[0] == r[0] && t[len(t)-1] == r[1] && !strings.ContainsRune(string(t[1:len(t)-1]), r[0]) {
			return strings.TrimSpace(string(t[1 : len(t)-1]))
		}
	}
	return s
}

// bare is a text by its letters and digits alone: how it is broken up, quoted
// and marked does not make other words of it.
func bare(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			return unicode.ToLower(r)
		}
		return -1
	}, s)
}

// spoken is how many syllables a line takes: each Chinese character, and each
// word or number of others for two.
func spoken(s string) int {
	n, word := 0, false
	for _, r := range s {
		switch {
		case unicode.Is(unicode.Han, r):
			n, word = n+1, false
		case unicode.IsLetter(r) || unicode.IsDigit(r):
			if !word {
				n, word = n+2, true
			}
		default:
			word = false
		}
	}
	return n
}
