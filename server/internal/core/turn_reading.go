package core

import (
	"regexp"
	"slices"
	"strings"
)

var (
	mildly = regexp.MustCompile(`别[的墅]|[特分]别|不错|不够|不太|差不多|[能要是可]不[能要是可]|(?:不[要能用]?|别)(?:太|那么|这么)|(?:不[要能]?|别)(?:再|出现|有)*(?:变形|穿模|扭曲|模糊|走样|闪|抖)`)
	// clears takes back everything besides the swap.
	clears = regexp.MustCompile(`^(?:这些|那些|其[他它余]的?|别的|之前|刚[才刚]|[上前]面|所有|改动|要求|修改|全部|统统|[说提加改]?的|[都全也])*(?:不要|不用|不需要|不算|作废|去掉|取消|删掉?)了?[吧啊]?$|^(?:全部|统统|全?都)恢复[吧了]?$|` +
		`^(?:把|将)?(?:整个?)?(?:画面|视频)?[都也全]*恢复(?:成|到|为)?(?:原样|原片|原视频|原来的?(?:样子?|画面|视频)?)[吧了]?$|^只换人(?:就行|即可|就好|就可以)?了?$`)
	// ofSource means the original's, not the last version's ("衣服不变").
	ofSource = regexp.MustCompile(again + `|[不别][^` + clauseEnd + `]{0,3}了|[不别][要用能再]{0,2}[换染]`)

	// A look as in the photo after all ("衣服跟图片一样", "还是穿照片里那套").
	// asWas has a thing of the original again, which a swap does by itself.
	asWas = regexp.MustCompile(`^[^` + clauseEnd + `]{0,8}(?:恢复|还原|[换改变]回)(?:成|到|为|来|去|原样|原[来片]的?|视频|的|样子?|背景|场景|环境|画面|镜头|动作|吧|了)*$`)

	photoLook  = regexp.MustCompile(`(?:[用穿戴照跟随和与同以是为成上回]|按照?|参考)[的着了]?@?` + photoWord)
	wholeSelf  = regexp.MustCompile(`整个人|全身|整套|从头到脚|造型|装扮|打扮`)
	allWorn    = regexp.MustCompile(`配饰|首饰|饰品`)
	colourOnly = regexp.MustCompile(`颜色|发色`)

	// sourceSound is the original's again, usualPace its speed.
	sourceSound = regexp.MustCompile(`^(?:声音)?(?:还是|就|都|全部)*(?:用回?|恢复|[换改]回)(?:视频|原片)?的?原声[吧了]?$`)
	usualPace   = regexp.MustCompile(`^(?:动作|走路|节奏|速度|语速|视频|画面|全程|整体|还是|就|恢复[到成为]?|[改换变]回|[用按成的])*(?:正常|原(?:来|片|本)?)的?(?:语?速度?|节奏)?(?:就[行好]|就可以|一点|[吧了])*$`)
	paced       = regexp.MustCompile(`[快慢](?:一?[点些]|动作|[速放进])|[放减变][慢速]|[加变提][快速]|倍速`)
	// numberedFilm is the original with the number that the server put behind it
	// (NameVideo: "跟原片视频1一样"; "原片2个路人" is the user's own), asTheFilm a
	// wish to be as it is and no more ("背景跟原片一样就行").
	numberedFilm = regexp.MustCompile(`(原片|原视频)(?:视频)?([0-9]+)([的里中上` + clauseEnd + `]|一[样致]|那样|相同|保持|不[变动]|就[行好可]|即可|来|为准|$)`)
	asTheFilm    = regexp.MustCompile(`^([^` + clauseEnd + `]*原(?:片|视频|来)[^` + clauseEnd + `]*)(?:就(?:[行好]|可以)[了吧]?|即可)$`)
	// stands is a still camera, moves is one that is not.
	stands = regexp.MustCompile(`(?:镜头|机位|画面)[^` + clauseEnd + `]{0,4}(?:固定|静止|定住)|固定[的住]?(?:镜头|机位|画面)`)
	moves  = regexp.MustCompile(`[推拉摇移甩晃]|环绕|跟拍|跟随|旋转|升降`)
)

// turnReading is what a follow-up does to the directions of the last draft.
type turnReading struct {
	EditInstructions
	old     []string
	left    map[string]string   // what is left of each direction it changes
	but     map[string][]string // whom a wish for all of them is not for any more
	listed  []string            // those that the model lists again
	noted   []string            // the model's notes of this turn
	settled []string            // clauses with nothing more to say than that
	unclear bool                // it takes back something none of them names
	anew    bool                // the swap is asked for once more
	recast  bool                // someone else is put in
	stays   map[string]string   // what the last draft keeps of the original's look, by name
	wanted  []string            // wishes in our words
}

// unnumbered has the original without that number, if it is of the video that is
// changed.
func unnumbered(question, video string) string {
	return numberedFilm.ReplaceAllStringFunc(question, func(name string) string {
		m := numberedFilm.FindStringSubmatch(name)
		if strings.TrimPrefix(video, "@") != "视频"+m[2] {
			return name
		}
		return m[1] + m[3]
	})
}

