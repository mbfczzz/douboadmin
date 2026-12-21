package core

import (
	"fmt"
	"regexp"
	"strings"
)

// Compare only explicit lists. A mention of several people in a scene
// doesn't say who is being replaced, or in which order to use the files.
const castSeparator = `(?:以及|和|与|及|、|/|&|\+)`
const castActor = `(?:` + dialogueRole + `|店员|顾客|服务员|老板|路人|配角|演员|模特|父亲|母亲|爸爸|妈妈|儿子|女儿|角色[一二三四五六七八九A-Za-z0-9]+)`
const castNumber = `(?:[两二三四五六七八九十]|[2-9]|[1-9][0-9]+)`
const castUnit = `[个名位]?(?:人|人物|角色|演员|主角|女生|男生|模特)`
const castSource = `(?:(?:@视频[0-9]+|原视频|原片|视频)(?:中|里)的?)?`

var (
	castSplit      = regexp.MustCompile(castSeparator)
	castActorName  = regexp.MustCompile("^" + castActor + "$")
	groupPortrait  = regexp.MustCompile(`^(?:男女主(?:角|演)?|所有人|全部人物|全体演员|` + castNumber + `(?:[个名位]|` + castUnit + `)|` + castActor + `(?:` + castSeparator + castActor + `)+)$`)
	castCount      = regexp.MustCompile(`^(?:请|帮我|这次|把|将)*` + castSource + `(?:这|那)?(` + castNumber + `)` + castUnit + `(?:全都|全部|都|一起)?(?:替换|换掉|换人|换)(?:掉|一下|了)?$`)
	castIntro      = regexp.MustCompile(`^(?:请|帮我|我|这次|本次|全片|复刻原片：)*(?:(只|仅)?(?:需要|要|想)?(?:替换|更换|换掉?|把|将))?` + castSource)
	castImages     = regexp.MustCompile(`^@图片[0-9]+(?:` + castSeparator + `@图片[0-9]+)*(?:(?:中|里)?的人物)?$`)
	castForward    = regexp.MustCompile(`^(.+?)分别(?:替换为|替换成|换成|换为|用|使用|对应|参考)(.+)$`)
	castReverse    = regexp.MustCompile(`^(?:用|使用|拿)(.+?)分别(?:替换|换掉)` + castSource + `(.+)$`)
	directPortrait = regexp.MustCompile(`^(.+?)(?:也)?(?:替换为|替换成|换成|换为|用|使用)(@图片[0-9]+)(?:中的人物)?$`)
	castKeep       = regexp.MustCompile(`^(?:(?:只|仅)?保留(.+)|(.+?)(?:都)?(?:不换|不替换|不换脸|保持原样|保持不变))$`)
)

func orderedPortraits(text string) (string, []string) {
	var names, files string
	if m := castForward.FindStringSubmatch(text); m != nil {
		names, files = m[1], m[2]
	} else if m := castReverse.FindStringSubmatch(text); m != nil {
		names, files = m[2], m[1]
	}
	if !castImages.MatchString(files) {
		return "", nil
	}
	return names, pictureRefs(files)
}

// The order of faces is not significant. Only “分别” establishes positional
// correspondence between the names and pictures in the user's own lists.
func checkPortraitLists(question string, faces []faceReference) string {
	if !castSplit.MatchString(question) && !strings.Contains(question, "换") {
		return ""
	}
	selected := make(map[string]string, len(faces))
	for _, face := range faces {
		name := leadRole.Replace(portraitRole(strings.Join(strings.Fields(face.Role), "")))
		selected[name] = strings.TrimPrefix(strings.TrimSpace(face.Image), "@")
	}
	for _, clause := range splitOutsideQuotes(question, subjectSeparators) {
		text := leadRole.Replace(strings.Join(strings.Fields(clause), ""))
		if m := castCount.FindStringSubmatch(text); m != nil {
			n := strings.ReplaceAll(m[1], "两", "二")
			if want := max(materialNumber(n, ""), materialNumber("", n)); want != len(faces) {
				return fmt.Sprintf("你要求替换%d人，当前选中了%d个角色，请逐一核对人物和照片。", want, len(faces))
			}
		}
		if !castSplit.MatchString(text) || startsWithAny(text, "不", "别", "禁止") {
			continue
		}
		prefix := castIntro.FindStringSubmatch(text)
		only := prefix[1] != ""
		text = text[len(prefix[0]):]
		var images []string
		var keep bool
		if m := castKeep.FindStringSubmatch(text); m != nil {
			keep, text = true, m[1]+m[2]
		} else if roles, files := orderedPortraits(text); files != nil {
			text, images = roles, files
		} else if !only {
			continue
		}
		names := castSplit.Split(text, -1)
		if len(names) < 2 {
			continue
		}
		actors := true
		for i, name := range names {
			names[i] = portraitRole(name)
			if selected[names[i]] == "" && !castActorName.MatchString(names[i]) {
				actors = false
			}
		}
		if !actors {
			continue
		}
		if only && !keep && len(names) != len(faces) {
			return "你指定只替换「" + strings.Join(names, "、") + "」，请核对选中的人物。"
		}
		if images != nil && len(names) != len(images) {
			return fmt.Sprintf("你指定了%d个角色和%d张人物图，请为每个角色分别指定一张图。", len(names), len(images))
		}
		seen := map[string]bool{}
		for i, role := range names {
			if seen[role] {
				return "「" + role + "」重复出现，请用不同称呼区分每个角色。"
			}
			seen[role] = true
			file, found := selected[role]
			switch {
			case keep && found:
				return "你要求保留「" + role + "」，请从替换名单中移除该角色。"
			case !keep && !found:
				return "替换名单中缺少「" + role + "」，请确认这个角色对应的人物图。"
			case images != nil && images[i] != file:
				return "按你指定的顺序，「" + role + "」应使用@" + images[i] + "，请核对人物图。"
			}
		}
	}
	return ""
}
