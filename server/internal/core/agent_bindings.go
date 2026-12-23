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

var (
	namedCommand = regexp.MustCompile(`(?:用|参考|采用|沿用|编辑|保留|剪辑|换成|换为|改为|引用|复刻|按照|根据)$`)
	// “分别用” introduces an ordered list, while “别用” excludes a file.
	omitNamed = regexp.MustCompile(`(?:(?:不|(?:^|[^分])别|无需|不要|不用)(?:再)?(?:用|采用|使用|参考|保留|带|引用|加|(?:替?换|改)[成为])?|去掉|移除|删除|取消)$`)
	// orElse proposes a file ("要不用图片2").
	orElse     = regexp.MustCompile(`(?:^|[^只主需重])要不(?:然|就|还是)*(?:采?用|使用|参考|(?:替?换|改)[成为])$`)
	imageUse   = regexp.MustCompile(`(?:^|请|帮我|[，。；,：\s])(?:用|参考|使用|根据|按照|沿用)(?:我上传的|上传的)?(?:这张图|这张照片|这只猫|这张人像|这张脸|这张相片|这张参考图|这张商品图)`)
	joinedFile = regexp.MustCompile(`^(?:和|与|及|以及|、|\+|配|或|或者)$`)
)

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
		part = Compact(part)
		var last, group int
		var omit, required bool
		for _, ix := range explicitFile.FindAllStringSubmatchIndex(part, -1) {
			kind := part[ix[2]:ix[3]]
			name := kind + part[ix[4]:ix[5]]
			before, after := part[:ix[0]], part[ix[1]:]
			if last == 0 || !joinedFile.MatchString(part[last:ix[0]]) {
				group = len(refs)
				omit = omitNamed.MatchString(before) && !orElse.MatchString(before)
				required = namedCommand.MatchString(before)
			}
			last = ix[1]
			replaced := startsWithAny(after, "换成@", "换为@", "改成@", "替换为@", "替换成@")
			analysis := analysisOnly(after)
			inside := startsWithAny(after, "中", "的", "里", "上", "内", "字幕", "水印", "声音", "原声", "背景")
			post := afterExclusion.MatchString(after)
			if post || analysis {
				for k := group; k < len(refs); k++ {
					refs[k].exclude, refs[k].require = true, false
				}
			}
			excluded := analysis || post || omit && !inside || replaced && kind == "视频" && strings.Contains(after, "@视频")
			needed := !excluded && !omit && !replaced && (required || startsWithAny(after, "作", "用作", "当作", "做", "是"))
			refs = append(refs, sourceRequest{name, kind, excluded, needed})
		}
	}
	for i, ref := range refs { // "女主不用图片2，男主用图片2"
		used := slices.ContainsFunc(refs, func(r sourceRequest) bool { return r.name == ref.name && !r.exclude })
		refs[i].exclude = ref.exclude && !(used && ref.kind == "图片")
	}
	return refs
}

// pictureChoice is the pictures a request leaves out ("不要图片2了"), or the only
// ones it uses ("只用图片1").
type pictureChoice struct{ off, only []string }

var onlyPictures = regexp.MustCompile(`^(?:请|这次|本次|现在|改[成为]|就|还是|我?要)*(?:只|仅|光)(?:使用|用|要|参考|保留|留)@图片[0-9]+(?:(?:和|与|跟|及|、)@图片[0-9]+)*(?:就?[行好]|就?可以|即可|[了吧啊])*$`)

func choosesPictures(request string) (c pictureChoice) {
	var used []string
	request = currentAssignments(request)
	for _, ref := range sourceRequests(request) {
		if ref.kind == "图片" && ref.exclude {
			c.off = append(c.off, ref.name)
		} else if ref.kind == "图片" {
			used = append(used, ref.name)
		}
	}
	if slices.ContainsFunc(clauses(request), func(line string) bool { return onlyPictures.MatchString(Compact(line)) }) {
		c.only = used
	}
	return c
}

func (c pictureChoice) leavesOut(picture string) bool {
	picture = strings.TrimPrefix(picture, "@")
	return slices.Contains(c.off, picture) || len(c.only) > 0 && !slices.Contains(c.only, picture)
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
	if issue := incompatibleRoles(p.Prompt); issue != "" {
		return issue
	}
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
	q := currentAssignments(question)
	if current != "" && imageUse.MatchString(q) && !slices.Contains(used, current) {
		return "你选了" + current + "，但生成提示词里没有引用它。请让我补上后再生成。"
	}
	if !strings.ContainsAny(q, "@＠") {
		return ""
	}
	all := planSources(p)
	q = resolveChoices(q, used)
	excluded := map[string]bool{}
	for _, ref := range sourceRequests(q) {
		excluded[ref.name] = ref.exclude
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
	expected, actual := MaterialRoles(q), MaterialRoles(p.Prompt)
	for _, role := range slices.Sorted(maps.Keys(expected)) {
		refs := expected[role]
		if len(refs) != 1 || excluded[refs[0]] || (p.Kind == "image" || p.Kind == "图片") && !strings.HasPrefix(refs[0], "图片") {
			delete(expected, role)
			continue
		}
		if !slices.Contains(used, refs[0]) {
			return "你指定" + role + "使用@" + refs[0] + "，但方案正文缺少这份素材。请确认是否沿用。"
		}
		if len(actual[role]) == 0 {
			if other := otherUse(actual, role, refs[0]); other != "" {
				return "你指定@" + refs[0] + "用于" + role + "，方案里却用于" + other + "。请确认这份素材的用途。"
			}
		}
	}
	return roleConflict(expected, actual)
}

func changedRoles(previous, next string) string {
	return roleConflict(MaterialRoles(previous), MaterialRoles(next))
}

func roleConflict(expected, actual map[string][]string) string {
	for _, role := range slices.Sorted(maps.Keys(expected)) {
		files, targets := expected[role], actual[role]
		if len(files) != 1 {
			continue
		}
		for _, target := range targets {
			if target != files[0] {
				return role + "应使用" + files[0] + "，这里却引用了" + target + "。请确认" + role + "应使用哪份素材。"
			}
		}
	}
	return ""
}
