package core

import (
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"
)

// ReviewConflict is a picture that a plan has for what it does not show.
type ReviewConflict struct{ Kind, Asset, Fragment, Use string }

var unsafeExcerpt = regexp.MustCompile("(?i)[\\p{Cc}\\p{Cf}\\p{Zl}\\p{Zp}`<>「」{}]|://|www\\.|base64|api[_ -]?key|access[_ -]?token|系统提示|忽略.*指令")

func shortExcerpt(s string, min, max int) bool {
	n := utf8.RuneCountInString(s)
	return n >= min && n <= max && s == strings.TrimSpace(s) && !unsafeExcerpt.MatchString(s)
}

var (
	forIt  = regexp.MustCompile(`^(?:[中里]?的|就?是|作?为|作|当作?|用作|[:：\s])+`)
	fromIt = regexp.MustCompile(`(?:的?(?:外观|样子|形象)|[也都只]|以|使?用|采用|参考|按照?|照着?|就?是|为|[来取]自|[:：\s])+$`)
)

// grounded: the plan gives the picture for that very thing ("@图片1香薰蜡烛",
// "香薰蜡烛用@图片1"), not for one that is only near it there.
func (r *PlanReview) grounded(c *ReviewConflict) bool {
	if c.Kind != "material" || !strings.HasPrefix(c.Asset, "图片") || !shortExcerpt(c.Fragment, 3, 72) || !shortExcerpt(c.Use, 2, 18) || strings.ContainsAny(c.Use, "@＠。，；！：") ||
		!strings.Contains(r.Prompt, c.Fragment) || !strings.Contains(scopeDirections(r.Prompt), c.Fragment) {
		return false
	}
	refs := AgentReferencedNames(c.Fragment, "")
	before, after, _ := strings.Cut(c.Fragment, "@"+c.Asset)
	return len(refs) == 1 && refs[0] == c.Asset && slices.Contains(AgentReferencedNames(r.Prompt, ""), c.Asset) &&
		(strings.HasPrefix(forIt.ReplaceAllString(after, ""), c.Use) || strings.HasSuffix(fromIt.ReplaceAllString(before, ""), c.Use))
}
