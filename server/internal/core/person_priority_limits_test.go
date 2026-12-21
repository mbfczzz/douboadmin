package core

import (
	"strings"
	"testing"
	"unicode/utf8"
)

func TestPriorityPromptEveryLimitWithCaptionSwitch(t *testing.T) {
	for _, q := range []string{"整个人按图片来", "只换脸", "保留原片服装"} {
		e := EditInstructions{Source: "视频1", Notes: []string{"店员保持原样"}}
		e.AddPerson("女主", "图片2")
		e.AddPerson("男主", "图片1")
		e.Request(q)
		clean := e
		clean.NoCaptions = true
		for _, ref := range []bool{true, false} {
			for limit := 50; limit <= 550; limit++ {
				base, err := e.PersonPrompt(ref, limit)
				withCaption, captionErr := clean.PersonPrompt(ref, limit)
				if err != nil {
					if base != "" || captionErr == nil {
						t.Fatalf("inconsistent failure at %d", limit)
					}
					continue
				}
				if captionErr == nil && utf8.RuneCountInString(base+"\n"+RemoveCaptionLine) > limit {
					t.Fatalf("limit %d: toggle overflows, base=%d; compact prompt with caption=%d", limit, utf8.RuneCountInString(base), utf8.RuneCountInString(withCaption))
				}
				for _, text := range []string{base, withCaption} {
					if text == "" {
						continue
					}
					if utf8.RuneCountInString(text) > limit || strings.Count(text, FaceReplacementPriority) != 1 ||
						!strings.Contains(text, "不得串脸") || !strings.Contains(text, "店员保持原样") || strings.Count(text, "@图片1") != 1 || strings.Count(text, "@图片2") != 1 {
						t.Fatalf("limit %d: %s", limit, text)
					}
				}
			}
		}
	}
}
