package core

import (
	"regexp"
	"slices"
	"strings"
)

// The app also adds each line of the shots that no shot of the prompt has, all
// of them behind it. So a line is told in its shot, by whom the plan has say it.

var (
	// leftOpen is a place for a line that nobody gave yet.
	leftOpen = regexp.MustCompile(`^[“「"]?【[^】]*】[”」"。]?$|^@?视频\s*[0-9]+\s*[里中的]*原(?:话|声|台词)|待[填补定]`)
	offVoice = regexp.MustCompile(`(?i)` + otherVoice + `|独白|voice[ -]?over|\bv\.?o\b`)
	atOnce   = regexp.MustCompile(`齐声|同声|异口同声|一起[喊说]`)
	// rowLabel is before a line, on who says it ("男主（唱）：…").
	rowLabel = regexp.MustCompile(`^([\p{Han}A-Za-z][\p{Han}A-Za-z0-9·]{0,9})\s*(?:[（(]([^）)\n]{1,10})[）)])?\s*[：:]\s*`)
	// onScreen is no one who speaks.
	onScreen   = regexp.MustCompile(`字幕|文字|标[题语]|画面|屏幕|花字|贴纸|音[效乐]|歌词|提示|镜头|台词|对白`)
	singing    = regexp.MustCompile(`[唱哼]`)
	outOfSight = regexp.MustCompile(`画外(?:音|声)?`)
	hisVoice   = regexp.MustCompile(`(` + aPerson.String() + `)的?(?:画外[音声]|旁白|配音)`)
	// filmVoice is on how the voice-over of a film sounds.
	filmVoice = regexp.MustCompile(otherVoice + `(?:为|是|由|用|采用|全程|贯穿)`)
	// talking is on somebody in a shot who speaks, though not what.
	talking = regexp.MustCompile(`[说讲念喊问答]|开口|口型|口播|[嘴唇]`)
	// shotOn is on the one that a shot is of.
	shotOn = regexp.MustCompile(`(?:拍|给到?|[切反][回到打]?到?|对准|推[近向]|聚焦)(?:` + shotSize + `)?(?P<on>` + aPerson.String() + `)|(?P<of>` + aPerson.String() + `)(?:的?(?:正面|侧面|侧脸|面部|脸部))?(?:` + shotSize + `)`)
	// wholeOff is a voice-over or silence for all of a film, in a long request
	// that may well have one for a part of it.
	wholeOff = regexp.MustCompile(`(?:全片|全程|整片|整段|整部|通篇)[^。！？；\n]{0,12}(?:` + otherVoice + `|无声|静音|[无没不][有要用需]*(?:任何)?(?:人声|对白|台词))|` + otherVoice + `[^。！？；\n]{0,6}(?:全片|全程|贯穿)|无(?:字幕|水印|背景音乐)[、，]无(?:任何)?(?:台词|对白|人声)`)
)

const shotSize = `[中大]?近景|大?特写|半身景?|中近?景`

// inChorus is who says a line all atOnce.
const inChorus = "众人"

// noLines is the rows whose line nobody is to say: a place left open, and what
// stands in the picture all the time.
func noLines(plan facePlan, prompt string) map[int]string {
	out, times := map[int]string{}, map[string]int{}
	for _, shot := range plan.Shots {
		times[strings.TrimSpace(shot.Line)]++
	}
	for i, shot := range plan.Shots {
		line := strings.TrimSpace(shot.Line)
		if line != "" && (leftOpen.MatchString(line) || times[line] > 2 && !strings.Contains(prompt, line)) {
			out[i] = ""
		}
	}
	return out
}

// onceEach takes out a line that stands whole at the head of a shot, put there
// by an earlier version of this, where the shot says it in parts behind.
func onceEach(prompt string) string {
	var edits []edit
	at := mouths(prompt)
	for i, m := range at {
		said := ""
		for _, next := range at[i+1:] {
			if next.shot != m.shot || !strings.HasSuffix(prompt[:m.from], "在画面中开口说：“") {
				break
			}
			if said += bareText(next.words); said == bareText(m.words) {
				edits = append(edits, silenced(prompt, m))
				break
			}
		}
	}
	return withEdits(prompt, edits)
}

