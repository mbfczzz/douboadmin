package core

import (
	"regexp"
	"slices"
	"strings"
	"unicode"
)

const videoPerson = `(?:女主角?|男主角?|女生|男生|主人公|主角|人物|出镜人|演员|模特|角色|(?:里|中|内)(?:面)?的?人)`

var (
	wholeFromPicture = regexp.MustCompile(`(?:整个人(?:物)?|整个角色|全身)(?:都|全部|完全|必须)*(?:按|按照|根据|跟随|参考|以|换成|替换为|替换成)(?:我上传的|上传的|这张|对应的|参考)*[@＠]?(?:图片|图像|照片|图[0-9一二三])`)
	personAsObject   = regexp.MustCompile(`(?:更换|替换|换)掉?(?:一个|一位|两个|两位)?(?:原视频|[@＠]?视频[0-9０-９]*|原片)?(?:里|中|里面|中的|里的)?(?:的)?(?:原来|原本|原)?(?:的)?(?:` + videoPerson + `|个人)`)
	personAsSubject  = regexp.MustCompile(videoPerson + `(?:主体)?(?:全都|全部|都|也|直接)?(?:替换成|替换为|换成|换为|改成|换掉|替换一下)`)
	// copiedWhole is an original copied without a change, castFrom the user's own people in it
	// ("把视频1的内容原样做过来，男角色用图片1").
	copiedWhole = regexp.MustCompile(`原样|一模一样|一比一|原封不动|不[做作]任何(?:修改|改动|变动)|不(?:改动?|修改|变动)任何`)
	castFrom    = regexp.MustCompile(`(?:[男女](?:主角?|主?人公|角色?|人|士|生|方|孩|演员)|主角|人物|角色|主人公|主播|模特)[^` + clauseEnd + `]{0,6}?(?:用|是|为|采用|改用|选用)(?:成|的是?)?(?:[@＠]?图片?\s*[0-9一二三四五六七八九]|(?:我|这)?(?:的|上传的|发的)?照片|这张)`)
	// faceInVideo is the face alone, in either order: 换视频中的脸, 视频里的人脸换一下.
	faceInVideo = regexp.MustCompile(`(?:更换|替换|换)(?:掉|一下|下)?(?:[^，。；]{0,8}(?:视频|原片|片子)[0-9０-９]*(?:里面|里|中|内|上)?(?:的)?(?:` + videoPerson + `|人)?的?)(?:人脸|脸部?|面部)(?:$|[^色型上蛋])|(?:视频|原片|片子)[0-9０-９]*(?:里面|里|中|内|上)?(?:的)?(?:` + videoPerson + `|人)?的?(?:人脸|脸部?|面部)(?:全都|全部|都|也|给我|给)?(?:替换|更换|换)(?:$|[^不得没])|(?:视频|原片|片子)[0-9０-９]*(?:里面|里|中|内|上)?(?:的)?(?:` + videoPerson + `|人)?(?:也|都)?换(?:一?[个张]|一下|下|掉)?脸(?:$|[^的模视])`)
)

