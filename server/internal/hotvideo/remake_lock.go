package hotvideo

import (
	"doubo/server/internal/vision"
	"regexp"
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

func HasPerson(b *vision.Breakdown, swaps []Swap) bool {
	for _, s := range swaps {
		if kindOf(b, s.Name) == "person" {
			return true
		}
	}
	return false
}
