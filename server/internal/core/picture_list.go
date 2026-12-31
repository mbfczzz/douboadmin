package core

import (
	"regexp"
	"strconv"
	"strings"
)

// Several pictures for one thing are typed in many ways ("产品参考图片1.图片2.图片
// 3", "图片1-3", "图片1，2，3"). The rules read a list with "、" and a name for each
// number, and took the first alone from any other: the plan was then asked why
// it uses the second. Here such a list is told as they know it.

const (
	aPictureNamed = `(?:[@＠][ \t]*)?图片?[ \t]*[0-9０-９]{1,2}`
	mayBeNamed    = `(?:(?:[@＠][ \t]*)?图片?[ \t]*)?[0-9０-９]{1,2}`
)

var (
	pictureRun = regexp.MustCompile(aPictureNamed + `(?:[ \t]*(?:[.．·•/+&、，,和与跟及\-–—~～至到]|以及)?[ \t]*` + mayBeNamed + `)+`)
	inRun      = regexp.MustCompile(`(?P<by>[^@＠图片0-9０-９]*)(?P<at>(?:[@＠][ \t]*)?)(?P<name>图片?)?[ \t]*(?P<n>[0-9０-９]{1,2})`)
	// aMeasure after a number makes it none of a picture ("图片1，3秒", "图片1.5倍").
	aMeasure = regexp.MustCompile(`^[ \t]*(?:[0-9０-９.．:：%％秒个岁点分号位条块元倍月日年米厘毫公斤克度次句段行楼层折代种只件套双人名样男女行寸画帧档]|[a-zA-Z]|张(?:图|照))`)
	// ofAll goes on about all of a list ("图片10.11的两美"), itsClause ends one.
	ofAll     = regexp.MustCompile(`^[ \t]*(?:[里中上]?面?的|[里中]|[都全]|这|一起|共|分别|各|图)`)
	itsClause = regexp.MustCompile(`^[ \t]*(?:$|[` + clauseEnd + `）)】])`)
	rangeMark = regexp.MustCompile(`^[ \t]*[\-–—~～至到][ \t]*$`)
)

// eachPicture is a request with every picture of such a list by its name.
func eachPicture(text string) string {
	if !strings.Contains(text, "图") {
		return text
	}
	return outsideQuotes(text, func(s string) string {
		var out strings.Builder
		at := 0
		for _, span := range pictureRun.FindAllStringIndex(s, -1) {
			if span[0] < at {
				continue
			}
			told, to := listOf(s[span[0]:span[1]], s[span[1]:], itsClause.MatchString(lastRune(s[:span[0]])))
			out.WriteString(s[at:span[0]] + told)
			at = span[0] + to
		}
		return out.String() + s[at:]
	})
}

// listOf is a run of numbers as a list, and how much of it that is. rest is
// what follows the run, first says that a clause opens with it.
func listOf(run, rest string, first bool) (string, int) {
	type one struct {
		by, at, name string
		n, to        int
	}
	var all []one
	bare, end := 0, 0
	for _, ix := range inRun.FindAllStringSubmatchIndex(run, -1) {
		part := func(i int) string {
			if ix[2*i] < 0 {
				return ""
			}
			return run[ix[2*i]:ix[2*i+1]]
		}
		all = append(all, one{part(1), part(2), part(3), materialNumber(part(4), ""), ix[1]})
	}
	for len(all) > 1 { // a number of something else
		if last := all[len(all)-1]; last.name != "" || !aMeasure.MatchString(run[last.to:]+rest) {
			break
		}
		all = all[:len(all)-1]
		rest = run[all[len(all)-1].to:] + rest
		run = run[:all[len(all)-1].to]
	}
	end = len(run)
	for _, o := range all[1:] {
		if o.name == "" {
			bare++
		}
	}
	whole := itsClause.MatchString(rest) || ofAll.MatchString(rest) && (first || bare > 0 || len(all) > 2)
	var out strings.Builder
	out.WriteString(run[:all[0].to])
	for i, o := range all[1:] {
		before := all[i]
		name, mark := o.at+o.name, strings.TrimSpace(o.by)
		if name == "" {
			name = all[0].at + all[0].name
		}
		number := func(n int) string { return name + strconv.Itoa(n) }
		switch {
		case o.n == 0 || o.n > MaxAgentAssets:
			return run, end
		case rangeMark.MatchString(o.by): // "图片1-3", unlike "从图片1到图片2"
			if o.n <= before.n || o.n-before.n > MaxAgentAssets || o.n-before.n == 1 && !strings.ContainsAny(mark, "-–—~～") {
				return run, end
			}
			for n := before.n + 1; n <= o.n; n++ {
				out.WriteString("、" + number(n))
			}
		case mark == "" && o.name == "", mark == "" && (o.at != all[0].at || strings.ContainsAny(firstRune(rest), "：:")):
			return run, end // "图片1 2", "@图片1 图1：替换"
		case mark == "和", mark == "与", mark == "跟", mark == "及", mark == "以及":
			out.WriteString(mark + number(o.n))
		case whole || mark == "、" || mark == "+" || mark == "&" || mark == "/":
			out.WriteString("、" + number(o.n))
		case strings.ContainsAny(mark, "，,") || o.name == "":
			return run, end // "女主换成图片1，图片2是背景"
		default: // "女主用图片1.图片2做背景"
			out.WriteString("，" + number(o.n))
		}
	}
	return out.String(), end
}

func firstRune(s string) string {
	for _, r := range s {
		return string(r)
	}
	return ""
}

func lastRune(s string) string {
	r := []rune(s)
	if len(r) == 0 {
		return ""
	}
	return string(r[len(r)-1])
}
