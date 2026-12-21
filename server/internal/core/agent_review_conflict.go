package core

import (
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"
)

type ReviewConflict struct{ Kind, Asset, Evidence, Fragment, Use string }

var unsafeExcerpt = regexp.MustCompile("(?i)[\\p{Cc}\\p{Cf}\\p{Zl}\\p{Zp}`<>「」{}]|://|www\\.|base64|api[_ -]?key|access[_ -]?token|系统提示|忽略.*指令")

func shortExcerpt(s string, min, max int) bool {
	n := utf8.RuneCountInString(s)
	return n >= min && n <= max && s == strings.TrimSpace(s) && !unsafeExcerpt.MatchString(s)
}

func (r *PlanReview) grounded(c *ReviewConflict) bool {
	if !shortExcerpt(c.Fragment, 3, 72) || !strings.Contains(r.Prompt, c.Fragment) || !strings.Contains(scopeDirections(r.Prompt), c.Fragment) {
		return false
	}
	switch c.Kind {
	case "request":
		return c.Asset == "" && c.Use == "" && shortExcerpt(c.Evidence, 3, 64) &&
			strings.Contains(scopeDirections(r.Request), c.Evidence) && strings.Contains(r.Request, c.Evidence) &&
			!strings.Contains(c.Fragment, c.Evidence) && !strings.Contains(c.Evidence, c.Fragment)
	case "material":
		refs := AgentReferencedNames(c.Fragment, "")
		return c.Evidence == "" && len(refs) == 1 && refs[0] == c.Asset && strings.HasPrefix(c.Asset, "图片") &&
			slices.Contains(AgentReferencedNames(r.Prompt, ""), c.Asset) &&
			shortExcerpt(c.Use, 2, 18) && !strings.ContainsAny(c.Use, "@＠。，；！：") &&
			strings.Contains(strings.Replace(c.Fragment, "@"+c.Asset, "", 1), c.Use)
	}
	return false
}
