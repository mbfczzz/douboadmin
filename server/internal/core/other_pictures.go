package core

import (
	"cmp"
	"encoding/json"
	"regexp"
	"slices"
	"strings"
)

// A picture may show another thing than the people put in, a garment, a
// product or the place, and a sound may be a voice or the music. The plan's
// prompt says what each is for. One the model writes of in its notes alone
// ("口红换成@图片3"), or forgets ("女主穿@图片3的衣服"), is told in the words
// that speak of it. Anything less clear is left to checkBindings to ask about.

var (
	// borrowed is what one may be used for, other than as someone's photo.
	borrowed = regexp.MustCompile(photoThing + `|` + sceneThing + `|商品|产品|包装|道具|包(?:$|[^括含])|(?i:logo)|标志|商标|图案|贴纸|海报|` +
		`[穿戴拿提拎抱捧挎端举骑牵][着起上在]?|背[着起上]|[摆放贴印加添][着在到上入进个]|出现|入镜|展示`)
	// onlyShown is there to make a point, and not to be used.
	onlyShown = regexp.MustCompile(`§的?[也都就只]*(?:是|来自)[^…]{0,6}(?:原[来片先始视]|视频|上[次一]|之前|刚[才刚]|生成|成片|结果|效果)|截图|备[用选]|比如|例如|示例`)
	rivals    = regexp.MustCompile(`[换改替]|或|还是`)
	fileOf    = regexp.MustCompile(`[@＠]?(?:图片?|音频)\s*[0-9０-９]+` + ofIt)
	// becomesIt is anything else but a person changed into one.
	becomesIt = regexp.MustCompile(`(?:[换改变替][成为]|[^` + clauseEnd + `]用)§的$`)
	somebody  = regexp.MustCompile(someone.String() + `|` + castActor + `|人|主体|主角|[我她他]|` + faceWord)
	// wornWhole is a picture of clothes by the way it is used ("穿上@图片3").
	wornWhole = regexp.MustCompile(`穿[着上]?@图片[0-9]+(?:[里中上]?面?的)?(?:[这那]?[一]?[套身件])?$`)
)

// unlisted is the directions on such pictures and sounds that the plan's
// prompt does not name: those of its notes, then those of the request.
func (e EditInstructions) unlisted(plan facePlan, asked []string, quoting map[string]string) (lines []string) {
	listed := materialsIn(plan.Prompt)
	for _, p := range e.people {
		listed = append(listed, strings.TrimPrefix(p.Image, "@"))
	}
	missing := func(line string) []string {
		return slices.DeleteFunc(materialsIn(line), func(name string) bool { return slices.Contains(listed, name) })
	}
	for _, note := range clauses(canonicalFiles(plan.EditNotes)) {
		if !containsAny(note, "不", "别") && len(missing(note)) > 0 {
			lines = append(lines, note)
		}
	}
	listed = append(listed, materialsIn(strings.Join(lines, "，"))...)
	for i, line := range asked {
		names := missing(line)
		if len(names) == 0 || !e.forgot(nil, nil, asked, i) {
			continue
		}
		// Every clause on it has to be clear.
		if !slices.ContainsFunc(asked, func(other string) bool {
			return slices.ContainsFunc(materialsIn(other), func(name string) bool { return slices.Contains(names, name) }) && !e.borrows(other)
		}) {
			lines = append(lines, cmp.Or(quoting[line], line))
		}
	}
	return lines
}

// borrows: a clause puts pictures or sounds to a use of their own.
func (e EditInstructions) borrows(line string) bool {
	names := materialsIn(line)
	shape := Compact(fileOf.ReplaceAllString(line, thePhoto+"的"))
	if refuses(line) || complains(line) || onlyShown.MatchString(shape) || slices.ContainsFunc(names, e.portrait) || len(names) > 1 && rivals.MatchString(line) {
		return false
	}
	if strings.HasPrefix(names[0], "音频") {
		return soundNote(shape) || strings.Contains(shape, "声")
	}
	thing := aThing(named(inPhoto, shape)["a"])
	return borrowed.MatchString(shape) || styleWords.MatchString(line) || thing != "" && takes.MatchString(shape) ||
		becomesIt.MatchString(shape) && !somebody.MatchString(notHuman.ReplaceAllString(shape, "…"))
}

// toldWith: one of these says a note and the picture it leaves out ("桌上放产
// 品" beside "桌上放@图片2里的产品").
func toldWith(found []string, note string) bool {
	return slices.ContainsFunc(found, func(line string) bool {
		return strings.Contains(Compact(fileOf.ReplaceAllString(line, "")), Compact(note))
	})
}

// unused tells of the pictures of a message, sent or named in it, that its plan leaves
// out, which one would only find in the video. Not of those the user says not to use.
func (m AgentMemory) unused(prompt, question string) string {
	named, asked := materialsIn(prompt), clauses(m.labelled(question))
	left := slices.DeleteFunc(slices.Concat(m.Pictures, m.Sounds), func(name string) bool {
		return slices.Contains(named, name) || slices.ContainsFunc(asked, func(line string) bool {
			return refuses(line) && slices.Contains(materialsIn(line), name)
		})
	})
	who := "你这次附带的"
	if len(left) == 0 { // or sent before, and asked for now
		who = "你说要用的"
		for _, ref := range sourceRequests(currentAssignments(m.labelled(question))) {
			if ref.kind == "图片" && ref.require && !ref.exclude && !slices.Contains(named, ref.name) && !slices.Contains(left, ref.name) {
				left = append(left, ref.name)
			}
		}
	}
	if len(left) == 0 {
		return ""
	}
	return who + strings.Join(left, "、") + "没有写进方案，生成时不会用到。要用的话，请告诉我用在哪里。"
}

// SayUnused has a reply with any plan tell of them, above its card.
func (m AgentMemory) SayUnused(reply, question string) string {
	blocks := planFence.FindAllStringSubmatchIndex(reply, -1)
	if len(blocks) == 0 {
		return reply
	}
	b := blocks[len(blocks)-1]
	var plan facePlan
	if json.Unmarshal([]byte(reply[b[4]:b[5]]), &plan) != nil || plan.Prompt == "" {
		return reply
	}
	note := cmp.Or(m.unused(plan.Prompt+"\n"+shotText(plan), unmarked(question)), m.unplaced(plan, unmarked(question))) // an older client sends what a shot shows
	if note == "" || strings.Contains(reply, note) {
		return reply
	}
	return strings.TrimSpace(strings.TrimSpace(reply[:b[0]])+"\n\n"+note) + "\n\n" + reply[b[0]:]
}
