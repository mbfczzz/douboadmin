package provider

import (
	"regexp"
	"sort"
	"strings"
)

// A plan may not use a person photo for a product's look, nor a product
// picture for a person, by what each picture was seen to be (picture_notes):
// the generation would draw the wrong thing. Unless the user said this turn
// what the picture is for, the plan becomes a question.
var (
	productAfter  = regexp.MustCompile(`@图片(\d+)\s*(?:中的|里的|的)?\s*(商品|产品|包装)`)
	productBefore = regexp.MustCompile(`(\p{Han}{1,24}?)(?:的)?(?:外观|外形|样子|造型)(?:以|按照|按|参考|跟随|沿用|使用|用)\s*@图片(\d+)`)
	personAfter   = regexp.MustCompile(`@图片(\d+)\s*(?:中的|里的|的)?\s*(人物|女生|男生|女孩|男孩|女子|男子|女人|男人|模特|主角|演员)`)
	faceBindings  = regexp.MustCompile(`"faces"\s*:\s*\[([^\]]*)\]`)
	mentionNumber = regexp.MustCompile(`@图片(\d+)`)
	// A person, or what a person photo lends (looks, hair, clothes).
	personWords = []string{"人", "女", "男", "她", "他", "主角", "模特", "演员", "角色", "孩", "宝宝", "妈", "爸", "脸", "五官", "发", "妆", "衣", "服", "裙", "裤", "穿", "鞋", "帽", "身材", "体型", "肤", "形象"}
)

func pictureMisuse(reply, question string, seen map[string]pictureNote) string {
	names := make([]string, 0, len(seen))
	for name := range seen {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, block := range planBlock.FindAllStringSubmatch(reply, -1) {
		plan := block[2]
		for _, name := range names {
			n, number := seen[name], strings.TrimPrefix(name, "图片")
			switch n.Kind {
			case "人物照":
				if what := productUse(plan, number); what != "" && !shows(n.Note, what) && !told(question, name, func(c string) bool {
					return containsWord(c, []string{"商品", "产品", "包装"}) || shows(c, what)
				}) {
					return "@" + name + " 是一张人物照片，方案却把它当成了" + what + "。请补充" + what + "的图片，或告诉我这张照片的用途，我再重新出方案。"
				}
			case "商品图":
				if personUse(plan, number) && !told(question, name, func(c string) bool { return containsWord(c, personWords) }) {
					return "@" + name + " 是一张商品图，方案却把它当成了人物。请补充人物照片，或告诉我这张图的用途，我再重新出方案。"
				}
			}
		}
	}
	return ""
}

// productUse is what the plan takes the picture's look for, when that is
// not a person ("香薰蜡烛外观以@图片1为准" → 香薰蜡烛).
func productUse(plan, number string) string {
	for _, m := range productAfter.FindAllStringSubmatch(plan, -1) {
		if m[1] == number {
			return "商品"
		}
	}
	for _, m := range productBefore.FindAllStringSubmatch(plan, -1) {
		what := []rune(m[1])
		if m[2] != number {
			continue
		}
		if len(what) > 6 {
			what = what[len(what)-6:]
		}
		if thing := string(what); !containsWord(thing, personWords) {
			return thing
		}
	}
	return ""
}

// personUse: the plan casts the picture as a person, or binds a face to it.
func personUse(plan, number string) bool {
	for _, m := range personAfter.FindAllStringSubmatch(plan, -1) {
		if m[1] == number {
			return true
		}
	}
	for _, faces := range faceBindings.FindAllStringSubmatch(plan, -1) {
		for _, m := range mentionNumber.FindAllStringSubmatch(faces[1], -1) {
			if m[1] == number {
				return true
			}
		}
	}
	return false
}

// shows: the picture's note names the thing (a person holding the product).
func shows(note, thing string) bool {
	r := []rune(thing)
	for i := 0; i+2 <= len(r); i++ {
		if strings.Contains(note, string(r[i:i+2])) {
			return true
		}
	}
	return false
}

// told: this turn the user said the picture is for that use (a clause
// naming the picture says so: "@图片1 是商品图").
func told(question, name string, says func(string) bool) bool {
	q := strings.NewReplacer("＠", "@", " ", "").Replace(question)
	for _, clause := range strings.FieldsFunc(q, func(r rune) bool { return strings.ContainsRune("，,。；;！!？?\n", r) }) {
		if i := strings.Index(clause, name); i >= 0 && !digitAfter(clause, i+len(name)) && says(strings.Replace(clause, name, "", 1)) {
			return true
		}
	}
	return false
}

func digitAfter(s string, i int) bool { return i < len(s) && s[i] >= '0' && s[i] <= '9' }

func containsWord(s string, words []string) bool {
	for _, w := range words {
		if strings.Contains(s, w) {
			return true
		}
	}
	return false
}
