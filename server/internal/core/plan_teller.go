package core

import (
	"cmp"
	"encoding/json"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"
)

// teller finds who says the line of a row.
type teller struct {
	prompt string
	asks   string // what the request has on all of the film
	asked  bool   // for a voice-over, or for nobody to speak
	off    bool   // the film has a voice-over
	role   string // the one who says all
	unseen map[string]bool
	given  []GivenLine
	voices map[int]bool // the shots told one by one: see shotVoices
	over   bool         // this shot has a voice over it
}

func newTeller(plan facePlan, prompt, request string, given []GivenLine) teller {
	asked, _ := voiceDirections(request)
	film := strings.ReplaceAll(captionOnce(prompt), noSubtitlePrefix, "")
	if shots := shotBodies(film); len(shots) > 1 { // what is said of all of it
		for _, at := range slices.Backward(shots) {
			film = film[:at[0]] + "\n" + film[at[1]:]
		}
	}
	t := teller{prompt: prompt, asks: asked, given: given, role: cmp.Or(sceneSpeaker(asked), sceneSpeaker(film))}
	t.unseen, t.voices = unseenOnes(plan, prompt), shotVoices(prompt, len(plan.Shots))
	t.off = len(t.unseen) == 0 && (speaksOff(film) || filmVoice.MatchString(noVoiceOver.ReplaceAllString(prompt, "")))
	if len(t.unseen) == 0 && restIsOff.MatchString(noVoiceOver.ReplaceAllString(instructions(prompt), "")) { // "第一镜由店长开口，后面两镜用女声旁白"
		t.role, t.off = "", true
	}
	if asked = noVoiceOver.ReplaceAllString(asked, ""); lettersIn(asked) > 120 {
		t.asked = wholeOff.MatchString(asked)
	} else {
		t.asked = offScreen.MatchString(asked)
	}
	return t
}

func speaksOff(text string) bool {
	return offVoice.MatchString(noVoiceOver.ReplaceAllString(instructions(text), ""))
}

// speakerHint is who a row has speak, "" for none.
func speakerHint(shot planShot) (who string) {
	if _ = json.Unmarshal(shot.OnCamera, &who); offScreen.MatchString(who) || !speakerName.MatchString(who) || who == "无" {
		return ""
	}
	return who
}

// restOfThem is before what is said of all the other shots, restIsOff has a
// voice-over in those.
var (
	restOfThem = regexp.MustCompile(`其[余他它]|剩下|别的`)
	restIsOff  = regexp.MustCompile(`(?:其[余他它]|剩下|后面|[后另]外?[一二两三四五六]个?(?:镜|段))[^。；;\n“”]{0,14}` + otherVoice)
)

// unseenOnes is those of the rows' speakers of whom the prompt only has the
// voice ("男方只以画外音出现", "画外男方问").
func unseenOnes(plan facePlan, prompt string) map[string]bool {
	var names []string
	for _, shot := range plan.Shots {
		if who := speakerHint(shot); who != "" && !slices.Contains(names, who) {
			names = append(names, who)
		}
	}
	out := map[string]bool{}
	for _, sentence := range aSentence.FindAllString(noVoiceOver.ReplaceAllString(instructions(prompt), ""), -1) {
		if rest := restOfThem.FindAllStringIndex(sentence, -1); rest != nil { // "店长开口说话，其余为画外音" is of the others
			sentence = sentence[rest[len(rest)-1][1]:]
		}
		for _, at := range outOfSight.FindAllStringIndex(sentence, -1) {
			last, name := -1, ""
			for _, who := range names {
				if strings.HasPrefix(sentence[at[1]:], who) {
					last, name = at[0], who
				}
				for _, called := range []string{who, map[bool]string{true: "她", false: "他"}[isHer(who)]} {
					if i := strings.LastIndex(sentence[:at[0]], called); i > last && strings.Contains(sentence[at[0]:at[1]], "音") {
						last, name = i, who
					}
				}
			}
			if name != "" {
				out[name] = true
			}
		}
	}
	return out
}

// rowSaid is a line of a row by whom, "" if the plan does not tell.
type rowSaid struct {
	GivenLine
	sung bool
}

