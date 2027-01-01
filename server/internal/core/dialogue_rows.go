package core

import (
	"regexp"
	"slices"
	"strings"
)

var (
	speechHead = regexp.MustCompile(`[说问答喊道吼][：:，,\s]*$`)
	addressed  = regexp.MustCompile(`[我你您咱]|[吗呢吧呀啊嘛][！？，。!?]?`)
	// In phone input the separator is sometimes a comma, a space or
	// missing altogether. Restrict this to the start of a dialogue row.
	informalHead = regexp.MustCompile(`(?m)^[ \t]*([男女](?:[方生人孩]|主角?)?)的?(?:轻声|小声|大声|笑着|接着|又|反)?[说问答喊][，, \t]*`)
	ordinaryVerb = regexp.MustCompile(`^(?:话|完|了|的是|得|着|不出|明|法|一[句遍]|一下|什么|怎么说|台词|声音|[“「『"：:])`)
)

func spokenDescription(before, head, by, words string, count int) bool {
	if by == "" || justLabel.MatchString(by) || amongPeople(before) || ofShots.MatchString(words) {
		return false
	}
	if speechHead.MatchString(head) {
		return true
	}
	return count >= 2 && addressed.MatchString(words) && !containsAny(words, "参考图", "@图片", "人物设定", "镜头要求")
}

func informalRows(text string, known, manner [][]int) (extra [][]int) {
	if !strings.Contains(text, "\n") {
		return nil
	}
	hits := informalHead.FindAllStringSubmatchIndex(text, -1)
	if len(hits) < 2 && len(known)+len(manner) == 0 {
		return nil
	}
	for _, at := range hits {
		overlaps := func(h []int) bool { return h[0] < at[1] && at[0] < h[1] }
		if slices.ContainsFunc(known, overlaps) || slices.ContainsFunc(manner, overlaps) {
			continue
		}
		line, _, _ := strings.Cut(text[at[1]:], "\n")
		if lettersIn(line) == 0 || ordinaryVerb.MatchString(line) || ofShots.MatchString(line) {
			continue
		}
		head := slices.Repeat([]int{-1}, 2*(scriptRow.NumSubexp()+1))
		copy(head, at[:2])
		copy(head[2*scriptRow.SubexpIndex("c"):], at[2:4])
		extra = append(extra, head)
	}
	return extra
}
