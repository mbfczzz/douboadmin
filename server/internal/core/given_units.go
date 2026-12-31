package core

import (
	"regexp"
	"slices"
	"strings"
)

// The user's own lines against what a prompt has its people say: sentence by
// sentence, for a plan spreads them over its shots as it likes.

// unit is a sentence of the user's lines, in the row it stands.
type unit struct {
	GivenLine
	row int
}

// mouth is a place of a prompt where somebody speaks: from and to are around
// the words, or on a cue that tells none of them ("说完这句").
type mouth struct {
	from, to, shot  int
	by, words, verb string // how it is said, "" for as usual
	blank           bool
}

var (
	aSentence = regexp.MustCompile(`(?:“[^”\n]*”|「[^」\n]*」|[^。！？!?；;…\n“「])+[。！？!?；;…”」]*|[“「][^\n]*`)
	// shotMark opens a shot, or a part of a film told in another way.
	shotMark  = regexp.MustCompile(`(?:分镜|镜头?|场景|段落)\s*(?:[0-9]+|[一二三四五六七八九十]+)\s*(?:[（(][^）)\n]{1,20}[）)]|[｜|·\-—][^：:。\n]{1,24})?\s*[：:，,、｜|】\n]|第\s*(?:[0-9]+|[一二三四五六七八九十]+)\s*[镜段幕场][^：:，。\n]{0,12}[：:，,｜|】\n]`)
	moreShots = regexp.MustCompile(`^\s*(?:镜|分镜|场景|第|(?:[0-9]+|[一二三四五六七八九十]+)(?:[、，,：:和及与到至都均]|镜))`)
	// shotsEnd is where the shots do: a row on the whole film.
	shotsEnd = regexp.MustCompile(`【(?:约束|声音|音色|音效|台词|重申|画面文字限制|文字限制|全片|风格|人物|主体|素材分工)[^】]*】|(?:^|[\n。！？”」])\s*(?:声音|音效|配乐|背景音乐|约束|全片|整体|风格|统一要求|画面无字幕)(?:[：:]|[^` + clauseEnd + `]{0,8}(?:一致|统一|保持))|\n\s*整体(?:情绪|氛围|节奏|色调|基调|画面|风格)`)
	// blankCue is on somebody who speaks, without the words.
	blankCue = regexp.MustCompile(`(?:把|将)?(?:这|那|最后|剩余|剩下|第)的?(?:[一二两三四五六七八九十几0-9]*[句段]话?|台词|内容)(?:缓缓|慢慢|轻声|稳稳)?地?(?:说|讲|念)(?:完|出来?)|` +
		`(?P<verb>[追反回]问|回答|[说讲问答念唱喊])(?:出口?|完|起|着|道|话|了)?(?:这|那|第|最后的?|剩余的?|剩下的?|下|上|开头的?|结尾的?|核心)*(?:[一二两三四五六七八九十几0-9]+)?(?:个?字|句|段|番|台词|对白|口播|文案|内容|开场白?|结语|收尾|话)*$|` +
		`(?:进行|开始|继续|对着?镜头)?(?:口播|讲述|讲解|出声|发问|开口(?:试探|追问|反问|发问|回应|回答|回话|解释|安慰|打断|说话)?|吐出[一二两三四五六七八九十几0-9]+个字)$`)
	notSaying = regexp.MustCompile(`[不没未别无停勿由只仅]|停止|听|等|完后|口型|声音|旁白|小说|说明|据说|说法|学说|传说|对话框`)
)

// sentencesOf is the user's lines by sentence, those of a word or two with the
// next of their row. A row that ends in a comma goes on in the next, and so does one
// before a row that begins with a mark.
func sentencesOf(lines []GivenLine) (units []unit) {
	row := 0
	for _, line := range lines {
		for _, words := range strings.Split(wrapped.ReplaceAllString(line.Words, "$1$2"), "\n") {
			held, first := "", len(units)
			for _, words := range aSentence.FindAllString(words, -1) {
				if words = strings.TrimSpace(words); lettersIn(words) == 0 || animalSound.MatchString(bareText(words)) && !(line.By != "" && laughing.MatchString(bareText(words))) {
					continue
				}
				if held += words; lettersIn(held) < 4 {
					continue
				}
				units, held = append(units, unit{GivenLine{line.By, held}, row}), ""
			}
			if held != "" && len(units) > first {
				units[len(units)-1].Words += held
			} else if held != "" {
				units = append(units, unit{GivenLine{line.By, held}, row})
			}
			row++
		}
	}
	return units
}

