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
	filmRuled = regexp.MustCompile(`【约束】[^【\n]*`)
	filmBody  = regexp.MustCompile(`【主体】[^【\n]*`)
	filmSpecs = regexp.MustCompile(`【规格】[^【\n]*`)

	filmStyle = regexp.MustCompile(`约束|风格|画风|色调|光线|写实|动漫|动画|字幕|水印|质感|电影感|黑白|滤镜|卡通`)
	filmLook  = regexp.MustCompile(`换[上了掉装衣身]|脱[下掉]|衣服|服装|穿[着上件]|发型|造型|妆|长相|外貌|形象|裙|戴`)
	filmDress = regexp.MustCompile(`换[上了掉装衣身]|脱[下掉]|变装|乔装|长大|变老`)

	filmRatio  = regexp.MustCompile(`[0-9]{1,2}\s*[:：]\s*[0-9]{1,2}`)
	filmLength = regexp.MustCompile(`[0-9]+(?:\.[0-9]+)?\s*秒`)
)

// sameRows keeps those rows as the part before has them (this part's own
// plan, once there is one), unless they are what changes now.
func (m AgentMemory) sameRows(prompt string, s *FilmStep, film *Film, q string) string {
	base := s.Last.Prompt
	if m.Draft.Part == s.Part && m.Draft.Prompt != "" {
		base = m.Draft.Prompt
	}
	off := thingsOff(q)
	q = filmText(q)
	if row := withoutThings(filmRuled.FindString(base), off); worded(row) && !filmStyle.MatchString(q) {
		if filmRuled.MatchString(prompt) {
			prompt = filmRuled.ReplaceAllLiteralString(prompt, row)
		} else {
			prompt = row + "\n" + prompt
		}
	}
	prompt = filmRuled.ReplaceAllStringFunc(prompt, func(row string) string { return withoutThings(row, off) })
	was, now := withoutThings(filmBody.FindString(base), off), filmBody.FindString(prompt)
	story := film.Parts[s.Part-1].Story
	if worded(was) && worded(now) && !filmLook.MatchString(q) && !filmDress.MatchString(story+now) && s.samePeople(film, was, now) && film.sameLooks(m.Film) {
		prompt = strings.Replace(prompt, now, was, 1)
	}
	return prompt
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
	return filmSpecs.ReplaceAllStringFunc(prompt, func(row string) string {
		if ratio != "" {
			row = filmRatio.ReplaceAllLiteralString(row, ratio)
		}
		if seconds > 0 && len(filmLength.FindAllString(row, -1)) == 1 {
			row = filmLength.ReplaceAllLiteralString(row, strconv.Itoa(seconds)+"秒")
		}
		return row
	})
}
