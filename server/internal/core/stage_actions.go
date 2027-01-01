package core

import (
	"regexp"
	"slices"
	"strings"
)

// In a script a role label can introduce a performance or a sound cue.
// Keep the test narrow: "别哭了" and "我听见他的哭声" are spoken words.
var (
	stageBeat  = regexp.MustCompile(`^(?:(?:最|非常|十分|极度|特别|很)?(?:伤心|难过|痛苦|绝望|崩溃|悲伤|悲痛|无助|委屈|开心|激动|愤怒|伤心欲绝)?[地的]?)?(?:突然|失声|放声|忍不住|仰[头天]|抬头|对[着向]?[天夜空]+|抱头|跪地|掩面|低头|转身|瘫坐在地|捂脸|默默|不断|不停|开始|嚎啕|疯狂|撕心裂肺[地的]?)*(?:[大痛哇啕嚎]*哭(?:起来|泣|喊|了|出声)?|抽泣|哽咽|大笑|流泪|落泪|大吼|尖叫|叹气|颤抖|摇头|点头)$`)
	stageSound = regexp.MustCompile(`^(?:婴儿|孩子|宝宝|她的|他的)?(?:哭声|笑声|喊声|叫声|叹息声|脚步声|抽泣声|哭腔|泪水|眼泪)(?:在[^我你说问！？，。]{1,10})?(?:久久|不断|不停|渐渐|逐渐|慢慢|一直|依旧|越来越)*(?:回荡|回响|响起|响彻|消失|渐弱|渐强|变小|远去|传来|落下|滑落|流下|不止|持续|不断)(?:不止|不散|起来|下去)?$`)
)

func stageAction(line string) bool {
	if !containsAny(line, "哭", "笑", "声", "泪", "抽泣", "哽咽", "大吼", "尖叫", "叹气", "颤抖", "摇头", "点头") {
		return false
	}
	parts := partsOf(line, "。，,；;…！!、.\n")
	return len(parts) > 0 && !slices.ContainsFunc(parts, func(p string) bool {
		return !stageBeat.MatchString(p) && !stageSound.MatchString(p)
	})
}

// A model may already have turned an action into a quoted line. Put it
// back in the scene, removing the speaking cue and its lip-sync instruction.
// Quotes explicitly supplied by the user and narration take precedence.
func stageInScene(p *facePlan, given Given, request string) {
	earlier := useEarlierLines(request)
	staging := func(w string) bool {
		return earlier && visualTail.MatchString(w) && lettersIn(w) >= 5 && strings.Contains(bareText(request), bareText(w))
	}
	visual := func(w, who string) bool {
		if !stageAction(w) && !staging(w) || narrators.MatchString(who) {
			return false
		}
		return !slices.ContainsFunc(given.Lines, func(line GivenLine) bool { return bareText(line.Words) == bareText(w) }) &&
			!slices.ContainsFunc(dialogueQuote.FindAllString(request, -1), func(q string) bool { return bareText(q) == bareText(w) })
	}
	var edits []edit
	for _, m := range mouths(p.Prompt) {
		if m.blank || !visual(m.words, m.by) {
			continue
		}
		open := strings.LastIndexAny(p.Prompt[:m.from], quoteMarks)
		if open < 0 {
			continue
		}
		at := sayPart.FindStringIndex(p.Prompt[:open])
		if at == nil {
			continue
		}
		end := m.to + len(p.Prompt[m.to:]) - len(strings.TrimLeft(p.Prompt[m.to:], quoteMarks))
		end += len(p.Prompt[end:]) - len(strings.TrimPrefix(p.Prompt[end:], "（嘴部可见，口型同步）"))
		action := strings.TrimRight(m.words, "。！!…")
		if staging(m.words) {
			action = "，只留现场人声"
		}
		edits = append(edits, edit{at[0], end, action})
	}
	if len(edits) != 0 {
		p.Prompt = withEdits(p.Prompt, edits)
	}
	for i, row := range p.Shots {
		if visual(row.Line, string(row.OnCamera)) {
			p.Shots[i].Line = ""
		}
	}
}