var (
	wrapped     = regexp.MustCompile(`([，,、])\s*\n\s*|\s*\n\s*([，,、。])`)
	laughing    = regexp.MustCompile(`^[哼哈嘿呵唉哎]+$`) // which somebody says
	animalSound = regexp.MustCompile(`^[咕啾咯哒咚叮当喵汪嗷呜哗啦滴嘀嗒轰砰啪嘭叽喳嘎哼哈嘿呵啵咔嗡]+$`)
)

// shotHeads is where the shots of a prompt begin, by what opens each.
func shotHeads(prompt string) [][]int {
	return slices.DeleteFunc(shotMark.FindAllStringIndex(prompt, -1), func(h []int) bool { // "回到场景一的木桌" is none, nor "镜头1、2都…"
		if strings.HasSuffix(prompt[h[0]:h[1]], "、") && moreShots.MatchString(prompt[h[1]:]) {
			return true
		}
		before := strings.TrimRight(prompt[:h[0]], " 【\t")
		return before != "" && !endsWithAny(before, "\n", "。", "！", "？", "；", "”", "」", "：", "】", "，")
	})
}

// shotBodies is where each shot of a prompt tells of it: the whole prompt if it
// has no more than one, without what is said of all of them.
func shotBodies(prompt string) (at [][]int) {
	heads := shotHeads(prompt)
	if len(heads) < 2 {
		heads = [][]int{{0, 0}}
	}
	for i, h := range heads {
		end := len(prompt)
		if i+1 < len(heads) {
			end = heads[i+1][0]
		}
		body := prompt[h[1]:end]
		if cut := shotsEnd.FindStringIndex(body); cut != nil && lettersIn(body[:cut[0]]) > 0 {
			end = h[1] + cut[0]
			for _, mark := range []string{"。", "！", "？", "”", "」"} { // it stays with the shot
				if strings.HasPrefix(body[cut[0]:], mark) {
					end += len(mark)
				}
			}
		}
		at = append(at, []int{h[1], end})
	}
	return at
}

// mouths is where the people of a prompt speak, shot by shot.
func mouths(prompt string) (at []mouth) {
	for shot, b := range shotBodies(prompt) {
		body, last := prompt[b[0]:b[1]], ""
		quotes, before := saidQuotes(body), 0
		for _, q := range quotes {
			words := strings.Trim(body[q[0]:q[1]], quoteMarks)
			from := b[0] + q[0] + strings.Index(body[q[0]:q[1]], words)
			if by := speakerAt(body[before:q[0]]); by != "" {
				last = by
			}
			before = q[1]
			at = append(at, mouth{from: from, to: from + len(words), shot: shot, by: last, words: words})
		}
		if len(quotes) > 0 {
			continue
		}
		var cue *mouth
		for _, c := range wholeClause.FindAllStringIndex(body, -1) {
			clause := body[c[0]:c[1]]
			m := blankCue.FindStringSubmatchIndex(clause)
			if m == nil || notSaying.MatchString(clause) {
				continue
			}
			one := mouth{from: b[0] + c[0] + m[0], to: b[0] + c[0] + m[1], shot: shot, by: speakerAt(body[:c[0]+m[0]]), blank: true}
			if v := 2 * blankCue.SubexpIndex("verb"); m[v] >= 0 {
				one.verb = clause[m[v]:m[v+1]]
			}
			if cue == nil || cue.verb == "唱" { // one who talks rather than one who sings
				cue = &one
			}
			if one.verb != "唱" {
				break
			}
		}
		if cue != nil {
			at = append(at, *cue)
		}
	}
	return at
}
