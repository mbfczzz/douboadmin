package core

import (
	"encoding/json"
	"regexp"
	"slices"
	"strings"
)

const (
	pairNoun = `(?:[两二2]个?人(?:物)?|[两二2][个位](?:主角|演员|人物|角色)|[他她]俩|男女主角?|男主[和与跟、]女主|女主[和与跟、]男主)`
	pairWho  = `(?:[男女](?:主角?|生|性|士|孩|人)|[左右]边的?[人男女]|其中一人|另一个人)`
)

var (
	samePair = regexp.MustCompile(`(?:还是|仍是|还用|仍用|依然是|保留|保持|沿用|继续用|仍然是|就用)(?:[这那]|原来|之前|上一?条|上面|刚才|原片|原视频|视频[里中]|的)*` + pairNoun +
		`|` + pairNoun + `(?:的?(?:人[物脸]|长相|身份|形象|外貌|角色))?(?:都|还|也|仍|保持|要|先|完全)*(?:不变|不换|别换|不改|不动|照旧|保持原样|和原来一样|跟之前一样)|(?:同样的?|原来那|原来的|之前那|[这那])` + pairNoun + `(?:继续|照旧|都?保留|还是他们)`)
	newPartner = regexp.MustCompile(`(?:更换|替换|换掉|换个|换一个|重选)(?:其中的?)?(?:` + pairWho + `|人选|演员)|` + pairWho + `(?:主体)?(?:换成|换为|替换|改用|重新生成|由模型生成|自己生成)`)
)

// KeepsPair only applies to a request to reuse both actors. Dialogue, a
// direction to replace one of them and an additional actor are different.
func KeepsPair(q string) bool {
	if !containsAny(q, "两", "二", "2", "俩", "男主", "男女") {
		return false
	}
	text := Compact(scopeDirections(unmarked(q)))
	at := samePair.FindStringIndex(text)
	if at == nil || noAddition.MatchString(text[:at[0]]) || endsWithAny(text[:at[0]], "放弃", "取消", "别再") {
		return false
	}
	if startsWithAny(text[at[0]:], "还是两个人", "依然是两个人", "仍然是两个人", "仍是两个人") ||
		startsWithAny(text[at[1]:], "的台词", "的声音", "的动作", "的衣服", "的服装", "的对白", "的旁白", "的镜头", "的对话", "的背景", "的站位") {
		return false
	}
	return !newPartner.MatchString(text) && AddedRole(q) == "" && !AgentTextOnly(q)
}

func PairGuide(q string) string {
	if !KeepsPair(q) {
		return ""
	}
	return "两位演员都要沿用。优先用用户指定的上一条成片核对两个人的长相与身份，只参考人物，按这次要求改场景和镜头。原来各自绑定的照片不要换。不得自行生成其中一人或写换人指令。缺少其中一人的依据就请用户补上上一条成片或该角色的照片。切反应镜头时按原台词时长安排，不能挤掉长句的时间。"
}

// Trust a video the user named, sent, or chose from the project's works.
// A video in a model's draft alone isn't evidence of who was in the cast.
func (m AgentMemory) pairVideo(in JobInput) []string {
	if m.WithoutVideo || m.storyboardOnly(in.Prompt) {
		return nil
	}
	if named := requestedVideos(in.Prompt); len(named) > 0 {
		return named
	}
	if len(m.Videos) > 0 {
		return m.Videos
	}
	if t := in.AgentTurn; t != nil {
		if made := videoMentions(t.Made); len(made) > 0 {
			return made
		}
		if t.Meant != nil && len(t.Meant.Names) > 0 {
			return t.Meant.Names
		}
	}
	return m.ofKind("视频")
}

// Keep explicit assignments, never infer a second portrait from the file
// count (the second picture can be the location or a product).
func (m AgentMemory) pairPictures(have map[string]bool, prompt, q string) string {
	if m.WithoutImage {
		return ""
	}
	before, now, asked := MaterialRoles(m.Active().Prompt), MaterialRoles(prompt), MaterialRoles(q)
	cast := m.lastCast()
	roles := []string{"男主", "女主"}
	if len(cast) == 2 && len(asked["男主"]) == 0 && len(asked["女主"]) == 0 {
		roles = []string{cast[0].Role, cast[1].Role}
	}
	for _, face := range cast {
		before[face.Role] = []string{strings.TrimPrefix(face.Image, "@")}
	}
	var photos []string
	for _, role := range roles {
		files := before[role]
		if len(asked[role]) > 0 {
			files = asked[role]
		} else if len(files) != 1 || m.Files[files[0]] == "" {
			return ""
		}
		if len(files) != 1 || !strings.HasPrefix(files[0], "图片") || !have[files[0]] || m.RefusesPicture(q, files[0]) ||
			len(now[role]) != 0 && !slices.Equal(files, now[role]) {
			return ""
		}
		photos = append(photos, files[0])
	}
	if photos[0] == photos[1] {
		return ""
	}
	return roles[0] + "参考@" + photos[0] + "，" + roles[1] + "参考@" + photos[1] + "。"
}

