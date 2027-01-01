package core

import (
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// 【约束】 and 【主体】 are the same, word for word, in every part of a drama,
// as the user's own prompt template asks: a row written anew is how people
// and style drift from part to part.

var (
	filmStyle = regexp.MustCompile(`约束|风格|画风|色调|光线|写实|动漫|动画|字幕|水印|质感|电影感|黑白|滤镜|卡通`)
	filmLook  = regexp.MustCompile(`换[上了掉装衣身]|脱[下掉]|衣服|服装|穿[着上件]|发型|造型|妆|长相|外貌|形象|裙|戴`)
	filmDress = regexp.MustCompile(`换[上了掉装衣身]|脱[下掉]|变装|乔装|长大|变老`)

	filmRatio  = regexp.MustCompile(`[0-9]{1,2}\s*[:：]\s*[0-9]{1,2}`)
	filmLength = regexp.MustCompile(`[0-9]+(?:\.[0-9]+)?\s*秒`)
)

// sameRows keeps those rows as the part before has them (this part's own
// plan, once there is one), but for what the message changes in them.
func (m AgentMemory) sameRows(prompt string, s *FilmStep, film *Film, q string) string {
	base := withRow(s.Last.Prompt, ruledRow, ofNoPart)
	if m.Draft.Part == s.Part && m.Draft.Prompt != "" {
		base = m.Draft.Prompt
	}
	off, pictures := thingsOff(q), len(m.Pictures) > 0 || len(film.photoChange(q)) > 0
	q = filmText(q)
	if row := withoutThings(theRow(base, ruledRow), off); worded(row) && !filmStyle.MatchString(q) {
		if row = mergedRow(row, theRow(prompt, ruledRow), q, pictures); theRow(prompt, ruledRow) == "" {
			prompt = row + "\n" + prompt
		}
		prompt = withRow(prompt, ruledRow, func(string) string { return row })
	}
	prompt = withRow(prompt, ruledRow, func(row string) string { return withoutThings(row, off) })
	was, now := withoutThings(theRow(base, bodyRow), off), theRow(prompt, bodyRow)
	story := film.Parts[s.Part-1].Story
	if worded(was) && worded(now) && !pictures && !filmLook.MatchString(q) && !rowTopics[0].asked.MatchString(q) && !filmDress.MatchString(story+now) && s.samePeople(film, was, now) && film.sameLooks(m.Film) {
		prompt = withRow(prompt, bodyRow, func(string) string { return was })
	}
	return prompt
}

// ofOnePart is a rule for the part it was written for alone ("本段不出现人物").
var ofOnePart = regexp.MustCompile(`(?:本|[这该]一?)[段集](?:戏|里|中|内)?[^；;。，,【\n]*(?:[，,][^；;。【\n]*)?[；;。]?`)

// ofNoPart is a row of rules without those.
func ofNoPart(row string) string {
	label, text, _ := strings.Cut(row, "】")
	if !ofOnePart.MatchString(text) {
		return row
	}
	text = strings.Trim(ofOnePart.ReplaceAllString(text, ""), "；;。，, ")
	return label + "】" + text + map[bool]string{true: "。"}[text != ""]
}

// worded: a row with words of its own, not one that puts someone in a video.
func worded(row string) bool {
	_, text, _ := strings.Cut(row, "】")
	return strings.TrimSpace(text) != "" && len(videoMentions(row)) == 0
}

func (s *FilmStep) samePeople(film *Film, was, now string) bool {
	pictures := func(row string) []string {
		refs := slices.DeleteFunc(pictureRefs(row), func(name string) bool { return name == s.Frame || slices.Contains(s.Tails, name) })
		slices.Sort(refs)
		return slices.Compact(refs)
	}
	if !slices.Equal(pictures(was), pictures(now)) {
		return false
	}
	named := len(film.Cast) < 2
	for _, r := range film.Cast {
		in := strings.Contains(was, r.Name)
		if in != strings.Contains(now, r.Name) {
			return false
		}
		named = named || in
	}
	return named
}

func (f *Film) sameLooks(old *Film) bool {
	return old == nil || !slices.ContainsFunc(f.Cast, func(r FilmRole) bool {
		return slices.ContainsFunc(old.Cast, func(was FilmRole) bool { return was.Name == r.Name && was.Look != "" && was.Look != r.Look })
	})
}

// sameSpec has 【规格】 say what the plan is made with.
func sameSpec(prompt, ratio string, seconds int) string {
	return withRow(prompt, specRow, func(row string) string {
		if ratio != "" {
			row = filmRatio.ReplaceAllLiteralString(row, ratio)
		}
		if seconds > 0 && len(filmLength.FindAllString(row, -1)) == 1 {
			row = filmLength.ReplaceAllLiteralString(row, strconv.Itoa(seconds)+"秒")
		}
		return row
	})
}
