package hotvideo

import (
	"doubo/server/internal/vision"
	"regexp"
	"strings"
)

// Only a separately identified garment may dress a person. Handheld
// products, bags and shoes have their own bindings, not a wardrobe role.
var garment = regexp.MustCompile(`(?i)服装|衣服|穿搭|上衣|外套|大衣|毛衣|卫衣|衬衫|t恤|羽绒服|风衣|西装|西服|连衣裙|半身裙|长裙|短裙|裤子|长裤|短裤|牛仔裤|针织衫|夹克|旗袍|礼服`)

func wardrobeRefs(b *vision.Breakdown, swaps []Swap) []string {
	var refs []string
	for _, s := range swaps {
		if kindOf(b, s.Name) == "product" && garment.MatchString(s.Name) {
			refs = append(refs, pictureOf(b, s))
		}
	}
	return refs
}

func HasWardrobe(b *vision.Breakdown, swaps []Swap) bool {
	return len(wardrobeRefs(b, swaps)) > 0
}

func kindOf(b *vision.Breakdown, name string) string {
	if b != nil {
		for _, s := range b.Subjects {
			if s.Name == name {
				return s.Kind
			}
		}
	}
	return "other"
}

// SubjectKind is the breakdown's kind of a subject (person, product, other).
func SubjectKind(b *vision.Breakdown, name string) string { return kindOf(b, name) }

// Replace only garments worn by a bound character. A garment on display,
// a different person's outfit and spoken lines must keep their own wording.
func dressReplaced(b *vision.Breakdown, swaps []Swap, put func(string) string) func(string) string {
	if b == nil {
		return put
	}
	var people, clothes []string
	for _, s := range swaps {
		if kindOf(b, s.Name) == "person" {
			people = append(people, regexp.QuoteMeta(pictureOf(b, s)))
		}
	}
	if len(people) == 0 {
		return put
	}
	selected := map[string]bool{}
	for _, s := range swaps {
		selected[s.Name] = true
	}
	for _, s := range b.Subjects {
		if !selected[s.Name] && s.Kind == "product" && garment.MatchString(s.Name) {
			clothes = append(clothes, regexp.QuoteMeta(s.Name))
		}
	}
	if len(clothes) == 0 {
		return put
	}
	worn := regexp.MustCompile("((?:" + strings.Join(people, "|") + ")(?:身穿|穿着|穿上|穿|换上|换成|的)(?:了)?)(?:第[一二三四五六七八九十百0-9]+[套件款身])?(?:" + strings.Join(clothes, "|") + ")")
	return func(line string) string { return worn.ReplaceAllString(put(line), "${1}对应参考图中的服装") }
}