// Correct only role directions, never the characters' actual lines.
var inventPartner = regexp.MustCompile(`(` + pairWho + `)(?:的?(?:形象|长相|外貌))?(?:(?:由|让|交给)?(?:模型|[Aa][Ii]|系统)(?:自行|自己|自动|自由|重新|随机)?|自行|随机)(?:生成|设计|设定)`)

func keepPartner(text string) string {
	return outsideQuotes(text, func(s string) string {
		return inventPartner.ReplaceAllString(s, "${1}沿用原角色")
	})
}

const pairIdentity = "两人各自的长相和身份全程不变，切镜、反打或重新入镜时不换人，场景、动作和机位按本版分镜。"

// KeepPair binds the actual generation prompt, not just the text next to
// the card. If neither the previous work nor two assigned photos can be
// used, ask for exactly the missing evidence before offering generation.
func (m AgentMemory) KeepPair(reply string, in JobInput, have map[string]bool) string {
	if !KeepsPair(in.Prompt) || in.filmStep() != nil {
		return reply
	}
	p, info, at := lastFilmPlan(reply)
	if at == nil || p.Kind == "image" || p.Kind == "图片" || readPart(info.Part) > 0 || len(p.FaceReplacement) > 0 {
		return reply
	}
	m.materialRules(in.Prompt)
	sources := m.pairVideo(in)
	used := videoMentions(p.Prompt + "\n" + p.EditVideo)
	if len(sources) > 1 || len(used) > 0 && !slices.Equal(sources, used) {
		return "需要沿用哪段视频里的两个人？请告诉我视频编号。"
	}
	binding := m.pairPictures(have, p.Prompt, in.Prompt)
	// Don't add a potentially billable video to two known portraits unless
	// the user selected the video or the plan already uses it.
	if len(sources) == 1 && have[sources[0]] && (binding == "" || len(used) > 0 || len(requestedVideos(in.Prompt)) > 0) {
		source := sources[0]
		if len(used) > 0 || m.byReference != nil && m.byReference(source) {
			binding = "只参考@" + source + "中两位人物各自的外貌。"
		}
	}
	if binding == "" {
		if m.WithoutVideo || m.storyboardOnly(in.Prompt) || len(sources) > 0 {
			return "这版还缺人物参考。请补上缺少的角色照片并说明对应关系，才能沿用原来的两个人。"
		}
		return "还缺能确认两个人长相的素材。请发上一条两人同框的视频，或补上缺少的角色照片并说明对应关系。"
	}
	fields := map[string]json.RawMessage{}
	if json.Unmarshal([]byte(reply[at[4]:at[5]]), &fields) != nil {
		return reply
	}
	for _, key := range []string{"prompt", "editPrompt"} {
		var text string
		if json.Unmarshal(fields[key], &text) != nil || text == "" {
			continue
		}
		text = keepPartner(text)
		if !strings.Contains(text, binding+pairIdentity) {
			body, captions := strings.CutSuffix(text, "\n"+removeCaptionLine)
			text = body + "\n【人物】" + binding + pairIdentity
			if captions {
				text += "\n" + removeCaptionLine
			}
		}
		if len([]rune(text)) > MaxPlanPromptChars {
			return planTooLong
		}
		fields[key] = Data(text)
	}
	var shots []map[string]json.RawMessage
	if json.Unmarshal(fields["shots"], &shots) == nil && len(shots) == len(p.Shots) {
		for i, row := range p.Shots {
			if kept := keepPartner(row.Scene); kept != row.Scene {
				shots[i]["scene"] = Data(kept)
			}
		}
		fields["shots"] = Data(shots)
	}
	return keepPartner(reply[:at[0]]) + reply[at[0]:at[4]] + planText(fields) + keepPartner(reply[at[5]:])
}
