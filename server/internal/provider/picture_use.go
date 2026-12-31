package provider

import (
	"context"
	"doubo/server/internal/core"
	"doubo/server/internal/store"
	"encoding/json"
	"maps"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// A plan may not use a person photo for a product's look, nor a product
// picture for a person, by what each picture was seen to be (picture_notes):
// the generation would draw the wrong thing. Unless the user said this turn
// what the picture is for, the plan becomes a question.
var (
	productAfter  = regexp.MustCompile(`@图片(\d+)\s*(?:中的|里的|的)?\s*(商品|产品|包装)`)
	productBefore = regexp.MustCompile(`(\p{Han}{1,24}?)(?:的)?(?:外观|外形|样子|造型)(?:以|按照|按|参考|跟随|沿用|使用|用)\s*@图片(\d+)`)
	personAfter   = regexp.MustCompile(`@图片(\d+)\s*(?:中的|里的|的)?\s*(人物|女主|男主|女生|男生|女孩|男孩|女子|男子|女人|男人|模特|主角|演员)`)
	mentionNumber = regexp.MustCompile(`@图片(\d+)`)
	// A person, or what a person photo lends (looks, hair, clothes).
	sceneWords  = []string{"背景", "环境", "场景", "光线", "风格", "布景"}
	heldWords   = []string{"手持", "拿着", "手里", "手中", "手拿", "捧", "产品", "商品", "包装", "瓶", "盒", "袋"}
	personWords = []string{"主播", "主体", "老师", "老板", "医生", "大夫", "店员", "教练", "顾客", "嘉宾", "长相", "容貌", "样貌", "神态", "人", "女", "男", "她", "他", "主角", "模特", "演员", "角色", "孩", "宝宝", "妈", "爸", "脸", "五官", "发", "妆", "衣", "服", "裙", "裤", "穿", "鞋", "帽", "身材", "体型", "肤", "形象"}
)

// shownThere is a person in the note on a product's picture ("女子手持面霜").
var shownThere = regexp.MustCompile(`[女男](?:子|生|性|人|孩|主|模)|模特|人物|真人|孩子|宝宝|人脸|面部`)

// misuse is a picture that a plan has for what it does not show.
type misuse struct{ name, kind, what string }

// pictureMisuse asks about the first of them. shown: the plan the user saw
// before; a use it had already is no news, and is left as it is.
func pictureMisuse(reply, question string, seen map[string]pictureNote, shown ...string) string {
	all := newMisuses(reply, question, seen, shown...)
	switch {
	case len(all) == 0:
		return ""
	case all[0].kind == "人物照":
		return "@" + all[0].name + " 是一张人物照片，方案却把它当成了" + all[0].what + "。请补充" + all[0].what + "的图片，或告诉我这张照片的用途，我再重新出方案。"
	}
	return "@" + all[0].name + " 是一张商品图，方案却把它当成了人物。请补充人物照片，或告诉我这张图的用途，我再重新出方案。"
}

func newMisuses(reply, question string, seen map[string]pictureNote, shown ...string) []misuse {
	all := misuses(reply, question, seen)
	for _, before := range shown {
		was := misuses(before, question, seen)
		all = slices.DeleteFunc(all, func(m misuse) bool { return slices.Contains(was, m) })
	}
	return all
}

// misuses inspects only fields used by generation. A title, a spoken quote and
// the thumbnail for a shot do not specify what the picture represents.
func misuses(reply, question string, seen map[string]pictureNote) (all []misuse) {
	for _, block := range planBlock.FindAllStringSubmatch(reply, -1) {
		var card struct {
			Prompt, EditPrompt string
			Shots              []struct{ Scene string }
			FaceReplacement    struct{ Faces []struct{ Image string } }
		}
		if len(seen) == 0 || json.Unmarshal([]byte(block[2]), &card) != nil || card.Prompt == "" {
			continue
		}
		visual := []string{card.Prompt}
		if len(card.FaceReplacement.Faces) > 0 {
			visual = append(visual, card.EditPrompt)
		}
		for _, shot := range card.Shots {
			visual = append(visual, shot.Scene)
		}
		plan := core.MaterialDirections(strings.Join(visual, "\n"))
		roles := core.MaterialRoles(plan)
		for _, face := range card.FaceReplacement.Faces {
			roles["人物"] = append(roles["人物"], strings.TrimPrefix(core.MaterialDirections(face.Image), "@"))
		}
		for _, name := range slices.Sorted(maps.Keys(seen)) {
			n, what := seen[name], ""
			switch n.Kind {
			case "人物照":
				if what = productUse(plan, strings.TrimPrefix(name, "图片")); what == "" && slices.Contains(roles["商品"], name) {
					what = "商品"
				}
				if shows(n.Note, what) || what == "商品" && containsWord(n.Note, heldWords) {
					continue
				}
			case "商品图":
				if personUse(plan, name, roles) && !shownThere.MatchString(n.Note) {
					what = "人物"
				}
			}
			if what != "" && !declaredPicture(question, name, what) {
				all = append(all, misuse{name, n.Kind, what})
			}
		}
	}
	return all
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
		if thing := string(what); !containsWord(thing, personWords) && !containsWord(thing, sceneWords) && !doesThings(plan, thing) {
			return thing
		}
	}
	return ""
}

