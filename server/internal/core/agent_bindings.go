package core

import (
	"maps"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// Normalize only explicit markers. Bare 图1 is common in titles and captions.
var explicitFile = regexp.MustCompile(`[@＠]+\s*(图片?|视频|音频)\s*([0-9０-９]+)`)

func canonicalFiles(text string) string {
	return explicitFile.ReplaceAllStringFunc(text, func(ref string) string {
		m := explicitFile.FindStringSubmatch(ref)
		kind := m[1]
		if kind == "图" {
			kind = "图片"
		}
		n := materialNumber(m[2], "")
		if n == 0 {
			return ref
		}
		return "@" + kind + strconv.Itoa(n)
	})
}

const roleName = `(女主角|男主角|男主|女主|主角|主体|背景|人物|商品|服装|配乐|音色|动作|运镜)`
const sourceName = `@((?:图片|视频|音频)[0-9]+)`

var (
	roleFirst    = regexp.MustCompile(roleName + `(?:用|使用|选用|来自|参考|采用|换成|改为|[:：])` + sourceName)
	fileFirst    = regexp.MustCompile(sourceName + `(?:用作|作为|作|当作|做|是)` + roleName)
	namedCommand = regexp.MustCompile(`(?:用|参考|采用|沿用|编辑|保留|剪辑|换成|换为|改为|引用|复刻|按照|根据)$`)
	omitNamed    = regexp.MustCompile(`(?:(?:不|别|无需|不要|不用)(?:再)?(?:用|采用|使用|参考|保留|带|引用|加)?|去掉|移除|删除|取消)$`)
	imageUse     = regexp.MustCompile(`(?:^|请|帮我|[，。；,：\s])(?:用|参考|使用|根据|按照|沿用)(?:我上传的|上传的)?(?:这张图|这张照片|这只猫|这张人像|这张脸|这张相片|这张参考图|这张商品图)`)
	joinedFile   = regexp.MustCompile(`^(?:和|与|及|以及|、|\+|配)$`)
)

func fileRoles(text string) map[string][]string {
	roles := map[string][]string{}
	for _, m := range roleFirst.FindAllStringSubmatch(text, -1) {
		roles[m[1]] = append(roles[m[1]], m[2])
	}
	for _, m := range fileFirst.FindAllStringSubmatch(text, -1) {
		roles[m[2]] = append(roles[m[2]], m[1])
	}
	return roles
}

// Keep exclusions and the source being replaced out of edit source selection.
type sourceRequest struct {
	name, kind       string
	exclude, require bool
}

func analysisOnly(after string) bool {
	return startsWithAny(after, "仅供分析", "只用于分析", "只供分析", "仅用于分析", "仅供理解", "只用于理解", "仅用于理解")
}

func sourceRequests(q string) []sourceRequest {
	if !strings.ContainsAny(q, "@＠") {
		return nil
	}
	var refs []sourceRequest
	for _, part := range memoryClause.Split(q, -1) {
		part = strings.Join(strings.Fields(part), "")
		var last int
		var omit, required bool
		for _, ix := range explicitFile.FindAllStringSubmatchIndex(part, -1) {
			kind := part[ix[2]:ix[3]]
			name := kind + part[ix[4]:ix[5]]
			before, after := part[:ix[0]], part[ix[1]:]
			if last == 0 || !joinedFile.MatchString(part[last:ix[0]]) {
				omit = omitNamed.MatchString(before)
				required = namedCommand.MatchString(before)
			}
			last = ix[1]
			replaced := startsWithAny(after, "换成@", "换为@", "改成@", "替换为@", "替换成@")
			analysis := analysisOnly(after)
			inside := startsWithAny(after, "中", "的", "里", "上", "内", "字幕", "水印", "声音", "原声", "背景")
			excluded := analysis || omit && !inside || replaced && kind == "视频" && strings.Contains(after, "@视频")
			needed := !excluded && !omit && !replaced && (required || startsWithAny(after, "作", "用作", "当作", "做", "是"))
			refs = append(refs, sourceRequest{name, kind, excluded, needed})
		}
	}
	return refs
}

func requestedVideos(question string) []string {
	q := canonicalFiles(instructions(question))
	videos := videoMentions(q)
	for _, ref := range sourceRequests(q) {
		if ref.exclude && ref.kind == "视频" {
			videos = slices.DeleteFunc(videos, func(name string) bool { return name == ref.name })
		}
	}
	return videos
}

// A thumbnail or a preview-only shot is not evidence of a final binding.
// Do not infer an assignment from the order of the uploads or from prose.
func checkBindings(question string, p facePlan, current string) string {
	// Compare explicit scene assignments only. The thumbnail can legitimately
	// show the background while the text describes a person in front of it.
	for _, shot := range p.Shots {
		if strings.ContainsAny(shot.Scene, "@＠") {
			if conflict := changedRoles(p.Prompt, shot.Scene); conflict != "" {
				return "分镜与正文不一致。" + conflict
			}
		}
	}
	used := appendMaterialNames(nil, p.Prompt, false)
	q := canonicalFiles(instructions(question))
	if current != "" && imageUse.MatchString(q) && !slices.Contains(used, current) {
		return "你选了" + current + "，但生成提示词里没有引用它。请让我补上后再生成。"
	}
	if !strings.ContainsAny(q, "@＠") {
		return ""
	}
	all := planSources(p)
	for _, ref := range sourceRequests(q) {
		if ref.exclude && slices.Contains(all, ref.name) {
			return "这版仍引用了你排除的" + ref.name + "，请让我移除后再出方案。"
		}
		if (p.Kind == "image" || p.Kind == "图片") && ref.kind != "图片" {
			continue
		}
		if ref.require && !slices.Contains(used, ref.name) {
			return "方案正文缺少你指定的" + ref.name + "，请让我补上引用后再生成。"
		}
	}
	return changedRoles(q, p.Prompt)
}

func changedRoles(previous, next string) string {
	expected := fileRoles(strings.Join(strings.Fields(previous), ""))
	actual := fileRoles(strings.Join(strings.Fields(next), ""))
	for _, role := range slices.Sorted(maps.Keys(expected)) {
		files, targets := slices.Compact(expected[role]), actual[role]
		if len(files) == 1 && len(targets) > 0 && !slices.Contains(targets, files[0]) {
			return role + "应使用" + files[0] + "，这里却引用了" + targets[0] + "。请让我修正后再生成。"
		}
	}
	return ""
}
