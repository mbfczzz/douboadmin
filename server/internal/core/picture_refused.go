package core

import (
	"encoding/json"
	"regexp"
	"slices"
	"strings"
)

// A picture that the user does not want is out for good: whatever would put
// it in by itself (the last picture of a drama's part, the portrait of its
// cast) asks here first.

// noTies says it in other words ("跟@图片23没关系"), told in those that the
// rules know.
var noTies = regexp.MustCompile(`(?:这个?|[它我])?[跟和与同](\s*[@＠]?\s*(?:图片?|照片)\s*[0-9０-９]+)(?:都|也|完全|根本|毫)*(?:没有?|无)(?:任何|什么|半点)?(?:关系|关联|关)`)

func noPart(text string) string {
	if !strings.Contains(text, "关") {
		return text
	}
	return outsideQuotes(text, func(s string) string { return noTies.ReplaceAllString(s, "不要$1") })
}

// RefusesPicture: a message, or else what was last said before it, has this
// picture (图片18) left out.
func (m AgentMemory) RefusesPicture(q, name string) (refused bool) {
	name = strings.TrimPrefix(name, "@")
	if name == "" {
		return false
	}
	for _, said := range append(slices.Clone(m.Rules), q) {
		for _, ref := range sourceRequests(canonicalFiles(m.labelled(AsGiven(said)))) {
			if ref.name == name {
				refused = ref.exclude
			}
		}
	}
	return refused
}

var (
	// itsUse is a picture with the words that put it to use, which go with it.
	refFile = `[@＠]\s*(?:图片?|照片)\s*([0-9０-９]+)`
	itsUse  = regexp.MustCompile(`(?:以|用|把|将)?` + refFile + `(?:作为?|当作?|为|做)(?:视频|画面|这段|本段)?的?(?:首帧|开头|开场|起始画面|参考图?|主参考)[，,]?|[（(]\s*(?:参考|见|即|对应)?` + refFile + `\s*[）)]|` +
		`(?:严格|仅|完全|主要)?(?:参考|参照|按照?|依照|沿用|来自)` + refFile + `(?:[里中上]?的)?|(?:就)?是` + refFile + `[里中上]的|` + refFile + `(?:[里中上]?(?:这[位个]|那[位个])?的|[里中上])?\s*`)
	// onlyIts is a clause that says nothing but where that picture is used
	// ("背景用@图片2", "桌上放着@图片1"): without it, half a sentence.
	onlyIts  = regexp.MustCompile(`(?:用|使用|采用|参考|参照|放着?|摆着?|拿着?|戴着?|穿着?|换成|换为|替换为|为|是|和|与|有|展示|出现)\s*` + refFile + `(?:[里中上]?的?(?:人物?|商品|产品|图案?))?\s*$`)
	emptyRow = regexp.MustCompile(`(?m)^(?:【[^】\n]*】)?[\s，,。；;、：:]*$\n?`)
)

// WithoutRefused is a reply whose plan leaves out the pictures that the user
// does not want: the model may write one in all the same, and to take it out
// is not for the user to ask again. What stands beside a picture tells what
// is to be seen, and stays. Who is replaced by it is another matter: that
// needs another photo, which is asked for.
func (m AgentMemory) WithoutRefused(reply, q string) string {
	if !strings.ContainsAny(reply, "@＠") {
		return reply
	}
	verdict := map[string]bool{}
	off := func(text string) bool {
		for _, name := range pictureRefs(canonicalFiles(text)) {
			if _, known := verdict[name]; !known {
				verdict[name] = m.RefusesPicture(q, name)
			}
			if verdict[name] {
				return true
			}
		}
		return false
	}
	lead := false // whoever the film is about was only that picture: who is it to be then?
	clean := func(text string) string {
		text = withoutLeftOvers(eachClause(text, func(part, _ string) string {
			if len(pictureRefs(canonicalFiles(part))) == 1 && onlyIts.MatchString(part) && off(part) {
				lead = lead || anyActor.MatchString(part) || containsAny(part, "主体", "人物", "模特", "角色")
				return leftOver
			}
			return part
		}))
		return itsUse.ReplaceAllStringFunc(text, func(use string) string {
			if off(use) {
				return ""
			}
			return use
		})
	}
	return planFence.ReplaceAllStringFunc(reply, func(block string) string {
		b, fields := planFence.FindStringSubmatch(block), map[string]json.RawMessage{}
		var p facePlan
		if json.Unmarshal([]byte(b[2]), &fields) != nil || json.Unmarshal([]byte(b[2]), &p) != nil || p.Prompt == "" || len(p.FaceReplacement) > 0 {
			return block
		}
		prompt := clean(p.Prompt)
		if prompt == p.Prompt && !slices.ContainsFunc(p.Shots, func(s planShot) bool { return clean(s.Asset+s.Scene) != s.Asset+s.Scene }) {
			return block
		}
		if prompt = strings.TrimSpace(emptyRow.ReplaceAllString(prompt, "")); lead || len([]rune(prompt)) < 4 {
			return block // or it was all there was
		}
		fields["prompt"] = Data(prompt)
		var shots []map[string]any
		if json.Unmarshal(fields["shots"], &shots) == nil && len(shots) > 0 {
			for _, shot := range shots {
				for _, key := range []string{"asset", "scene"} {
					if text, ok := shot[key].(string); ok {
						if shot[key] = clean(text); key == "asset" && shot[key] != text {
							shot[key] = ""
						}
					}
				}
			}
			fields["shots"] = Data(shots)
		}
		return strings.Replace(block, b[2], planText(fields)+"\n", 1)
	})
}

// withoutHollowCast is a reply without a faceReplacement that names nobody's
// picture: the model filled in the form of a plan that replaces no one, and
// the user would be asked for a portrait they never spoke of. swaps: they
// did ask for somebody to be replaced.
func withoutHollowCast(reply string, swaps bool) string {
	if swaps {
		return reply
	}
	return planFence.ReplaceAllStringFunc(reply, func(block string) string {
		m, fields := planFence.FindStringSubmatch(block), map[string]json.RawMessage{}
		if !strings.Contains(m[2], `"faceReplacement"`) || json.Unmarshal([]byte(m[2]), &fields) != nil {
			return block
		}
		var cast faceReplacement
		if json.Unmarshal(fields["faceReplacement"], &cast) != nil && string(fields["faceReplacement"]) != `""` ||
			slices.ContainsFunc(cast.Faces, func(f faceReference) bool { return strings.TrimSpace(f.Image) != "" }) {
			return block
		}
		delete(fields, "faceReplacement")
		return strings.Replace(block, m[2], planText(fields)+"\n", 1)
	})
}