// doesThings: a name that no list has is that of a person, who speaks and walks in
// the plan ("凯拉外观以@图片10为准。凯拉走进更衣室"), or is said to be one.
func doesThings(plan, name string) bool {
	return len([]rune(name)) > 1 && !containsWord(name, []string{"猫", "狗", "兔", "鸟", "熊", "龙", "马"}) &&
		regexp.MustCompile(regexp.QuoteMeta(name)+`(?:[^，。；：:\n]{0,3}(?:说|开口|微笑|走|跑|站|坐|跪|抬头|低头|转身|回头|看[向着]|伸手|拿起|举起|穿着?|戴着?|点头|哭|唱|跳)|[：:（(][^。；\n]{0,14}(?:岁|[男女]))`).MatchString(plan)
}

// personUse: the plan casts the picture as a person, or binds a face to it.
func personUse(plan, name string, roles map[string][]string) bool {
	for _, role := range []string{"女主", "男主", "主角", "人物", "模特"} {
		if slices.Contains(roles[role], name) {
			return true
		}
	}
	for _, m := range personAfter.FindAllStringSubmatch(plan, -1) {
		if "图片"+m[1] == name {
			return true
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

// A correction must describe this picture. A woman holding @图片2's
// product and a mention of another file in the same sentence are not proof.
var pictureDeclaration = regexp.MustCompile(`^(?:就是|是|作为|用作|用于|用来做|作|做|[:：]|中的|里的|的)(.+)$`)

// Named before the picture, a thing is in it ("产品用@图片1里的"), or the scene
// is as there ("背景也用@图片1的"). "商品换成@图片1" alone does not tell so.
var (
	thingBefore   = regexp.MustCompile(`(\p{Han}{1,12}?)[也都就要]*(?:用|按照?|照着?|参考|换成|换为|改成|改为|替换成|替换为|跟|和|以|是|沿用)$`)
	insidePicture = regexp.MustCompile(`^[里中上]面?的?`)
)

func declaredBefore(before, after, what string) bool {
	m := thingBefore.FindStringSubmatch(before)
	return m != nil && (containsWord(what, sceneWords) || insidePicture.MatchString(after)) &&
		(shows(m[1], what) || what == "商品" && containsWord(m[1], []string{"产品", "包装"}))
}

func declaredPicture(question, name, what string) bool {
	q := core.Compact(core.MaterialDirections(question))
	for _, clause := range strings.FieldsFunc(q, func(r rune) bool { return strings.ContainsRune("，,。；;！!？?\n", r) }) {
		refs := mentionNumber.FindAllStringIndex(clause, -1)
		for i, at := range refs {
			if clause[at[0]:at[1]] != "@"+name {
				continue
			}
			end := len(clause)
			if i+1 < len(refs) {
				end = refs[i+1][0]
			}
			before, after := clause[:at[0]], clause[at[1]:end]
			if strings.HasSuffix(before, "不用") || strings.HasSuffix(before, "不要用") || strings.HasSuffix(before, "不是") {
				continue
			}
			if what != "人物" && (declaredBefore(before, after, what) || strings.HasPrefix(strings.TrimLeft(after, "（(【《"), what)) { // "@图片10 凯拉"
				return true
			}
			match := pictureDeclaration.FindStringSubmatch(after)
			if match == nil {
				continue
			}
			description := match[1]
			if what == "人物" {
				if !containsWord(description, []string{"的衣服", "的外套", "的服装", "的穿搭"}) && (personAfter.MatchString("@"+name+description) || strings.HasPrefix(description, "人像")) {
					return true
				}
			} else if !personAfter.MatchString("@"+name+description) && (containsWord(description, []string{"商品", "产品", "包装"}) || shows(description, what)) {
				return true
			}
		}
	}
	return false
}

func containsWord(s string, words []string) bool {
	for _, w := range words {
		if strings.Contains(s, w) {
			return true
		}
	}
	return false
}

// personLooks is the notes on the person photos, by 图片N.
func personLooks(seen map[string]pictureNote) map[string]string {
	looks := map[string]string{}
	for name, n := range seen {
		if n.Kind == "人物照" {
			looks[name] = n.Note
		}
	}
	return looks
}

// CachedPersonLook is the note on a person's photo when the Agent has looked
// at it; a remake reads no picture for this.
func CachedPersonLook(ctx context.Context, s store.Store, owner, id string) string {
	n, _, err := keptPicture(ctx, s, owner, id)
	if err != nil || n.Status != "done" || n.Kind != "人物照" {
		return ""
	}
	return n.Note
}

// CachedSwapIssue checks an explicit selection against an existing note.
// No new media is read. Missing notes, clothes and a visible second subject
// are not grounds to reject a user's choice.
func CachedSwapIssue(ctx context.Context, s store.Store, owner, id string, index int, kind, subject, request string) string {
	n, _, err := keptPicture(ctx, s, owner, id)
	if err != nil || n.Status != "done" || n.Note == "" {
		return ""
	}
	name := "图片" + strconv.Itoa(index)
	switch {
	case kind == "person" && n.Kind == "商品图":
		if containsWord(n.Note, personWords) || declaredPicture(request, name, "人物") {
			return ""
		}
	case kind == "product" && n.Kind == "人物照":
		if containsWord(subject, personWords) || shows(n.Note, subject) || declaredPicture(request, name, subject) {
			return ""
		}
	default:
		return ""
	}
	return "@" + name + " 看起来是" + n.Kind + "，不像「" + subject + "」。换一张图，或检查一下选的替换对象。"
}
