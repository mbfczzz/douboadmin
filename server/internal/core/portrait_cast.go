package core

import (
	"fmt"
	"regexp"
	"strings"
)

// Compare only explicit lists. A mention of several people in a scene
// doesn't say who is being replaced, or in which order to use the files.
const castSeparator = `(?:以及|和|与|及|、|/|&|\+)`
const castActor = `(?:[男女]?(?:主持人|店员|顾客|服务员|老板娘?|配角|演员|模特儿?)|[男女]主(?:播|人公)|` + dialogueRole + `|路人|父亲|母亲|爸爸|妈妈|儿子|女儿|[男女]?角色(?:[A-Z]+|[一二三四五六七八九A-Za-z0-9]+))`

// fullName is all of a name for one of the cast ("女店员", "穿红裙的女生").
const fullName = `(?:(?:身?[穿戴]着?)?(?:` + paint + `)?` + namedByLook + `|` + castActor + `)`
const castNumber = `(?:[两二三四五六七八九十]|[2-9]|[1-9][0-9]+)`
const castUnit = `[个名位]?(?:人|人物|角色|演员|主角|女生|男生|模特)`
const castSource = `(?:(?:@视频[0-9]+|原视频|原片|视频)(?:中|里)的?)?`

var (
	castSplit      = regexp.MustCompile(castSeparator)
	castActorName  = regexp.MustCompile("^" + castActor + "$")
	anyActor       = regexp.MustCompile(castActor)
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
	text = respectively(text)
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

// The order of faces is not significant. “分别”, said or meant (see respectively),
// establishes positional correspondence between the names and pictures in the
// user's own lists.
func checkPortraitLists(question string, faces []faceReference) string {
	if !castSplit.MatchString(question) && !strings.Contains(question, "换") {
		return ""
	}
	selected := make(map[string]string, len(faces))
	for _, face := range faces {
		name := leadRole.Replace(portraitRole(Compact(face.Role)))
		selected[name] = strings.TrimPrefix(strings.TrimSpace(face.Image), "@")
	}
	for _, clause := range splitOutsideQuotes(question, subjectSeparators) {
		text := leadRole.Replace(Compact(clause))
		if m := castCount.FindStringSubmatch(text); m != nil {
			n := strings.ReplaceAll(m[1], "两", "二")
			if want := max(materialNumber(n, ""), materialNumber("", n)); want != len(faces) {
				return fmt.Sprintf("你说换%d个人，现在是%d个，对不上。每个人各用哪张照片？", want, len(faces))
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
			return "你说只换「" + strings.Join(names, "、") + "」，现在换的人却对不上。"
		}
		if images != nil && len(names) != len(images) {
			return fmt.Sprintf("你说了%d个人、%d张照片，对不上。每个人各用哪张照片？", len(names), len(images))
		}
		seen := map[string]bool{}
		for i, role := range names {
			if seen[role] {
				return "「" + role + "」说了两遍。换个不一样的叫法，我好分清是谁。"
			}
			seen[role] = true
			file, found := selected[role]
			switch {
			case keep && found:
				return swapOrStay(role).Error()
			case !keep && !found:
				return "还差「" + role + "」的照片。用哪一张？"
			case images != nil && images[i] != file:
				return "按你说的顺序，「" + role + "」该用@" + images[i] + "，现在用的却不是。"
			}
		}
	}
	return ""
}

var (
	calledSo = regexp.MustCompile(fullName)
	oneName  = strings.NewReplacer("女主角", "女主", "男主角", "男主", "女主播", "女主", "男主播", "男主", "主人公", "主", "模特儿", "模特")
	// longNames begin as another name does, and are somebody else's.
	longNames = strings.NewReplacer("女主持人", "…", "男主持人", "…", "老板娘", "…")
	// photoPerson is who a photo shows ("图片1里的女生"), not one of the cast.
	photoPerson = regexp.MustCompile(`(图片?\s*[0-9]+)[中里上面的这那个位]+` + fullName)
	photoOrCast = regexp.MustCompile(photoPerson.String() + `|` + fullName)
)

// sameActor: two names for someone, one of them shorter ("女模特", "模特").
func sameActor(a, b string) bool {
	a, b = oneName.Replace(a), oneName.Replace(b)
	return a != "" && b != "" && (strings.HasSuffix(a, b) || strings.HasSuffix(b, a))
}

// hasName: a text has this name for someone, not only in one of longNames.
func hasName(text, role string) bool {
	return strings.Contains(text, role) && (longNames.Replace(role) != role || strings.Contains(longNames.Replace(text), role))
}

var (
	herName = regexp.MustCompile(`妈|娘|姐|妹|姑|嫂|婶|姨|婆|奶奶|母|太太|夫人|妻|媳妇|美女|公主|[皇王]后`)
	hisName = regexp.MustCompile(`爸|爹|哥|兄|[弟小表堂学师]弟|叔|舅|爷|[大阿老]伯|父亲|[外老公]公|先生|丈夫|儿子|新郎|小伙|王子|皇帝`)
)

func isHer(name string) bool {
	return strings.Contains(name, "女") || !strings.Contains(name, "男") && herName.MatchString(name)
}

func isHim(name string) bool {
	return strings.Contains(name, "男") || !strings.Contains(name, "女") && !herName.MatchString(name) && hisName.MatchString(name)
}

func otherSex(role, name string) bool {
	return isHer(role) && isHim(name) || isHim(role) && isHer(name)
}