// read is one clause of the request, or of the model's new notes, in the
// cast's names and as it was written.
func (t *turnReading) read(line, raw string) {
	line = asTheFilm.ReplaceAllString(line, "$1")
	if sourceSound.MatchString(line) {
		line = "声音恢复原来的"
	}
	way := wishOf(line)
	switch {
	case t.leftOn(line):
		t.settled = append(t.settled, raw)
	case slices.Contains(t.old, line), subtitlePreference(line) != 0:
	case clears.MatchString(line):
		for _, note := range t.old {
			t.left[note] = ""
		}
		t.settled = append(t.settled, raw)
	case way != "" && t.newValue(way):
		t.settled = append(t.settled, raw)
	case unmet.MatchString(line):
	case t.withoutPhoto(line):
		t.settled = append(t.settled, raw)
	case t.newValue(line), t.anotherLook(line), t.instead(line), t.remarked(line):
		t.settled = append(t.settled, raw)
	case usualPace.MatchString(line):
		if t.cutAll(line, paced.MatchString) {
			t.settled = append(t.settled, raw)
		}
	case heldStill(line), stands.MatchString(line):
		t.cutAll(line, func(note string) bool { return moves.MatchString(note) && slices.Contains(sceneThings(note), "镜头") })
	case t.asPhoto(line), swapsLook(line):
		for _, note := range t.old {
			if t.photoEnds(line, note) && (keptLine(note) || t.asPhoto(line)) && !slices.Contains(t.listed, note) {
				t.cut(note, line, colourOnly.FindString(line))
			}
		}
	case keptLine(line) && !ofSource.MatchString(line): // as in the last version
		if slices.ContainsFunc(t.old, func(note string) bool { return !keptLine(note) && t.sameTopic(note, line) }) {
			t.settled = append(t.settled, raw)
		}
	case undoes.MatchString(mildly.ReplaceAllString(directions(line), "")):
		stands := func(note string) bool {
			left, changed := t.left[note]
			return sameMood(line, note) && (!changed || left == note)
		}
		if t.takeBack(line) && !slices.ContainsFunc(t.old, stands) {
			t.settled = append(t.settled, raw)
		} else { // "不要那么真实", after "真实一点"
			t.cutAll(line, stands)
		}
	case t.cutAll(line, func(note string) bool { return sameMood(line, note) }):
	case plainChange(line) || lookWish(line) || t.putsIn(line) || t.photoWish(line) || stance.MatchString(line):
		for _, note := range t.old {
			if t.replaces(line, note) {
				t.cut(note, line, line)
			}
		}
	}
}

// withoutPhoto ends what a picture was for that a line leaves out ("去掉图片2").
// It reports if that is all it says.
func (t *turnReading) withoutPhoto(line string) bool {
	chosen := choosesPictures(line)
	t.cutAll(line, func(note string) bool { return slices.ContainsFunc(pictureRefs(note), chosen.leavesOut) })
	return len(chosen.only) > 0 || len(chosen.off) > 0 && len(chosen.off) == len(pictureRefs(line))
}

// cutAll ends the directions of one kind.
func (t *turnReading) cutAll(line string, ends func(string) bool) (found bool) {
	for _, note := range t.old {
		if ends(note) && !keptLine(note) && !t.twoPeople(note, line) {
			t.cut(note, line, line)
			found = true
		}
	}
	return found
}

// asPhoto: a clause wants someone's look as it is in their own photo.
func (t *turnReading) asPhoto(line string) bool {
	line = directions(line)
	if !photoLook.MatchString(line) || refuses(line) || complains(line) {
		return false
	}
	refs := pictureRefs(line)
	return (styleWords.MatchString(nameless(line)) || wholeSelf.MatchString(line) || strings.Contains(line, "穿")) &&
		!slices.ContainsFunc(t.people, func(p faceReference) bool {
			return len(refs) > 0 && t.meant(line, p.Role) && !slices.Contains(refs, strings.TrimPrefix(p.Image, "@"))
		})
}

// swapsLook: a clause has a look swapped too, and says no more of it ("衣服也
// 换"): nothing of that stays the original's.
func swapsLook(line string) bool {
	return lookNote(line) && (clothesLook.says(line) < 0 || hairLook.says(line) < 0 || buildLook.says(line) < 0)
}

// photoEnds: such a clause ends an earlier direction on that look.
func (t *turnReading) photoEnds(line, note string) bool {
	switch {
	case !ofLook(note, styleWords) || printed.MatchString(note) || wellMade.MatchString(note) || !t.onOne(note, line):
		return false
	case wholeSelf.MatchString(line):
		return true
	case allWorn.MatchString(line):
		return ofLook(note, wornThings)
	case strings.Contains(line, "穿") && !onePiece(line):
		return ofLook(note, outfitWords)
	case facet.MatchString(line) && !colourOnly.MatchString(line) && onlyColour.MatchString(note):
		return false // the cut
	}
	return t.sameTopic(note, line) && (!onePiece(line) || sameGarment(note, line))
}

// unnamed is a direction without the names and photos of those replaced.
func (t *turnReading) unnamed(line string) string {
	if bystander.MatchString(line) {
		return line // "背景里的女生"
	}
	if _, shape, _ := t.photoIn(line); shape != "" {
		line = strings.ReplaceAll(strings.ReplaceAll(shape, thePhoto+"的", ""), thePhoto, "")
	}
	whose := slices.DeleteFunc(slices.Clone(t.people), func(p faceReference) bool { return !t.meant(line, p.Role) })
	for _, p := range whose {
		if hasName(line, p.Role) {
			line = strings.ReplaceAll(line, p.Role, "")
		} else if len(whose) == 1 && !lookCalled.MatchString(line) {
			line = looseName.ReplaceAllStringFunc(line, func(name string) string {
				if notLoose.MatchString(name) {
					return name
				}
				return ""
			})
		}
	}
	return line
}

// putsIn is a picture for something other than those replaced.
func (t *turnReading) putsIn(line string) bool {
	refs := pictureRefs(line)
	return len(refs) > 0 && !slices.ContainsFunc(t.people, func(p faceReference) bool { return slices.Contains(refs, strings.TrimPrefix(p.Image, "@")) })
}
