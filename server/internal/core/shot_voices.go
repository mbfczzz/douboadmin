package core

import (
	"regexp"
	"strings"
)

// A plan may tell for its shots by number who is seen speaking and who is only
// heard ("镜头1、2、4为其出镜同期口型，其余镜头为画外音"). Read as a word on all of
// the film, either everybody spoke or nobody did.

const (
	aShotNumber = `(?:[0-9]{1,2}|[一二三四五六七八九十]{1,3})`
	moreNumbers = `(?:\s*(?:[、,，和及与]|[-–—~～至到])\s*(?:分?镜头?|第)?\s*` + aShotNumber + `)*`
)

var (
	// shotsNamed is the shots that such a clause is on: by number, the first few,
	// the last one, or all the others.
	shotsNamed = regexp.MustCompile(`(?:分?镜头?\s*` + aShotNumber + moreNumbers + `|第\s*` + aShotNumber + moreNumbers + `\s*个?(?:分?镜头?|段))|` +
		`前面?(?P<first>[一二两三四五六七八九1-9])个?(?:分?镜头?|段)|(?P<last>最[后末]一?个?(?:分?镜头?|段))|(?P<rest>(?:其[余他它](?:的|各|全部|几)*|后面?的?)[一二两三四五六七八九十0-9]*个?(?:分?镜头?|段|都|均|全))`)
	shotNumber = regexp.MustCompile(`(?P<to>[-–—~～至到]\s*(?:分?镜头?|第)?\s*)?(?P<n>` + aShotNumber + `)`)
	seenToTalk = regexp.MustCompile(`出镜|对镜(?:同期|说|讲|口播)|(?:^|[^不])开口|同期(?:口型|声|对白|对嘴)|(?:^|[^不])对(?:口型|嘴)|口型(?:同步|一致|说出)|(?:现场|本人|亲自|亲口|自己)[^` + clauseEnd + `]{0,4}(?:开口|说|对白|讲)`)
	onlyHeard  = regexp.MustCompile(`画外|旁白|不出镜|不(?:用|需要?|必)?对(?:口型|嘴)|解说|配音`)
)

// shotVoices is which shots of a prompt are told to have somebody seen speaking,
// and which only a voice. Those it says nothing of are in neither way.
func shotVoices(prompt string, shots int) map[int]bool {
	text := instructions(prompt)
	at, out := shotsNamed.FindAllStringSubmatchIndex(text, -1), map[int]bool{}
	first, last, rest := 2*shotsNamed.SubexpIndex("first"), 2*shotsNamed.SubexpIndex("last"), 2*shotsNamed.SubexpIndex("rest")
	ofRest, others := false, false
	for i, m := range at {
		end := len(text)
		if i+1 < len(at) {
			end = at[i+1][0]
		}
		how := text[m[1]:end]
		if how = strings.TrimSpace(how); startsWithAny(how, "：", ":", "（", "(", "｜", "|", "的", "里", "中") {
			continue // the shot itself, or something of it
		}
		if stop := strings.IndexAny(how, "，,。；;！!？?\n…"); stop >= 0 {
			how = how[:stop]
		}
		seen, heard := seenToTalk.FindStringIndex(how), onlyHeard.FindStringIndex(how)
		if seen == nil && heard == nil {
			continue
		}
		seenThere := heard == nil || seen != nil && seen[0] < heard[0]
		switch {
		case m[rest] >= 0:
			ofRest, others = seenThere, true
		case m[last] >= 0:
			out[shots] = seenThere
		case m[first] >= 0:
			for n := spokenNumber(text[m[first]:m[first+1]]); n > 0; n-- {
				out[n] = seenThere
			}
		default:
			before := 0
			for _, g := range shotNumber.FindAllStringSubmatch(text[m[0]:m[1]], -1) {
				n := spokenNumber(g[2])
				for from := before + 1; g[1] != "" && before > 0 && from < n; from++ {
					out[from] = seenThere
				}
				out[n], before = seenThere, n
			}
		}
	}
	if len(out) == 0 {
		return nil // "其他镜头" of what is told elsewhere
	}
	for n := 1; others && n <= shots; n++ {
		if _, told := out[n]; !told {
			out[n] = ofRest
		}
	}
	return out
}

func spokenNumber(s string) int {
	return max(materialNumber(s, ""), materialNumber("", strings.ReplaceAll(s, "两", "二")))
}

// inShot is the teller for one shot, by its number, where the plan says whether
// its line is spoken there or over it.
func (t teller) inShot(n int) teller {
	seen, told := t.voices[n]
	if told {
		t.asked, t.off, t.over = false, !seen, !seen
	}
	return t
}
