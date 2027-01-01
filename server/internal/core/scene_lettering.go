package core

import (
	"encoding/json"
	"regexp"
	"strings"
)

// A user can spell out a sign after a draft used a homophone. Accept
// just one explicit, short inscription. Don't infer spelling from image
// contents, general remarks about a brand, or the words actors say.
var (
	inscription  = regexp.MustCompile(`(?:把|将|写上|显示|打出|呈现|出现|印上|放上|写着|标上|改成|改为)?\s*[“「『"]?([\p{Han}A-Za-z]{3,12})[”」』"]?\s*这([一二两三四五六七八九十0-9]{1,2})个大?字`)
	signSpelling = regexp.MustCompile(`(?:招牌|门头|片名|店名|牌匾|片尾|标语|结尾文字)(?:上|写|着|上面|写上|要|请|改为|改成|换成|显示|为|是|文字|[：:\s])*[“「『"]([\p{Han}A-Za-z]{3,12})[”」』"]`)
	onSign       = regexp.MustCompile(`(?:写[着上]?|显示|印着|刻着|字样|店名|标语|招牌|门头|牌匾|落版|片名|片尾)[：:\s]*$`)
	signAfter    = regexp.MustCompile(`^(?:这?[一二三四五六七八九十0-9]+个大?字|的?字样|的?(?:招牌|牌匾|门头|店名|标语))`)
)

func requestedSign(q string) string {
	if !containsAny(q, "个字", "个大字", "招牌", "门头", "片尾", "店名", "标语", "牌匾", "片名") {
		return ""
	}
	q = quotedSpeech.ReplaceAllString(q, "…")
	if containsAny(q, "不要写", "不能写", "禁止", "去掉", "删掉", "不出现", "不要显示", "不要出现", "取消", "不显示") {
		return ""
	}
	names := map[string]bool{}
	for _, hit := range inscription.FindAllStringSubmatch(q, 3) {
		if int(countIn(hit[2])) == len([]rune(hit[1])) {
			names[hit[1]] = true
		}
	}
	for _, hit := range signSpelling.FindAllStringSubmatch(q, 3) {
		names[hit[1]] = true
	}
	if len(names) == 1 {
		for name := range names {
			return name
		}
	}
	return ""
}

func signWords(text string, visit func(string) string) string {
	var edits []edit
	for _, q := range dialogueQuote.FindAllStringIndex(text, -1) {
		before, after := tailOf(text[:q[0]], 18), text[q[1]:]
		if saidCue.MatchString(before) || !onSign.MatchString(before) && !signAfter.MatchString(after) {
			continue
		}
		word := strings.Trim(text[q[0]:q[1]], quoteMarks)
		if newWord := visit(word); newWord != word {
			start := q[0] + strings.Index(text[q[0]:q[1]], word)
			edits = append(edits, edit{start, start + len(word), newWord})
		}
	}
	return withEdits(text, edits)
}

// Only a single one-character discrepancy is safe to repair. Apply it
// to the visual directions in all three places the client can read them.
func alignSign(fields map[string]json.RawMessage, q, prompt string) bool {
	want := requestedSign(q)
	if want == "" {
		return false
	}
	known := []rune(want)
	candidates := map[string]bool{}
	signWords(prompt, func(word string) string {
		if got := []rune(word); len(got) == len(known) {
			diff := 0
			for i := range got {
				if got[i] != known[i] {
					diff++
				}
			}
			if diff <= 1 {
				candidates[word] = true
			}
		}
		return word
	})
	if len(candidates) != 1 || candidates[want] {
		return false
	}
	swap := func(word string) string {
		if candidates[word] {
			return want
		}
		return word
	}
	fix := func(row map[string]json.RawMessage, key string) {
		var text string
		if json.Unmarshal(row[key], &text) == nil {
			if v := signWords(text, swap); v != text {
				row[key] = Data(v)
			}
		}
	}
	for _, k := range []string{"prompt", "camera", "color", "light"} {
		fix(fields, k)
	}
	var rows []map[string]json.RawMessage
	if json.Unmarshal(fields["shots"], &rows) == nil && len(rows) > 0 {
		for _, row := range rows {
			fix(row, "scene")
		}
		fields["shots"] = Data(rows)
	}
	return true
}