// AgentFaceIntent recognizes clear first requests for a new person. It also
// covers short requests that leave the source video implicit in the project.
func AgentFaceIntent(question string, hasVideo bool) bool {
	video := hasVideo || containsAny(question, "复刻", "同款", "照着拍", "视频", "原片", "原镜头", "这段片")
	if video && copiedWhole.MatchString(question) && castFrom.MatchString(question) && !declinesRemake(question) {
		return true
	}
	for _, clause := range strings.FieldsFunc(question, func(r rune) bool {
		return strings.ContainsRune("，,。；;！!？?\n", r)
	}) {
		clause = strings.Map(func(r rune) rune {
			if unicode.IsSpace(r) {
				return -1
			}
			return r
		}, clause)
		if keepIdentity.MatchString(clause) || containsAny(clause, "不要把", "别把", "不用把", "不要替换", "不用替换", "不替换", "别替换", "不要换脸", "不用换脸", "别换脸", "不换脸", "保留原脸", "不换人", "不要换人", "不用换人", "别换人", "保留原人物", "人物不变", "只换装", "只换衣服", "仅换服装") {
			continue
		}
		if containsAny(clause, "帮我换脸", "帮我把脸换成", "请把脸换成", "帮我替换人脸") {
			return true
		}
		if !video {
			continue
		}
		if containsAny(clause, "换脸换装", "换脸换衣", "换脸并换装", "换装换脸") || personAsSubject.MatchString(clause) || (faceInVideo.MatchString(clause) || wholeFromPicture.MatchString(clause)) && !containsAny(clause, "不要", "不用", "别", "不需要", "无需", "不让") {
			return true
		}
		for _, hit := range personAsObject.FindAllStringIndex(clause, -1) {
			tail := strings.TrimPrefix(strings.TrimPrefix(clause[hit[1]:], "身上"), "的")
			if !startsWithAny(tail, "衣服", "服装", "穿搭", "外套", "上衣", "裤子", "裙子", "鞋子", "配饰", "背景", "造型", "发型", "妆容", "妆造", "声音", "动作", "表情", "台词", "站位", "姿势") {
				return true
			}
		}
	}
	return false
}

func containsAny(text string, terms ...string) bool {
	for _, term := range terms {
		if strings.Contains(text, term) {
			return true
		}
	}
	return false
}

func startsWithAny(text string, terms ...string) bool {
	for _, term := range terms {
		if strings.HasPrefix(text, term) {
			return true
		}
	}
	return false
}

// An explicit request to keep the original person must take precedence
// over a stale faceReplacement field. Check named exclusions against the
// actual cast so that “男主不换脸” doesn't block changing the woman.
const identityRole = `(?:女主角?|男主角?|该角色)`

var keepIdentity = regexp.MustCompile(`^(?:这次|请|本次|视频中|原片中)*(?:` +
	`(?:只|仅)(?:替换|换|改|修改)(?:` + identityRole + `的?)?(?:装|衣服|服装|穿搭|外套|产品|商品|背景)|` +
	`(?:不要|不用|别|不|禁止)(?:换|替换|更换|改|修改)(?:` + identityRole + `的?)?(?:脸|人脸|五官|面部|人|人物|该角色)|` +
	`保留原(?:片|视频)?的?(?:脸|人物)|保留(?:原片的?|原来的?)?` + identityRole + `|` +
	`(?:` + identityRole + `|人物)(?:(?:不|别|不要|不用)(?:换|替换|更换|换脸)|保持原样|保持不变|不变))$`)

const subjectSeparators = "，,。；;！？!?\n"

func keepOriginalPerson(directions, target string) bool {
	target = leadRole.Replace(strings.Trim(target, "【】 "))
	for _, part := range splitOutsideQuotes(directions, subjectSeparators) {
		part = leadRole.Replace(Compact(part))
		if target != "" && target != "主体" {
			part = strings.ReplaceAll(part, target+"主体", target)
		}
		if target != "" && castSplit.MatchString(part) && !containsAny(part, "的衣", "服装", "发型", "声音", "动作", "台词") {
			if names, _ := keptActors(part); slices.Contains(names, target) {
				return true
			}
		}
		if target != "" && strings.Contains(part, target) && keepIdentity.MatchString(strings.Replace(part, target, "该角色", 1)) {
			return true
		}
		if keepIdentity.MatchString(part) {
			role := reviewRole.FindString(part)
			if role == "" || target == "" || strings.Contains(target, role) {
				return true
			}
		}
	}
	return false
}

// A negative instruction about a second actor cannot cancel a positive
// identity request in a different clause.
func requestsIdentityChange(directions string) bool {
	for _, part := range splitOutsideQuotes(directions, subjectSeparators) {
		if faceOnlyRequest(part) && !faceMissFeedback.MatchString(part) && !keepOriginalPerson(part, "") {
			return true
		}
	}
	return false
}
