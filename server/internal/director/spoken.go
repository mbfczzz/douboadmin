package director

import (
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// said is a line as the prompt has it spoken, with how it is said and what is
// written under it.
func (l Line) said() string {
	who, how, words := strings.TrimSpace(l.Who), strings.Trim(strings.TrimSpace(l.How), "。，；"), "“"+l.Text+"”"
	if l.Caption != "" {
		words += "（画面下方字幕：「" + unquote(l.Caption) + "」）"
	}
	if l.aloud() {
		if manner, ends := strings.CutSuffix(how, "说"); ends { // "一本正经地说", "用四川话说"
			how = manner
		} else if how != "" {
			how += "，"
		}
		return who + how + "开口说：" + words
	}
	if how != "" {
		how = "（" + how + "）"
	}
	switch {
	case l.Voice == "" || strings.Contains(who, l.Voice): // 旁白, or 男声旁白 as one
		return who + how + "：" + words
	case who == "":
		return l.Voice + how + "：" + words
	}
	return who + "的" + l.Voice + how + "：" + words
}

// stretch is some seconds to some seconds, which the app takes the length of a
// film from, the longest of all in its prompt (utils/agent-plan.ts, timeline).
// Of what is not its own shots ("背景音乐用第30到45秒") that is wrong.
var stretch = regexp.MustCompile(`([0-9]+(?:\.[0-9]+)?)(\s*(?:秒|[sS])?\s*[-–—~～至到]\s*)([0-9]+(?:\.[0-9]+)?)(\s*(?:秒|[sS]))`)

// timeless has those that run past the film's seconds in words, which are said
// the same; and where they are written on something, in the wide figures that the
// app does not read.
func timeless(s string, seconds int) string {
	runs := func(s string, number func(string) string) string {
		return stretch.ReplaceAllStringFunc(s, func(m string) string {
			p := stretch.FindStringSubmatch(m)
			if end, _ := strconv.ParseFloat(p[3], 64); end <= float64(seconds) {
				return m
			}
			return number(p[1]) + p[2] + number(p[3]) + p[4]
		})
	}
	s = inQuotes.ReplaceAllStringFunc(s, func(m string) string { return runs(m, wide) })
	return runs(s, inWords)
}

// narrow has the full-width figures of a text as others.
func narrow(s string) string {
	return strings.Map(func(r rune) rune {
		if r >= '０' && r <= '９' {
			return r - '０' + '0'
		}
		return r
	}, s)
}

// wide is a number in full-width figures.
func wide(number string) string {
	return strings.Map(func(r rune) rune {
		if r >= '0' && r <= '9' {
			return r - '0' + '０'
		}
		return r
	}, number)
}

// timeless is the plan with all of its words so, for a film of so many seconds.
func (p Plan) timeless(seconds int) Plan {
	short := func(s string) string { return timeless(s, seconds) }
	return p.each(short, short)
}

// each is the plan with all that it says put through words, and what is said in
// it through lines.
func (p Plan) each(words, lines func(string) string) Plan {
	for _, text := range []*string{&p.Scene, &p.Style, &p.Light, &p.Color, &p.Camera, &p.Sound} {
		*text = words(*text)
	}
	p.Rules, p.Cast, p.Shots = slices.Clone(p.Rules), slices.Clone(p.Cast), slices.Clone(p.Shots)
	for i := range p.Rules {
		p.Rules[i] = words(p.Rules[i])
	}
	for i := range p.Cast {
		p.Cast[i].Use, p.Cast[i].Look = words(p.Cast[i].Use), words(p.Cast[i].Look)
	}
	for i := range p.Shots {
		s := &p.Shots[i]
		s.Picture, s.Camera, s.Lines = words(s.Picture), words(s.Camera), slices.Clone(s.Lines)
		for k := range s.Lines {
			s.Lines[k].Text, s.Lines[k].How = lines(s.Lines[k].Text), words(s.Lines[k].How)
		}
	}
	if p.Original != nil {
		o := *p.Original
		o.For, o.Sound, o.Swaps = words(o.For), words(o.Sound), slices.Clone(o.Swaps)
		o.Changes, o.Stays, o.Lines = slices.Clone(o.Changes), slices.Clone(o.Stays), slices.Clone(o.Lines)
		for i := range o.Swaps {
			o.Swaps[i].Who, o.Swaps[i].Wears = words(o.Swaps[i].Who), words(o.Swaps[i].Wears)
		}
		for _, list := range [][]string{o.Changes, o.Stays} {
			for i := range list {
				list[i] = words(list[i])
			}
		}
		for i := range o.Lines {
			o.Lines[i].Text, o.Lines[i].How = lines(o.Lines[i].Text), words(o.Lines[i].How)
		}
		p.Original = &o
	}
	return p
}

// inWords is a number as it is said: 十点八, 一百二十.
func inWords(number string) string {
	digits := []rune("零一二三四五六七八九")
	each := func(s string) string {
		return strings.Map(func(r rune) rune { return digits[r-'0'] }, s)
	}
	whole, part, _ := strings.Cut(number, ".")
	if part != "" {
		part = "点" + each(part)
	}
	n, _ := strconv.Atoi(whole)
	if n > 999 || len(whole) > 3 {
		return each(whole) + part
	}
	s := ""
	if n > 99 {
		s = string(digits[n/100]) + "百"
		if n%100 > 0 && n%100 < 10 {
			s += "零"
		}
	}
	if tens := n / 10 % 10; tens > 1 || tens == 1 && n > 99 {
		s += string(digits[tens]) + "十"
	} else if tens == 1 {
		s += "十"
	}
	if n%10 > 0 || n == 0 {
		s += string(digits[n%10])
	}
	return s + part
}

// SaidIn are the lines that a card's row has: one, or several in quotes.
func SaidIn(row, who string) (out []Line) {
	if quotes := quoted.FindAllStringSubmatch(row, -1); len(quotes) > 0 {
		for _, q := range quotes {
			out = append(out, Line{Text: q[1]})
		}
		return out
	}
	if row = strings.TrimSpace(row); row != "" {
		out = append(out, Line{Who: who, Text: row})
	}
	return out
}

var quoted = regexp.MustCompile(`“([^”]+)”`)

// aloud: it is said by somebody in the picture, whose lips move.
func (l Line) aloud() bool {
	return l.Voice == "" && !slices.ContainsFunc([]string{"旁白", "画外音", "内心", "独白"}, func(s string) bool { return strings.Contains(l.Who, s) })
}