// sayRows is the prompt with each shot saying the line that its own row has,
// where it forgot it.
func sayRows(plan facePlan, prompt, request string, given []GivenLine) string {
	if len(plan.Shots) == 0 || len(videoMentions(prompt)) > 0 {
		return prompt
	}
	f, t := &fit{prompt: prompt, at: mouths(prompt)}, newTeller(plan, prompt, request, given)
	f.added = make([][]int, len(f.at))
	places := shotPlaces(plan, prompt)
	type telling struct {
		said    rowSaid
		in, end int // the one it is said by, nobody for one of its own there
		body    string
	}
	var told []telling
	speakers := map[string]int{}
	for _, m := range f.at {
		if m.words != "" && m.by != "" && !narrators.MatchString(m.by) {
			speakers[voiceOf(m.by)]++
		}
	}
	for i, shot := range plan.Shots {
		line := strings.TrimSpace(shot.Line)
		if line == "" || strings.Contains(prompt, line) || places[i] == nil || mention.MatchString(line) {
			continue
		}
		body, at, cue := prompt[places[i][0]:places[i][1]], []int{}, (*mouth)(nil)
		for k, m := range f.at {
			if m.from >= places[i][0] && m.to <= places[i][1] {
				at = append(at, k)
			}
		}
		if len(at) > 0 && f.at[at[0]].blank {
			if cue = &f.at[at[0]]; cue.verb == "唱" && !t.sings(shot, cue.by) {
				at, cue = nil, nil
			}
		} else if len(at) > 0 && !(len(at) == 1 && says(line, f.at[at[0]].words)) {
			continue // it says something else
		}
		for _, said := range t.says(shot, body, cue) {
			one := telling{said, nobody, places[i][0] + len(strings.TrimRight(body, " \n")), body}
			if len(at) > 0 && mayBe(said.By, f.at[at[0]].by) && !slices.ContainsFunc(told, func(t telling) bool { return t.in == at[0] }) {
				one.in = at[0]
			}
			told = append(told, one)
			if said.By != "" {
				speakers[voiceOf(said.By)]++
			}
		}
	}
	for i, one := range told {
		if one.said.By == "" && atOnce.MatchString(one.body) {
			one.said.By = inChorus
		} else if one.said.By == "" && one.in == nobody && len(speakers) == 1 { // whoever says all the rest
			for by, n := range speakers {
				if n > 1 {
					one.said.By = by
				}
			}
		}
		f.units = append(f.units, unit{one.said.GivenLine, i})
		if one.in == nobody {
			one.in = f.newMouth(mouth{from: one.end, to: one.end, shot: i, by: one.said.By, blank: true, verb: map[bool]string{true: "唱"}[one.said.sung]})
		}
		f.added[one.in] = []int{i}
	}
	if len(told) == 0 && !shotMark.MatchString(prompt) && !slices.ContainsFunc(f.at, func(m mouth) bool { return !aMoment(plan, m) }) {
		f.list(plan, t)
	}
	if len(f.units) == 0 {
		return prompt
	}
	return f.rewrite()
}

// aMoment: words are only said to tell when something is done, in the middle of
// a line of the shots ("说“手伴礼”时抬手").
func aMoment(plan facePlan, m mouth) bool {
	return m.words != "" && slices.ContainsFunc(plan.Shots, func(shot planShot) bool {
		return strings.Contains(shot.Line, m.words) && lettersIn(m.words)*2 < lettersIn(shot.Line)
	})
}

// list has the lines of a film that is told all in one said one by one.
func (f *fit) list(plan facePlan, t teller) {
	for i, shot := range plan.Shots {
		if line := strings.TrimSpace(shot.Line); line == "" || strings.Contains(f.prompt, line) || mention.MatchString(line) {
			continue
		}
		for _, said := range t.says(shot, f.prompt, nil) {
			f.units, f.listed = append(f.units, unit{said.GivenLine, i}), append(f.listed, len(f.units))
		}
	}
}
