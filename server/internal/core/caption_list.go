package core

import (
	"regexp"
	"slices"
	"strings"
)

// A pasted prompt can put a single negative heading above a list in
// either language. Match whole items: "字幕错字" or "blurry text" concerns
// quality, and a watermark or a package label isn't a subtitle.
var (
	negativeHead = regexp.MustCompile(`(?i)(?:^|[。；;，,！!|｜【\[])\s*[-*#•]*\s*(?:中英双语|中文|英文)?\s*(?:(?:负面|反向|负向|反面)(?:提示词?|关键词|词|描述|要求)?|禁止(?:项|事项|内容)|negative[ _-]*prompts?)\s*(?:[（(][^()（）\n]{1,24}[）)])?\s*\**\s*(?:[】\]]\s*[：:]?|[：:]|$)`)
	listCaption  = regexp.MustCompile(`(?i)^(?:` + allThese + `(?:` + captions + `|(?:画面|屏幕|叠加)?文字(?:叠加)?)|(?:closed\s+)?captions?|sub[ -]?titles?|(?:on[ -]?screen\s+)?text(?:\s+overlays?)?)$`)
	negativeItem = regexp.MustCompile(`[^、，,；;。|｜/]+`)
)

// For the preference scan read each listed item as a prohibition, in place.
// Only a subsequent request for captions can remove one from a copied list.
func captionListText(text string, clear bool) string {
	if !containsAny(text, "负面", "反向", "负向", "反面", "禁止", "negative", "Negative", "NEGATIVE") {
		return text
	}
	return outsideQuotes(text, func(part string) string { return captionListsIn(part, clear) })
}

func captionListsIn(text string, clear bool) string {
	rows := strings.Split(text, "\n")
	open := false
	for i, row := range rows {
		head := negativeHead.FindStringIndex(row)
		if head != nil {
			row = row[head[1]:]
		} else if !open {
			continue
		} else if strings.TrimSpace(row) == "" || strings.ContainsAny(row, "：:【】") {
			open = false
			continue
		}
		if changed := captionItems(row, clear); changed != row {
			start := len(rows[i]) - len(row)
			if changed == "" && head != nil {
				start = head[0]
			}
			rows[i] = rows[i][:start] + changed
		}
		row = strings.TrimSpace(row)
		open = row == "" || endsWithAny(row, "、", "，", ",") || listMark.FindString(row) != "" ||
			onlyLaid.MatchString(row) || listCaption.MatchString(row) || strings.EqualFold(row, "watermark")
	}
	return strings.Join(rows, "\n")
}

func captionItems(row string, clear bool) string {
	var out strings.Builder
	changed, last := false, 0
	for _, at := range negativeItem.FindAllStringIndex(row, -1) {
		part := row[at[0]:at[1]]
		item := strings.Trim(listMark.ReplaceAllString(part, ""), " *\t.")
		if rest, matched := listedCaption(item); matched {
			changed = true
			part = "禁止字幕"
			if clear {
				part = rest
			}
		}
		if part != "" {
			if out.Len() > 0 {
				out.WriteString(row[last:at[0]])
			}
			out.WriteString(part)
		}
		last = at[1]
	}
	if !changed {
		return row
	}
	if out.Len() > 0 {
		out.WriteString(row[last:])
	}
	return out.String()
}

func listedCaption(item string) (rest string, matched bool) {
	if listCaption.MatchString(item) {
		return "", true
	}
	if !onlyLaid.MatchString(item) || !strings.ContainsAny(item, "和与及或") {
		return item, false
	}
	items := strings.FieldsFunc(item, func(r rune) bool { return strings.ContainsRune("和与及或", r) })
	n := len(items)
	items = slices.DeleteFunc(items, listCaption.MatchString)
	return strings.Join(items, "、"), len(items) < n
}
