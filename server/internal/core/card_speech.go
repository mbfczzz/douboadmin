package core

import (
	"regexp"
	"strconv"
	"strings"
)

var (
	paceQuery       = regexp.MustCompile(`(?:秒|分钟)[^，。！？\n]{0,5}(?:够|说[不的得]完|念[不的得]完|来得及|可以吗|行吗|呢)`)
	retoldQuote     = regexp.MustCompile(`原话|原句|补回|按你.*(?:台词|文案)|排进.*镜头|写进.*分镜`)
	promisedSpeech  = regexp.MustCompile(`(?:保证|一定|百分百|绝对|肯定|能够|完全可以|正常语速|足够|一字不漏|一字不差|一句不漏)[^。！？\n]{0,24}(?:说完|读完|念完|讲完|说得完|不漏|不串|不吞|完整呈现)|(?:模型|成片|生成时|生成后)?不会(?:出现|再|自行|自动|有)*(?:漏|串|吞|改句|改词|两人抢话)|(?:能|可以|刚好|足够)[^。！？\n]{0,8}(?:说完|念完|读完)[^。！？\n]{0,14}(?:没问题|没有问题|不漏)`)
	qualifiedSpeech = regexp.MustCompile(`(?:不能|不敢|无法|没法|不一定|很难|不能百分百)(?:完全|百分百)?(?:保证|承诺|确保)|(?:不|别)保证`)
	claimsOne       = regexp.MustCompile(`一句一镜|一镜一句|每(?:个)?镜(?:头)?只由一个人说|每句都有独立的镜头`)
	claimsCount     = regexp.MustCompile(`(?:共|一共|总共|共有|这版有)\s*([0-9一二两三四五六七八九十]+)\s*个?(?:独立)?镜头`)
	claimsTime      = regexp.MustCompile(`(?:这版|这次|本版|现在|继续|仍|还是|下面这条|改成|调整到|时长)(?:我|按|用|时长|仍|为|是|就|先|改成|和|保持|上一版|的|\s)*([0-9]{1,3})\s*秒`)
	claimsTurns     = regexp.MustCompile(`([0-9]{1,3})\s*句(?:对白|原文|台词|一字|逐句|全部|都)`)
	claimsHundreds  = regexp.MustCompile(`([一二两三四五六七八九])百多字`)
)

// Asking if a duration is enough doesn't authorise shortening the copy.
func asksAboutPace(q string) bool {
	return paceQuery.MatchString(unspoken(q)) && !reworded(q) && !asksFreely(q) && !cutsPart(q)
}

func staleExample(row, spoken string) bool {
	if !retoldQuote.MatchString(row) || containsAny(row, "删掉", "去掉", "改成", "上一版", "原来", "不要", "删除") {
		return false
	}
	for _, q := range dialogueQuote.FindAllString(row, -1) {
		if quote := bareText(q); lettersIn(quote) >= 6 && !strings.Contains(spoken, quote) {
			return true
		}
	}
	return false
}

func contradictsCard(row string, seconds, turns, words int) bool {
	if x := claimsTime.FindStringSubmatch(row); x != nil && int(countIn(x[1])) != seconds {
		return true
	}
	if x := claimsTurns.FindStringSubmatch(row); x != nil && int(countIn(x[1])) > turns {
		return true
	}
	if x := claimsHundreds.FindStringSubmatch(row); x != nil && words < 100*int(countIn(x[1])) {
		return true
	}
	return false
}

// The model describes its own draft, but the card may have been repaired
// or retimed. Don't promise delivery or cite a shot count it doesn't have.
func SpeechAdvice(reply string) string {
	p, info, at := lastFilmPlan(reply)
	if at == nil || p.Kind == "image" || p.Kind == "图片" || p.EditVideo != "" ||
		len(p.FaceReplacement) != 0 || readPart(info.Part) > 0 || planSeconds(p) < 1 {
		return reply
	}
	head := reply[:at[0]]
	if !promisedSpeech.MatchString(head) && !claimsOne.MatchString(head) && !claimsCount.MatchString(head) &&
		!retoldQuote.MatchString(head) && !containsAny(head, "秒", "百多字", "句") {
		return reply
	}
	voices := mouths(p.Prompt)
	if len(voices) == 0 {
		return reply
	}
	changed := false
	var spoken strings.Builder
	for _, voice := range voices {
		spoken.WriteString(bareText(voice.words))
	}
	words := lettersIn(spoken.String())
	head = proseOnly(head, func(s string) string {
		rows := strings.Split(s, "\n")
		for i, row := range rows {
			text := dialogueQuote.ReplaceAllString(row, "")
			if strings.ContainsAny(text, "？?") || tightNote.MatchString(text) {
				continue
			}
			wrong := staleExample(row, spoken.String()) || contradictsCard(text, planSeconds(p), len(voices), words)
			if n := len(p.Shots); n > 0 {
				wrong = wrong || claimsOne.MatchString(text) && len(voices) > n
				if parts := claimsCount.FindStringSubmatch(text); parts != nil && !strings.Contains(text, "建议") {
					wrong = wrong || int(countIn(parts[1])) != n
				}
			}
			if wrong || promisedSpeech.MatchString(text) && !qualifiedSpeech.MatchString(text) {
				rows[i], changed = "", true
			}
		}
		return strings.Join(rows, "\n")
	})
	if !changed {
		return reply
	}
	head = strings.TrimSpace(head)
	if !tightNote.MatchString(head) {
		note := dialogueTimingNote(p, hanIn(p.Prompt))
		if note == "" {
			note = "本版按 " + strconv.Itoa(planSeconds(p)) + " 秒安排，实际语速和台词完整度以生成结果为准。"
		}
		head = strings.TrimSpace(head + "\n\n" + note)
	}
	return head + "\n\n" + reply[at[0]:]
}
