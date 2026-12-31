package core

import (
	"encoding/json"
	"regexp"
	"slices"
	"strings"
)

// Putting someone else into the scene is not permission to replace anyone.
var (
	addedRole  = regexp.MustCompile(`(?:新增|添加|加入|增加|加上|加进|加|添|安排|放入)(?:一?个|一?位|一?名|两[个名位]|新的?|出镜的?|[男女]|现场|图中(?:的)?|@?图片?\d+的?)*(口播人(?:物|员)?|主持人|讲解员|出镜人(?:物)?|主播|解说员|路人|人物|角色|模特|演员|[男女]主角?|小朋友|个人|人)(?:$|[到进在来站走，。,；！!和与说]|出镜|用|保留|拿|讲|做|不|但)`)
	addPicture = regexp.MustCompile(`把(?:@?图片?\d+|照片)(?:中|里)?的?(?:人物?|男生|女生|[男女]主|模特)(?:加|放|添)(?:入|到|进|在)`)
	noAddition = regexp.MustCompile(`(?:别|不|不要|不用|不需要|不能|禁止|无需|没有)(?:再|另外|给我|继续|额外|新)*$`)
	actorSwap  = regexp.MustCompile(`(?:替换|更换|换掉|换成|换为|取代|换脸|换人|换个口播人)`)
)

// AddedRole ignores words inside the script and mixed requests that really
// ask for a replacement as well.
func AddedRole(q string) string {
	if !containsAny(q, "加", "增", "添", "安排", "放") {
		return ""
	}
	role := ""
	for _, clause := range clauses(scopeDirections(q)) {
		s := Compact(clause)
		if (actorSwap.MatchString(s) || AgentFaceIntent(s, true)) && !negativeSwap.MatchString(s) {
			return ""
		}
		if at := addedRole.FindStringSubmatchIndex(s); at != nil && !noAddition.MatchString(s[:at[0]]) {
			role = s[at[2]:at[3]]
			if role == "人" || role == "个人" {
				role = "人物"
			}
		} else if addPicture.MatchString(s) && !containsAny(s, "不要", "别把", "不用") {
			role = "人物"
		}
	}
	return role
}

func (m AgentMemory) ActorGuide(in JobInput) string {
	if AddedRole(in.Prompt) == "" {
		return ""
	}
	note := "这次要在画面中增加出镜人物，保留其他人。把新人物和照片写进场景，不用换人指令、faceReplacement 或 editVideo。"
	if m.WithoutVideo {
		note += "只用上一版文字分镜，不重新引用旧视频。"
	}
	return note
}

