package core

import (
	"regexp"
	"strings"
)

// A single spoken line has two independent positions. “第二句” counts
// utterances, while “第二镜” limits the search to that shot.
type lineRequest struct {
	shot, number        int
	ask, by, was, words string
	unquoted            bool
}

const dialogueIndex = `[0-9一二两三四五六七八九十]{1,3}`

var (
	changeOne       = regexp.MustCompile(`^(?:请|麻烦|帮我|给我|我想|只|就|仅|把|将|修改|调整|改一下|改|换一下|换)*`)
	changeShot      = regexp.MustCompile(`^(?:第(` + dialogueIndex + `)(?:段|个?镜头?)|镜头(` + dialogueIndex + `))[，,：:、]*`)
	changeSpoken    = regexp.MustCompile(`^第(` + dialogueIndex + `)句话?(?:台词|对白)?`)
	newWords        = regexp.MustCompile(`^(?:这句|那句|这句话|这句台词|这句对白|台词|对白)?[，,]?(?:换成|替换为|替换成|改成|改为|改作|换为)[，,：:]*$`)
	afterOne        = regexp.MustCompile(`^[，,。！!；;]*(?:(?:别的|其他|其它|其余|剩下的|后面|后面的)(?:台词|内容|画面|部分)?(?:都|全部|保持|一律)*(?:不动|别动|不变|不改|照旧|别改|按原来|按原来的|按上版))?[，,。！!；;]*$`)
	singleSpeaker   = regexp.MustCompile(`^([\p{Han}A-Za-z0-9]{1,10}?)的?(?:说的那句|这句|那句|台词|对白|回答|回应|说|答道|说的话|说的|说成|说道)(?:台词|话)?[，,:：]*(?:换成|改成|改为|换为|为|是|要说)?[，,:：]*$`)
	ordinalOnly     = regexp.MustCompile(`^(?:换成|改成|改为|换为|为|是|要说)?[，,:：]*$`)
	performanceNote = regexp.MustCompile(`^(?:完|得|着|的时候|之后|要|别|不要|不够|应该|必须|能不能|更|再|先|慢|快|太|有点)|语速|语气|台词|自然|情绪|动作|镜头|口型|声音|停顿|重复|方言|语调|表情|笑着|转身|说完|加一句`)
)

func readLineRequest(q string) (r lineRequest) {
	if len(q) > 720 || !containsAny(q, "“", "「", "『", "\"", "问完") || strings.ContainsAny(q, "\n@＠\x60") {
		return r
	}
	quotes := dialogueQuote.FindAllStringIndex(q, 3)
	if len(quotes) > 2 {
		return r
	}
	if len(quotes) == 0 {
		// “回答得自然一点” is a direction, not a line.
		g := sceneAnswer.FindStringSubmatch(Compact(q))
		if g == nil || strings.ContainsAny(g[3], "，,。？?；;") || performanceNote.MatchString(g[3]) {
			return r
		}
		r.words, r.unquoted = g[3], true
		r.ask, r.by = g[1], g[2]
		r.shot = filmNumber(localPart.FindStringSubmatch(Compact(q))[1])
		if r.shot == 0 {
			return lineRequest{}
		}
		return r
	}
	a, b := quotes[0], quotes[len(quotes)-1]
	if !afterOne.MatchString(Compact(q[b[1]:])) {
		return r
	}
	words := strings.Trim(q[b[0]:b[1]], quoteMarks)
	if lettersIn(words) == 0 || len([]rune(words)) > 120 || containsAny(words, "【", "】") {
		return r
	}
	head := changeOne.ReplaceAllString(Compact(q[:a[0]]), "")
	if len(quotes) == 1 {
		if g := sceneAnswer.FindStringSubmatch(head + "…"); g != nil && g[3] == "…" {
			r.shot = filmNumber(localPart.FindStringSubmatch(head)[1])
			if r.shot == 0 {
				return lineRequest{}
			}
			r.ask, r.by, r.words = g[1], g[2], words
			return r
		}
	}
	if h := changeShot.FindStringSubmatch(head); h != nil {
		r.shot = filmNumber(h[1] + h[2])
		if r.shot <= 0 {
			return lineRequest{}
		}
		head = changeOne.ReplaceAllString(head[len(h[0]):], "")
	}
	if h := changeSpoken.FindStringSubmatch(head); h != nil {
		r.number = filmNumber(h[1])
		if r.number <= 0 {
			return lineRequest{}
		}
		head = head[len(h[0]):]
	}
	switch {
	case len(quotes) == 2:
		if !newWords.MatchString(Compact(q[a[1]:b[0]])) {
			return lineRequest{}
		}
		r.was = strings.Trim(q[a[0]:a[1]], quoteMarks)
		head = strings.TrimSuffix(head, "的")
		r.by = strings.TrimSuffix(head, "台词")
		r.by = strings.TrimSuffix(r.by, "的")
		if bareText(r.was) == "" {
			return lineRequest{}
		}
	case r.number > 0 && ordinalOnly.MatchString(head):
	case r.shot > 0 || strings.ContainsAny(q[:a[0]], "改换"):
		g := singleSpeaker.FindStringSubmatch(head)
		if g == nil {
			return lineRequest{}
		}
		r.by = g[1]
	default:
		return lineRequest{}
	}
	r.words = words
	return r
}

func sameSpeaker(a, b string) bool {
	return a == b || a == "客户" && b == "顾客" || a == "顾客" && b == "客户"
}

// Only change a unique, attributed line. No matching on excerpts, nearby
// signs or instructions. Nothing here moves a line to a different speaker.
func (r lineRequest) locate(prompt string) (mouth, bool) {
	if r.words == "" || prompt == "" || containsAny(prompt, "旁白", "画外音", "配音", "独白") {
		return mouth{}, false
	}
	lines := mouths(prompt)
	var target mouth
	index := 0
	for i, m := range lines {
		if m.blank || r.shot > 0 && r.shot != m.shot+1 {
			continue
		}
		index++
		if r.number > 0 && index != r.number || r.by != "" && !sameSpeaker(m.by, r.by) || r.was != "" && bareText(m.words) != bareText(r.was) {
			continue
		}
		if r.ask != "" {
			if i == 0 || lines[i-1].shot != m.shot || !sameSpeaker(lines[i-1].by, r.ask) {
				continue
			}
			prev := lines[i-1]
			if !endsWithAny(prev.words, "？", "?") && !strings.Contains(lastRows(prompt[:prev.from]), "问") {
				continue
			}
		}
		if target.words != "" || m.by == "" || bareText(m.words) == "" {
			return mouth{}, false
		}
		target = m
	}
	if target.words == "" {
		return mouth{}, false
	}
	for _, m := range lines {
		if m.from != target.from && (bareText(m.words) == bareText(target.words) || bareText(m.words) == bareText(r.words)) {
			return mouth{}, false
		}
	}
	return target, true
}
