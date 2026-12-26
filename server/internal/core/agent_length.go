package core

import (
	"cmp"
	"regexp"
	"slices"
	"strings"
)

// How long the film is to be. A length that the user names holds until they
// name another or leave it open. That of a plan they only took as it came is no
// wish of theirs: the next one is as long as its own story ("21秒后面的都去掉").

type lengthWish int

const (
	lengthUnsaid lengthWish = iota
	lengthNamed
	lengthOpen
)

var (
	secondsSaid = regexp.MustCompile(`(?P<n>[0-9]{1,3}|[一二两三四五六七八九十]{1,3})\s*(?:秒|s\b)|(?P<half>半)分钟|(?P<min>[0-9]{1,2}|[一二两三四五六七八九十]{1,2})个?分(?:钟(?P<and>半)?|(?P<more>半))`)
	// wholeLength is how a longer brief names that of the film, below its first line.
	wholeLength = regexp.MustCompile(`(?:(?:制作|生成|做|拍|输出)(?:(?:一|1)?[条个段支部])?|(?:^|[总频片：:【\s])(?:时长|长度|片长)(?:[与和及、/][^\n：:】，。]{1,6})?(?:控制在|大?约|为|是|[】:：\s])*)\s*(?P<n>[0-9]{1,3})\s*(?:秒|s\b)`)
	// asItIs speaks of the length there is ("怎么还是24秒"), usedFor of what takes
	// so long ("吹风机吹个20秒").
	asItIs  = regexp.MustCompile(`(?:怎么|为[什啥]么?|咋|明明|才|只有|变成了?|成了|是不是)[^` + clauseEnd + `]{0,6}$`)
	usedFor = regexp.MustCompile(`(?:吹|敷|等|泡|煮|蒸|烤|炒|揉|按摩?|涂|抹|摇|搅拌?|静置|加热|微波|洗|冲|擦|晾|坚持|停[顿留]?|不到|每隔?)[了上个着它]*(?:大?约|差不多)?$`)
	// orNot asks whether that is a good length, and wantsIt says it is.
	orNot   = regexp.MustCompile(`^(?:的|左右)?(?:够|行不行|可不可以|好不好|会不会|会[^` + clauseEnd + `]{0,6}[吗么]|呢[？?]*$|[行可以合适]*[吗么嘛][？?]*$)`)
	wantsIt = regexp.MustCompile(`不是[要说做成改让是拍]*$`)
	paces   = regexp.MustCompile(`语速|节奏|[快慢]一?[点些]|拖|[讲说]完|完整`)
)

// length reads a part of a message for the length it asks for.
func (s *MemorySpec) length(part string, before lengthWish) (wish lengthWish) {
	cuts := cutsPart(part)
	if cuts || !containsAny(part, "开头", "结尾", "镜头", "分镜", "台词", "转场", "片头", "片尾", "旁白", "文案", "口播") && flexibleLength.MatchString(part) &&
		!containsAny(part, "不要缩短", "不要加长", "不缩短", "不延长", "别缩短", "别加长") {
		s.Duration, wish = 0, lengthOpen
	}
	for _, ix := range secondsSaid.FindAllStringSubmatchIndex(part, -1) {
		prefix, tail, at := part[:ix[0]], part[ix[1]:], named(secondsSaid, part[ix[0]:ix[1]])
		n := int(countIn(at["n"]))
		if at["n"] == "" {
			n = int(countIn(at["min"])) * 60
			if at["half"]+at["and"]+at["more"] != "" {
				n += 30
			}
		}
		if digitAt(part, ix[0]-1) || endsWithAny(prefix, ".", "．", "第", "前", "后", "减少", "增加", "缩短", "延长", "加长") ||
			startsWithAny(tail, "内", "开", "充", "后", "前", "钟后") || memoryPart.MatchString(part[:ix[1]]) ||
			asItIs.MatchString(prefix) || usedFor.MatchString(prefix) || cuts && !startsWithAny(tail, "往后", "之后", "以后", "开始") ||
			n < 4 && digitless(at["n"]) { // 停一秒
			continue
		}
		switch {
		case n < 1:
		case rejectSetting.MatchString(prefix):
			if s.Duration == n {
				s.Duration = 0
			}
		case orNot.MatchString(tail) && !wantsIt.MatchString(prefix):
			if before != lengthNamed && wish != lengthNamed {
				s.Duration, wish = 0, lengthOpen
			}
		case n > MaxVideoSeconds: // a drama's, see agent_film.go
			s.Duration, wish = 0, lengthOpen
		default:
			s.Duration, wish = n, lengthNamed
		}
	}
	return cmp.Or(wish, before)
}

func digitless(n string) bool { return n != "" && !strings.ContainsAny(n, "0123456789") }

// keepsLength: a plan is to be as long as the last one, as the user wants it or
// because it shows and says as much.
func (m AgentMemory) keepsLength(p facePlan, q string) bool {
	last := m.Active()
	switch {
	case m.Timed, last.Edit != "" && p.EditVideo != "":
		return true
	case paces.MatchString(unspoken(q)):
		return false
	case len(last.Rows) == 0 && len(p.Shots) == 0:
		videos := videoMentions(last.Prompt)
		return len(videos) > 0 && slices.Equal(videos, videoMentions(p.Prompt))
	case len(last.Rows) != len(p.Shots):
		return false
	}
	was, now := 0, 0
	for i, row := range last.Rows {
		was, now = was+lettersIn(row.Line), now+lettersIn(p.Shots[i].Line)
	}
	return max(was-now, now-was)*8 <= was
}
