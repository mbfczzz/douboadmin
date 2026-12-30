package core

import (
	"encoding/json"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// A plan may name a material only in the words that somebody says. Which use
// it is meant for is asked at most once, and not at all where the project
// tells: the last plan showed it, the shot has it as its picture, or it came
// with this message. An answer settles it for every such material.

const (
	spokenAsShown = "当参考素材用"
	spokenAsWords = "不当素材，只当文字"
)

var (
	shownAnswer = regexp.MustCompile(`^(?:那?就|都|全部?|[把将和与、]|@?图片?[0-9]+|它们?)*(?:当成?|作为|用作|做)(?:参考素材|参考图?|素材)(?:来?用|使用)?(?:就行|就好|吧|了|\s)*$`)
	wordsAnswer = regexp.MustCompile(`^(?:那?就|都|全部?|[把将和与、]|@?图片?[0-9]+|它们?)*(?:不当(?:参考)?素材|只当文字|只保留文字)(?:用|就行|就好|吧|了|\s)*$`)
)

func answers(q string, by *regexp.Regexp) (some, all bool) {
	lines := memoryClause.Split(strings.Trim(Compact(unmarked(q)), "。！!，, "), -1)
	some = slices.ContainsFunc(lines, by.MatchString)
	return some, some && !slices.ContainsFunc(lines, func(line string) bool { return !by.MatchString(line) })
}

func saysShown(q string) bool { some, _ := answers(q, shownAnswer); return some }
func saysWords(q string) bool { some, _ := answers(q, wordsAnswer); return some }

// onlySaysWords: a message is that answer and nothing else.
func onlySaysWords(q string) bool { _, all := answers(q, wordsAnswer); return all }

// SettleSpoken has a reply's plan use such materials as the project, or the
// user's answer, tells. A line that the user wrote is never touched.
func (m AgentMemory) SettleSpoken(reply string, in JobInput) string {
	at := planFence.FindAllStringSubmatchIndex(reply, -1)
	if len(at) == 0 {
		return reply
	}
	b := at[len(at)-1]
	var p facePlan
	fields := map[string]json.RawMessage{}
	if json.Unmarshal([]byte(reply[b[4]:b[5]]), &p) != nil || json.Unmarshal([]byte(reply[b[4]:b[5]]), &fields) != nil || p.Prompt == "" {
		return reply
	}
	var last []string
	if work := m.Active(); m.revises(in.Prompt) || saysShown(in.Prompt) {
		last = appendMaterialNames(nil, unspoken(work.Prompt), false)
	}
	words, shown := saysWords(in.Prompt), saysShown(in.Prompt)
	var own []string // numbers in a line of the user's
	if !words && !shown {
		own = AgentReferencedNames(in.Prompt, "")
	}
	changed := false
	for range MaxPlanMaterials {
		ref := speechOnlyReference(p)
		inShot := slices.ContainsFunc(p.Shots, func(s planShot) bool {
			return slices.Contains(appendMaterialNames(nil, canonicalFiles(s.Asset), false), ref)
		})
		if ref == "" || !words && !shown && !inShot && !slices.Contains(last, ref) || slices.Contains(own, ref) {
			break
		}
		p.Prompt = notSpoken(p.Prompt, ref)
		for i := range p.Shots {
			p.Shots[i].Line = notNamed(p.Shots[i].Line, ref)
			if words && slices.Contains(appendMaterialNames(nil, canonicalFiles(p.Shots[i].Asset), false), ref) {
				p.Shots[i].Asset = notNamed(p.Shots[i].Asset, ref)
			}
		}
		if !words {
			p.Prompt = strings.TrimRight(p.Prompt, "\n ") + "\n【素材补充】@" + ref + " " + usedAs(p.Kind, ref) + "，编号不念出来。"
		}
		changed = true
	}
	if !changed || len([]rune(p.Prompt)) > MaxPlanPromptChars {
		return reply
	}
	fields["prompt"] = Data(p.Prompt)
	var shots []map[string]any
	if json.Unmarshal(fields["shots"], &shots) == nil && len(shots) == len(p.Shots) {
		for i := range shots {
			if _, has := shots[i]["line"].(string); has {
				shots[i]["line"] = p.Shots[i].Line
			}
			if _, has := shots[i]["asset"].(string); has {
				shots[i]["asset"] = p.Shots[i].Asset
			}
		}
		fields["shots"] = Data(shots)
	}
	return reply[:b[4]] + string(Data(fields)) + reply[b[5]:]
}

// MaxPlanMaterials is more than any model takes.
const MaxPlanMaterials = 30

func usedAs(kind, ref string) string {
	switch {
	case strings.HasPrefix(ref, "音频"):
		return "作为声音参考"
	case kind == "image" || kind == "图片":
		return "作为画面参考"
	}
	return "作为对应镜头的画面参考"
}

var emptyBrackets = regexp.MustCompile(`[（(【\[][\s，,、]*[）)】\]]`)
var bracketLead = regexp.MustCompile(`([（(【\[])[\s，,、]+`)

// notNamed is a line without the number of a material, notSpoken a prompt
// whose lines are, in quotes or behind 旁白：.
func notNamed(line, ref string) string {
	bare := mention.ReplaceAllStringFunc(line, func(at string) string {
		g := mention.FindStringSubmatch(at)
		if g[1] == "" && strings.TrimSpace(g[4]) != "" || g[2]+strconv.Itoa(materialNumber(g[3], g[5])) != ref {
			return at
		}
		return g[4] + g[6]
	})
	if bare == line {
		return line
	}
	return bracketLead.ReplaceAllString(emptyBrackets.ReplaceAllString(bare, ""), "$1")
}

func notSpoken(prompt, ref string) string {
	prompt = dialogueQuote.ReplaceAllStringFunc(prompt, func(quote string) string { return notNamed(quote, ref) })
	return spokenInstruction.ReplaceAllStringFunc(prompt, func(row string) string {
		if dialogueQuote.MatchString(row) {
			return row // done above: what follows a quote is told of the picture
		}
		return notNamed(row, ref)
	})
}
