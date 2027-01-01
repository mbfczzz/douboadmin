package core

import (
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// The pictures of one part of a drama. A chat model may forget the picture
// the part starts from, copy the last part's, or name a person without the
// picture of them: what goes to generation is put right here.

const (
	filmJoinRow = "【衔接】"
	filmCastRow = "【人物】"
	filmRefs    = 9 // pictures a video model takes at most
)

var (
	joinRow    = regexp.MustCompile(`(?m)^[ \t]*【(?:衔接|首帧)】[ \t]*([^\n]*)\n?`)
	startsFrom = regexp.MustCompile(`(?:从|以|用)?@图片[0-9]+(?:这一帧)?(?:作为?|为|当作?|做)?(?:首帧|起始帧|第一帧)(?:里|中|开始|起)?[，,]?`)
	firstWords = regexp.MustCompile(`首帧|起始帧|第一帧`)
	jumpScene  = regexp.MustCompile(`第二天|次日|翌日|(?:几|两|三|数|多|[0-9]+)个?(?:小时|天|周|月|年)[后前]|与此同时|另一边|转场|切换到|切到|场景(?:切换|变为|换)|闪回|回忆(?:里|中|画面)`)
)

// castWith gives the cast the pictures drawn of them in this project, and
// takes back those that are only the end of some part. last: the drama before,
// when this is another one.
func (f *Film) castWith(s *FilmStep, have map[string]bool, told bool, last *Film) {
	for i := range f.Cast {
		r := &f.Cast[i]
		if !have[r.Image] || slices.Contains(s.Tails, r.Image) {
			r.Image = ""
		}
		if drawn := s.Portraits[r.Name]; have[drawn] && (r.Image == "" || !told && later(drawn, r.Image)) && (last == nil || last.samePerson(*r)) {
			r.Image = drawn
		}
	}
}

// later: one picture came to the project after another, as the user's own of
// someone may after the one drawn of them.
func later(picture, other string) bool {
	number := func(name string) int { return materialNumber(strings.TrimLeft(name, "@图片"), "") }
	return number(picture) > number(other)
}

// stale is the ends of other parts, which this one must not start from,
// unless the user names one now.
func (s *FilmStep) stale(q string) map[string]bool {
	stale, named := map[string]bool{}, pictureRefs(canonicalFiles(q))
	for _, tail := range s.Tails {
		stale[tail] = tail != s.Frame && !slices.Contains(named, tail)
	}
	return stale
}

func swapPictures(text string, wrong map[string]bool, to string) string {
	return mention.ReplaceAllStringFunc(text, func(token string) string {
		g := mention.FindStringSubmatch(token)
		if !wrong[g[2]+strconv.Itoa(materialNumber(g[3], g[5]))] || g[1] == "" && strings.TrimSpace(g[4]) != "" {
			return token
		}
		return g[1] + to + g[4] + g[6]
	})
}

// join puts the row that ties the part to the one before on top, with the
// right picture in it.
func (s *FilmStep) join(prompt, story string, unwanted ...string) string {
	how, rest := "", prompt
	if row := joinRow.FindStringSubmatch(prompt); row != nil {
		how, rest = strings.TrimSpace(row[1]), strings.TrimSpace(joinRow.ReplaceAllString(prompt, ""))
	}
	refs := pictureRefs(how)
	if s.Frame == "" {
		if slices.ContainsFunc(refs, func(name string) bool { return slices.Contains(s.Tails, name) }) {
			return rest // the end of a part it does not follow
		}
		return prompt
	}
	frame := "@" + s.Frame
	if len(unwanted) > 0 { // it shows what the user will not see
		return filmJoinRow + "人物的长相、发型、服装和所在场景沿用" + frame + "，图里的" + strings.Join(unwanted, "、") + "不带入：这一段重新开场，人物手里和身边都没有它。\n" + startsFrom.ReplaceAllString(rest, "")
	}
	switch {
	case slices.Contains(refs, s.Frame):
	case len(refs) > 0: // another picture, e.g. the lead's portrait
		how = swapPictures(how, map[string]bool{refs[0]: true}, s.Frame)
	case how != "":
		how = "以" + frame + "为首帧，" + how
	case slices.Contains(pictureRefs(rest), s.Frame):
		return firstFrame(prompt, s.Frame) // said in its own words
	case jumpScene.MatchString(openingLine(rest)) || jumpScene.MatchString(clipText(story, 30)):
		how = "人物的长相、发型和服装沿用" + frame + "，场景按下面描述。"
	default:
		how = "以" + frame + "为首帧，从画面中人物当前的姿势、位置、朝向和光线接着往下演，不重复上一段的动作和台词。"
	}
	return filmJoinRow + how + "\n" + firstFrame(rest, s.Frame)
}

// openingLine is how the picture begins, below the rows that hold for all of it.
func openingLine(prompt string) string {
	for _, line := range strings.Split(prompt, "\n") {
		if line = strings.TrimSpace(line); line != "" && !strings.HasPrefix(line, "【") {
			return clipText(line, 80)
		}
	}
	return ""
}

// firstFrame leaves a part one first frame: another picture called so in its
// text becomes the right one.
func firstFrame(prompt, frame string) string {
	wrong := map[string]bool{}
	for _, name := range MaterialRoles(prompt)["首帧"] {
		wrong[name] = name != frame
	}
	parts := strings.SplitAfter(prompt, "。")
	for i, part := range parts {
		if firstWords.MatchString(part) {
			parts[i] = swapPictures(part, wrong, frame)
		}
	}
	return strings.Join(parts, "")
}

// show refers to the picture of each cast member the prompt speaks of
// without it.
func (f *Film) show(prompt string) string {
	text, _ := f.showCast(prompt, nil)
	return text
}

var groupedPictures = regexp.MustCompile(castFiles)

// The single image stored on the cast card is only its primary view.
// If the model omitted a binding entirely, still send all chosen angles
// for an actor in this scene, in the user's order.
func (f *Film) showCast(prompt string, chosen rolePhotos) (string, string) {
	used := pictureRefs(prompt)
	slices.Sort(used)
	used = slices.Compact(used)
	visible := unquoted(prompt)
	groups := groupedPictures.FindAllString(visible, -1)
	var said []string
	for _, r := range f.Cast {
		if group := chosen[r.Name]; len(group) > 1 && strings.Contains(visible, r.Name) {
			refs := "@" + strings.Join(group, "、@")
			if !slices.ContainsFunc(groups, func(s string) bool { return slices.Equal(pictureRefs(s), group) }) {
				for _, name := range group {
					if !slices.Contains(used, name) {
						used = append(used, name)
					}
				}
				if len(used) > filmRefs {
					return "", "这一段引用的图片超过上限，请减少参考图片再出方案。"
				}
				said = append(said, r.Name+"的形象以"+refs+"为准")
			}
			continue
		}
		if r.Image == "" || slices.Contains(used, r.Image) || !strings.Contains(prompt, r.Name) || len(used) >= filmRefs {
			continue
		}
		used = append(used, r.Image)
		said = append(said, r.Name+"的长相和发型以@"+r.Image+"为准")
	}
	if len(said) == 0 {
		return prompt, ""
	}
	row := filmCastRow + strings.Join(said, "，") + "。\n"
	if strings.HasPrefix(prompt, filmJoinRow) {
		first, rest, _ := strings.Cut(prompt, "\n")
		return first + "\n" + row + rest, ""
	}
	return row + prompt, ""
}