// AddToScene corrects an invented swap before the normal picture and voice
// checks. If the model discarded an existing storyboard, keep that storyboard
// as the scene for the new person. Don't guess between several portraits.
func (m AgentMemory) AddToScene(reply, q string, previous func() string) string {
	role := AddedRole(q)
	if role == "" || AgentTextOnly(q) || !strings.Contains(reply, "```") {
		return reply
	}
	p, info, b := lastFilmPlan(reply)
	if b == nil || p.Prompt == "" || p.Kind == "image" || p.Kind == "图片" || readPart(info.Part) > 0 {
		return reply
	}
	swap := len(p.FaceReplacement) > 0 || p.swapsSomeone() || containsFaceDirective(p.Prompt)
	w := m.Active()
	keep := w.Kind == "video" && w.Edit == "" && w.Part == 0 && len(m.Videos) == 0 && len(videoMentions(q)) == 0 && !containsAny(q, "原片", "原视频", "上传的视频")
	lost := keep && (m.WithoutVideo || len(videoMentions(w.Prompt)) == 0) && len(videoMentions(p.Prompt+p.EditVideo+shotText(p))) > 0
	if !swap && !lost {
		return reply
	}
	if len(m.lastCast()) > 0 {
		return "要新增人物还是把原来的角色换掉？请说明新增人物用哪张照片，原有角色先保留。"
	}
	photos := slices.Compact(pictureRefs(canonicalFiles(q)))
	if len(photos) == 0 {
		photos = m.Pictures
	}
	if len(photos) == 0 && !m.WithoutImage {
		var cast faceReplacement
		if json.Unmarshal(p.FaceReplacement, &cast) == nil && len(cast.Faces) == 1 {
			photos = pictureRefs(canonicalFiles(cast.Faces[0].Image))
		}
	}
	const who = "要新增的人物用哪张照片？原来的角色会保留。"
	if len(photos) > 1 {
		return who
	}
	var image string
	if len(photos) == 1 {
		image = "，长相和穿着参考@" + photos[0]
	}
	src := reply
	if keep && (lost || len(p.Shots) == 0 || p.swapsSomeone() || containsFaceDirective(p.Prompt)) {
		src = previous()
		p, _, b = lastFilmPlan(src)
		if b == nil || p.Prompt == "" || len(p.FaceReplacement) > 0 || p.EditVideo != "" {
			return "这版误写成了换人。请说明新增的人物在哪个场景出镜，原人物会保留。"
		}
	}
	fields := map[string]json.RawMessage{}
	if json.Unmarshal([]byte(src[b[4]:b[5]]), &fields) != nil {
		return who
	}
	original := videoMentions(p.EditVideo)
	if len(original) == 0 {
		original = videoMentions(p.Prompt)
	}
	if src == reply && (p.swapsSomeone() || containsFaceDirective(p.Prompt) || len(p.FaceReplacement) > 0 && actorSwap.MatchString(unspoken(p.Prompt))) {
		if len(p.Shots) == 0 && (len(original) != 1 || m.WithoutVideo || len(photos) != 1 || len(m.Videos) > 1 || len(m.Videos) == 1 && m.Videos[0] != original[0]) {
			return "这版误写成了换人。请说明新增人物在哪个场景出镜，原人物会保留。"
		}
		var scenes []string
		for _, s := range p.Shots {
			if s.Scene == "" || actorSwap.MatchString(unspoken(s.Scene)) {
				return who
			}
			scenes = append(scenes, s.Scene)
		}
		p.Prompt = strings.Join(scenes, "\n")
	}
	for _, k := range []string{"faceReplacement", "editVideo", "editPrompt", "editMode", "editNotes", "prefer", "recast", "videoMode"} {
		delete(fields, k)
	}
	if len(original) == 1 && !m.WithoutVideo && !lost && len(videoMentions(p.Prompt)) == 0 {
		p.Prompt = "参考@" + original[0] + "的场景和镜头。\n" + p.Prompt
	}
	instruction := "在场景中新增" + role + image + "，原有角色全部保留。"
	if strings.Contains(role, "口播") && !containsAny(q, "保留旁白", "旁白不变", "不说话", "不开口", "画外音不变") {
		instruction += "口播人出镜说话，口型同步，原有旁白由口播人说出，不重复配音。"
		p.Prompt = hostWords(p.Prompt)
		var shots []map[string]json.RawMessage
		if json.Unmarshal(fields["shots"], &shots) == nil && len(shots) > 0 {
			for i, s := range shots {
				if s == nil {
					continue
				}
				s["scene"] = Data(hostWords(p.Shots[i].Scene))
				if p.Shots[i].Line != "" && (len(p.Shots[i].OnCamera) == 0 || offScreen.MatchString(string(p.Shots[i].OnCamera))) {
					s["onCamera"] = Data(role)
				}
			}
			fields["shots"] = Data(shots)
		}
	}
	fields["prompt"] = Data(instruction + "\n" + p.Prompt)
	return "已在原场景中增加" + role + "，保留原有角色。\n\n```plan\n" + planText(fields) + "\n```"
}

var hostCue = regexp.MustCompile(`只出声音不出镜|不出镜、不对口型|[男女]声画外音|画外[男女]声旁白(?:低缓响起)?|(?:画外音?|[男女]声)?旁白|画外音`)

func hostWords(text string) string {
	prefix := ""
	if strings.HasPrefix(text, noSubtitlePrefix) {
		prefix = noSubtitlePrefix
		text = strings.TrimPrefix(text, prefix)
	}
	return prefix + outsideQuotes(text, func(s string) string {
		return hostCue.ReplaceAllStringFunc(s, func(x string) string {
			switch x {
			case "只出声音不出镜", "不出镜、不对口型":
				return "出镜说话，口型同步"
			case "男声画外音", "女声画外音":
				return "现场人声"
			}
			return "现场口播"
		})
	})
}