// says is what a row has said, none if it is better left alone. cue is on
// somebody who speaks in the shot, without the words.
func (t teller) says(shot planShot, body string, cue *mouth) []rowSaid {
	line, tale := strings.TrimSpace(shot.Line), body+"\n"+shot.Scene
	if all, parts := talk(line); parts > 1 {
		return all
	} else if rows := rowsIn(line); len(rows) > 1 && rows[0].By != "" {
		out := make([]rowSaid, len(rows))
		for i, row := range rows {
			out[i].GivenLine = row.GivenLine
		}
		return out
	}
	if tag := rowTag.FindStringSubmatch(line); tag != nil && offVoice.MatchString(tag[1]) {
		return []rowSaid{{GivenLine: GivenLine{memoryClause.Split(tag[1], 2)[0], strings.Trim(line[len(tag[0]):], quoteMarks)}}}
	}
	said := rowSaid{GivenLine: GivenLine{Words: strings.Trim(line, quoteMarks)}}
	if m := rowLabel.FindStringSubmatch(line); m != nil {
		switch who := m[1]; {
		case narrators.MatchString(who + m[2]), offScreen.MatchString(who + m[2]):
			said.By = "旁白"
		case onScreen.MatchString(who):
			return nil
		case aPerson.FindString(who) == who, strings.Contains(tale, who):
			said.By, said.sung = who, singing.MatchString(m[2])
		}
		if said.By != "" {
			said.Words = strings.Trim(line[len(m[0]):], quoteMarks)
		}
	}
	for _, line := range t.given {
		if said.By == "" && line.By != "" && says(line.Words, said.Words) {
			said.By = line.By
		}
	}
	hint, seen := speakerHint(shot), cue != nil && cue.by != "" && !narrators.MatchString(cue.by)
	if t.over { // whoever the row has in view is only heard
		hint = ""
	}
	off := said.By == "旁白" || len(t.unseen) == 0 && speaksOff(tale)
	switch {
	case t.asked && !seen, (off || t.off) && hint != "" && !seen: // told both ways, or not to be
		return nil
	case said.By != "":
	case hint != "":
		if said.By = hint; t.unseen[hint] && !seen {
			said.By += "画外音"
			return []rowSaid{said}
		}
	case seen:
		said.By = cue.by
	case off:
		if said.By = "旁白"; hisVoice.MatchString(tale) { // "主播画外音继续介绍"
			said.By = hisVoice.FindStringSubmatch(tale)[1] + "画外音"
			return []rowSaid{said}
		}
	case t.role != "":
		said.By = t.role
	case t.over, t.off && !talking.MatchString(instructions(body)), !aPerson.MatchString(t.prompt):
		said.By = "旁白"
	default:
		said.By = cmp.Or(soleOne(tale), soleOne(t.prompt), shotIsOn(tale))
	}
	if cue == nil && said.By != "旁白" {
		film, _, _ := strings.Cut(t.prompt, "镜头")
		if speakerSilent(cmp.Or(said.By, "人物"), body, shot.Scene, film, t.asks) {
			return nil
		}
	}
	return []rowSaid{said}
}

// talk is a row made up of parts in quotes, each behind a name of its own
// ("老板：“…”客人（笑）：“…”"), without those that are only to be read.
func talk(line string) (all []rowSaid, parts int) {
	for ; line != ""; parts++ {
		m := rowLabel.FindStringSubmatch(line)
		if m == nil {
			return nil, 0
		}
		line = line[len(m[0]):]
		q := dialogueQuote.FindStringIndex(line)
		if q == nil || q[0] > 0 {
			return nil, 0
		}
		who, words := m[1], strings.Trim(line[:q[1]], quoteMarks)
		if line = strings.TrimLeft(line[q[1]:], "，,；;、 \n"); narrators.MatchString(who+m[2]) || offScreen.MatchString(who+m[2]) {
			who = "旁白"
		} else if onScreen.MatchString(who) {
			continue
		}
		all = append(all, rowSaid{GivenLine{who, words}, singing.MatchString(m[2])})
	}
	return all, parts
}

// sings: the line of a row is of a song, or nobody else is to say it.
func (t teller) sings(shot planShot, by string) bool {
	if m := rowLabel.FindStringSubmatch(strings.TrimSpace(shot.Line)); m != nil && !onScreen.MatchString(m[1]) {
		return singing.MatchString(m[2])
	}
	hint := speakerHint(shot)
	return hint == "" || surely(hint, by)
}

// shotIsOn is the one that a shot is of, "" for none or more.
func shotIsOn(text string) (who string) {
	for _, m := range shotOn.FindAllStringSubmatch(text, -1) {
		name := cmp.Or(m[shotOn.SubexpIndex("on")], m[shotOn.SubexpIndex("of")])
		if who != "" && !surely(who, name) {
			return ""
		}
		who = name
	}
	return who
}

// soleOne is the one person a text is on, "" for none or more.
func soleOne(text string) string {
	who, lead, anyone := "", "", ""
	for _, name := range aPerson.FindAllString(text, -1) {
		voice := voiceOf(name)
		switch {
		case narrators.MatchString(name):
		case name == "主角", name == "主人公":
			lead = name
		case voice != "女" && voice != "男" && anyOne.MatchString(name):
			if anyone == "" || name != "人物" { // which tells the least
				anyone = name
			}
		case who == "" || voice == voiceOf(who) && utf8.RuneCountInString(name) > utf8.RuneCountInString(who):
			who = name
		case !surely(who, name):
			return ""
		}
	}
	if who != "" && (anyone != "" && !mayBe(anyone, who) || lead != "" && !isLead(text, lead, who)) {
		return ""
	}
	return cmp.Or(who, lead, anyone)
}

// isLead: a text has such a one for the lead ("主角为@图片5的男子").
func isLead(text, lead, who string) bool {
	for _, clause := range wholeClause.FindAllString(text, -1) {
		a, b := strings.Index(clause, lead), strings.Index(clause, who)
		if a >= 0 && b >= 0 && strings.ContainsAny(clause[min(a, b):max(a, b)], "为是") {
			return true
		}
	}
	return false
}
