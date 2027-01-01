package core

import (
	"regexp"
	"slices"
	"strconv"
	"strings"
)

func filmTurnLabels(j Job, names map[string]string) Job {
	if j.Input.Kind == "chat" && len(j.Input.Assets) > 0 && strings.Contains(j.Input.Prompt, "张") {
		j.Input.Prompt, _ = numberedTurnPhotos(j.Input.Prompt, TurnFiles(j.Input, names, "图片"))
	}
	return j
}

// “第二张” is local to a new batch. Resolve it while the attachment IDs
// are still available. Never interpret “第二张桌子” or a spoken ordinal.
func numberedTurnPhotos(q string, pictures []string) (string, string) {
	if !strings.Contains(q, "张") {
		return q, ""
	}
	var missing string
	text := outsideQuotes(q, func(s string) string {
		return rename(byPlace, s, func(g []string, before, after string) string {
			if g[3] == "" && !nameEnds.MatchString(after) && !startsWithAny(after, "，", ",", "。", "；", "参考", "对应", "女主", "男主", "分别") {
				return ""
			}
			n := materialNumber(g[1], g[2])
			if n < 1 {
				return ""
			}
			if n > MaxAgentAssets || len(pictures) > 0 && n > len(pictures) {
				left := memoryClause.Split(before, -1)
				right := memoryClause.Split(after, 2)
				if missing == "" && !declinesAssignment(left[len(left)-1]+right[0]) {
					missing = "第" + strconv.Itoa(n) + "张图片"
				}
				return "未提供的图片"
			}
			if len(pictures) == 0 {
				return "@图片" + strconv.Itoa(n)
			}
			return "@" + pictures[n-1]
		})
	})
	return text, missing
}

var (
	assignsBoth = regexp.MustCompile(`^(?:请|把|将|用)*(.*?)分别(?:用作|是|为|用|使用|参考|对应|换成|改成|给|作为)(.+)$`)
	pairFirst   = regexp.MustCompile(`^(?:请|把|将)*分别(?:用|使用|让|把)(` + castFiles + `)(?:当|做|作为|用作|对应|给)(.+)$`)
	actorBeside = regexp.MustCompile(`^(` + castFiles + `)(` + photoRole + `)$`)
	fileBeside  = regexp.MustCompile(`^(` + photoRole + `)(` + castFiles + `)$`)
)

func (f *Film) pairedPhotos(line string) (rolePhotos, bool) {
	g := pairFirst.FindStringSubmatch(line)
	if g == nil {
		g = assignsBoth.FindStringSubmatch(line)
	}
	if g == nil {
		return nil, false
	}
	actors, group := g[1], g[2]
	if strings.HasPrefix(actors, "@图片") {
		actors, group = group, actors
	}
	refs := pictureRefs(group)
	labels := castSplit.Split(actors, -1)
	switch actors {
	case "男女主", "男主女主", "男女主角":
		labels = []string{"男主", "女主"}
	case "女男主", "女主男主", "女男主角":
		labels = []string{"女主", "男主"}
	}
	if len(labels) < 2 || len(refs) == 0 || strings.Contains(actors, "@") || !photoGroup.MatchString(group) {
		return nil, false
	}
	out := rolePhotos{}
	for i, word := range labels {
		name := f.actorFor(word)
		if name == "" {
			return nil, false
		}
		if i >= len(refs) || out[name] != nil {
			return nil, true
		}
		out[name] = []string{refs[i]}
	}
	if len(refs) != len(labels) {
		return nil, true
	}
	return out, true
}

var photoGroup = regexp.MustCompile(`^` + castFiles + `$`)

func declinesAssignment(line string) bool {
	line = strings.ReplaceAll(line, "分别", "")
	return containsAny(line, "不要", "不用", "不是", "不再", "别把", "别用", "不许", "不能", "不做", "不换", "不改", "不得", "取消", "除外", "删掉", "去掉", "？", "?")
}

func (f *Film) directPhotos(q string) (rolePhotos, bool) {
	if f == nil || len(f.Cast) == 0 || !containsAny(q, "图", "张", "照片", "相片") {
		return nil, false
	}
	changes := rolePhotos{}
	for _, line := range roleClauses(q) {
		if line == "" || declinesAssignment(line) {
			continue
		}
		if paired, ok := f.pairedPhotos(line); ok {
			if paired == nil {
				return nil, true
			}
			for key, refs := range paired {
				if old := changes[key]; len(old) > 0 && !slices.Equal(old, refs) {
					return nil, true
				}
				changes[key] = refs
			}
			continue
		}
		who, group := roleAssignment(line)
		if who == "" {
			continue
		}
		if containsAny(who, "衣", "服装", "背景", "首帧", "尾帧", "场景", "发型", "动作", "姿势", "道具", "的") {
			continue
		}
		name := f.actorFor(who)
		if name == "" {
			continue
		}
		refs := pictureRefs(group)
		if old := changes[name]; len(old) > 0 && !slices.Equal(old, refs) {
			return nil, true
		}
		changes[name] = refs
	}
	return changes, false
}

func (r rolePhotos) unavailable(s *FilmStep, have map[string]bool) string {
	var first string
	for _, pics := range r {
		for _, pic := range pics {
			if (first == "" || pic < first) && (!have[pic] || slices.Contains(s.Tails, pic) || pic == s.Frame) {
				first = pic
			}
		}
	}
	return first
}
