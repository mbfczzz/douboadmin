package core

import (
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// A plan with no card: the reply has its prompt in full, 镜头1… and 【约束】,
// and no plan block, so there is nothing to press to make it. The card is made
// of what the reply says.

var (
	blankLine = regexp.MustCompile(`\n[ \t]*\n\s*`)
	firstShot = regexp.MustCompile(`(?m)^[ \t]*[【\[]?(?:镜头|分镜|镜)[ \t]*(?:1|一)(?:[】\]：:，,、·\s]|$)`)
	planPart  = regexp.MustCompile(`(?m)^[ \t]*(?:【[^】\n]{2,12}】|[【\[]?(?:镜头|分镜|镜)[ \t]*[0-9一二三四五六七八九十]{1,3}(?:[】\]：:，,、·\s]|$))`)
	// madeLength is how a reply names the length of the film it plans, whole one
	// that is "的25秒版本".
	madeLength = regexp.MustCompile(`(?:按|做到|做成|改成|改到|定为|控制在|压[缩到]+|时长|全片|成片|本版|这版)[^，。；\n]{0,12}?([0-9]{1,3})\s*秒|([0-9]{1,3})\s*秒(?:的?成?[版片]|左右的[成视])`)
)

// PlanCard puts a plan that a reply only wrote out into the block its card is
// shown from, unless words are all that is wanted.
func PlanCard(reply, question string) string {
	if strings.Contains(reply, "```") || !strings.Contains(reply, "【约束】") || !firstShot.MatchString(reply) || AgentTextOnly(question) {
		return reply
	}
	parts := blankLine.Split(strings.TrimSpace(reply), -1)
	from := slices.IndexFunc(parts, planPart.MatchString)
	to := len(parts) - 1
	for to > from && !planPart.MatchString(parts[to]) {
		to--
	}
	body := []string{}
	for _, part := range parts[from : to+1] {
		if !slices.Contains(body, part) { // written out twice
			body = append(body, part)
		}
	}
	prompt := strings.Join(body, "\n")
	if !strings.Contains(prompt, "【约束】") || !firstShot.MatchString(prompt) {
		return reply
	}
	plan := map[string]any{"kind": "video", "prompt": prompt, "shots": []any{}}
	beside := strings.Join(append(slices.Clone(parts[:from]), parts[to+1:]...), "\n")
	var asked AgentMemory
	asked.updateRules(AsGiven(question))
	if n := lengthMade(beside); n > 0 {
		plan["duration"] = n
	} else if asked.Settings.Duration > 0 {
		plan["duration"] = asked.Settings.Duration
	}
	if asked.Settings.Ratio != "" {
		plan["ratio"] = asked.Settings.Ratio
	}
	out := append(slices.Clone(parts[:from]), "```plan\n"+string(Data(plan))+"\n```")
	return strings.Join(append(out, parts[to+1:]...), "\n\n")
}

// lengthMade is the last length a reply gives its film, 0 for none.
func lengthMade(text string) int {
	n := 0
	for _, m := range madeLength.FindAllStringSubmatch(text, -1) {
		if s, _ := strconv.Atoi(m[1] + m[2]); s >= 3 && s <= MaxVideoSeconds {
			n = s
		}
	}
	return n
}

// toldAnew: a reply to why something is in the plan has a whole prompt without
// it, but no card: "可以" is said of that, not of the plan before.
func toldAnew(question, reply string) bool {
	return (adviceOnly(question) || findsFault(question)) && !strings.Contains(reply, "```") && strings.Contains(reply, "【约束】") && shotMark.MatchString(reply)
}
