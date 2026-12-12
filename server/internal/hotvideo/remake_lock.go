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

// A long remake follows @视频1 cut by cut, and at each cut the model drifts
// back to the original people and products: only the first shots keep the
// pictures. So the swaps are bound to every shot, before the shots and once
// more after them, and a person's picture gives only the face when a product
// picture gives what is worn (or the person pictures' own outfits mix in).
func lockRules(b *vision.Breakdown, images int, swaps []Swap) (head, tail string) {
	people, things := []string{}, []string{}
	for _, s := range swaps {
		if kindOf(b, s.Name) == "person" {
			people = append(people, pictureOf(b, s))
		} else {
			things = append(things, pictureOf(b, s))
		}
	}
	if len(swaps) == 0 && images > 0 {
		return "换上的人物和商品在全片每一个镜头里都与图片保持一致，切换镜头后不能变回@视频1中的样子。",
			"（全片要求：换上的人物和商品从第一个镜头到最后一个镜头都与图片一致，不随镜头切换变回@视频1中的样子。）"
	}
	all := append(append([]string{}, people...), things...)
	if len(all) == 0 {
		return "", ""
	}
	if len(people) > 0 {
		head += "人物身份严格匹配：" + strings.Join(people, "、") + "在全片每一个镜头里都是图片中的同一个人，面部五官、发型和肤色始终不变；切换镜头、换装、转身或侧脸后，也绝不能变回@视频1中的原人物。"
	}
	if len(things) > 0 {
		head += "主体严格匹配：" + strings.Join(things, "、") + "在全片每一个镜头里都保持图片中的同一款，颜色、材质、款式和细节始终不变，不能换回@视频1中原来的样子。"
	}
	if clothes := wardrobeRefs(b, swaps); len(people) > 0 && len(clothes) > 0 {
		head += "人物图片只用来确定长相和发型；衣着以" + strings.Join(clothes, "、") + "为准，不要换成人物图片里的衣服。"
	}
	face := ""
	if len(people) > 0 {
		face = strings.Join(people, "、") + "的脸在每一个镜头都和图片完全一样，"
	}
	return head, "（全片要求：" + face + strings.Join(all, "、") + "从第一个镜头到最后一个镜头都与图片保持一致，不随镜头切换变回@视频1中的人物和商品。）"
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
