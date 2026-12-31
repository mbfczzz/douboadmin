package core

import (
	"cmp"
	"encoding/json"
	"maps"
	"regexp"
	"slices"
	"strings"
)

// The materials of the last work in a revision of it: what the message does
// not take away stays, by the use it had.

var (
	// drops may take a picture out, with what it shows or for another.
	drops = regexp.MustCompile(`去掉|删|移除|拿掉|撤|取消|不要|不用|别用|别要|没有|换|改[成为用]|重[新写做来拍]|另|只[用要留保]|缩短|精简`)
	// notPictured is what a picture has no part in.
	notPictured = regexp.MustCompile(`字幕|水印|音|声|旁白|口播|台词|对白|文案|标题|[只仅][^` + clauseEnd + `]*图`)
	// onPictures speaks of the pictures a plan has, or of what one shows.
	onSounds = regexp.MustCompile(`音|乐|声|歌|曲|(?i:bgm)`)
	// picksOther is another picture for the one there was ("用上一张", "换成第一张图").
	picksOther = regexp.MustCompile(`^(?:算了|还是|就|那|改|换|用|成|回|为|要|我|想)*(?:上一?|前一?|之前的?那?|刚才的?那?|原来的?那?|第\s*[0-9一二三四五六七八九十]+|另外?一)张(?:参考)?(?:图片?|照片)?(?:吧|了|呢|来)*$`)
	onPictures = regexp.MustCompile(`图|照片|相片|素材|(?i:logo)|标志|商标|二维码|产品|商品|包装|门店|换|加[上入个一]|放|用`)
)

// keepPictures puts back what a revision lost of the last work's pictures.
// One more than those is seen on the card; one in the place of another, of
// which the message says nothing, is asked about.
func (m AgentMemory) keepPictures(p *facePlan, q string, asks bool) string {
	used, last := pictureRefs(p.Prompt), m.Active().Prompt
	lost := slices.DeleteFunc(m.ofKind("图片"), func(name string) bool { return slices.Contains(used, name) })
	if of := pictureRefs(last); len(slices.Compact(slices.Sorted(slices.Values(used)))) > 1 && len(of) > 0 && !slices.ContainsFunc(used, func(name string) bool { return slices.Contains(of, name) || m.Files[name] == "" }) {
		// All of them were sent since: a film with a set of its own, of which none is to be missing.
		lost = slices.DeleteFunc(lost, func(name string) bool { return slices.Contains(of, name) })
	}
	if len(lost) == 0 || len(p.FaceReplacement) > 0 || m.WithoutImage || len(pictureRefs(q)) > 0 || numberedPicture.MatchString(q) || m.wantsScene(q) ||
		len(lost) == 1 && len(used) > 0 && slices.ContainsFunc(clauses(q), func(line string) bool { return picksOther.MatchString(Compact(line)) }) ||
		slices.ContainsFunc(clauses(q), func(line string) bool {
			return drops.MatchString(line) && !notPictured.MatchString(line) && !setsOnly(line)
		}) {
		return ""
	}
	another := func(name string) bool { return m.Files[name] == "" }
	roles, now := MaterialRoles(last), MaterialRoles(p.Prompt)
	replaced := func(name string) bool { // another picture has the use it had
		for role, files := range roles {
			if slices.Contains(files, name) && slices.ContainsFunc(now[role], another) {
				return true
			}
		}
		return false
	}
	if !onPictures.MatchString(q) && (asks && slices.ContainsFunc(used, another) || slices.ContainsFunc(lost, replaced)) {
		return cmp.Or(changedRoles(last, p.Prompt), "这版换掉了上一版用的图片。要沿用上一版的，还是用新的？")
	}
	for _, name := range slices.DeleteFunc(lost, replaced) {
		if slices.Contains(pictureRefs(p.Prompt), name) {
			continue // back with another one of its row
		}
		if shots := shotsWith(last, name); len(shots) > 0 { // of the scenes there: in its place again, or gone with them
			placed := false
			for _, shot := range shots {
				if again := inItsShot(p.Prompt, last, shot, name); again != "" {
					p.Prompt, placed = again, true
				}
			}
			if !placed && lettersIn(q) < 60 && len(GivenLines(q)) == 0 {
				p.Prompt += "\n" + shownBy(last, name)
			}
			continue
		}
		line := markedFiles(itemMark.ReplaceAllString(referenceClause(last, name), ""), func(name string) bool { return m.Files[name] != "" })
		if toTheUser.MatchString(line) {
			line = ""
		}
		for _, role := range slices.Sorted(maps.Keys(roles)) {
			if line == "" && slices.Contains(roles[role], name) {
				line = role + "参考@" + name + "。"
			}
		}
		if line == "" && len(lost)+len(used) == 1 {
			line = "主体外观参考@" + name + "。"
		} else if line == "" {
			line = cmp.Or(whoseIn(last, name), listedWith(last, name), m.takenFor(name), "画面里对应的人或物以@"+name+"为准。")
		}
		p.Prompt += "\n" + line
	}
	return ""
}

// otherSound: a revision has another sound in it than the last work, of which
// the message says nothing.
func (m AgentMemory) otherSound(p facePlan, q string) bool {
	return len(m.ofKind("音频")) > 0 && !onSounds.MatchString(q) && slices.ContainsFunc(appendMaterialNames(nil, canonicalFiles(p.Prompt), false), func(name string) bool {
		return strings.HasPrefix(name, "音频") && m.Files[name] == ""
	})
}

// knownShots blanks the thumbnails of files that neither the last work nor
// the prompt has: older clients send what a shot shows as well.
func (m AgentMemory) knownShots(p facePlan, raw json.RawMessage, q string) any {
	filesIn := func(text string) []string { return appendMaterialNames(nil, canonicalFiles(text), false) }
	known := append(slices.Collect(maps.Keys(m.Files)), filesIn(q+"\n"+p.Prompt+"\n"+p.EditVideo)...)
	var shots []map[string]any
	if json.Unmarshal(raw, &shots) != nil {
		return raw
	}
	for _, shot := range shots {
		asset, _ := shot["asset"].(string)
		if slices.ContainsFunc(filesIn(asset), func(name string) bool { return !slices.Contains(known, name) }) {
			shot["asset"] = ""
		}
	}
	return shots
}

// keepSounds does so with the sounds.
func (m AgentMemory) keepSounds(p *facePlan, q string) string {
	if m.WithoutAudio || containsAny(q, "音频", "声音", "音色", "配乐", "静音", "无声") {
		return ""
	}
	for _, name := range m.ofKind("音频") {
		if !slices.Contains(AgentReferencedNames(p.Prompt, ""), name) {
			line := referenceClause(m.Active().Prompt, name)
			if line == "" {
				return "上一版的" + name + "还没说清用途：是配乐、口播，还是声音参考？"
			} else if theirFile.MatchString(wishAlone(strings.TrimSuffix(line, "。"))) && containsAny(q, "原声", "原音") {
				continue // "声音换成@音频1", then "还是用原声"
			}
			p.Prompt += "\n" + line
		}
	}
	return ""
}

func (m AgentMemory) ofKind(kind string) []string {
	var list []string
	for label := range m.Files {
		if strings.HasPrefix(label, kind) {
			list = append(list, label)
		}
	}
	slices.Sort(list)
	return list
}

func sameReferences(want, got []string) bool {
	for _, ref := range want {
		if !slices.Contains(got, ref) {
			return false
		}
	}
	for _, ref := range got {
		if !slices.Contains(want, ref) {
			return false
		}
	}
	return true
}

// tellsAShot is what happens in a shot, not what a picture is for ("硬切@图片5的漏盆").
var tellsAShot = regexp.MustCompile(`^(?:硬切|切换?[到至回]?|镜头[^` + clauseEnd + `@]{0,8}|画面[^` + clauseEnd + `@]{0,4}|推[近进到]|拉[远近]|摇[到向至]|跟拍|转场|定格|随后|然后|接着|最后|她|他)[^` + clauseEnd + `]{0,6}@图片`)

func referenceClause(prompt, name string) string {
	for _, clause := range strings.FieldsFunc(prompt, func(r rune) bool { return strings.ContainsRune("，,。；;\n", r) }) {
		clause = untagged(strings.TrimSpace(clause)) // a 【修改】 or 【声音】 row of ours
		if strings.HasPrefix(name, "图片") {
			clause = strings.TrimPrefix(clause, "【约束】") // what a picture is for often comes first of what stays the same
		}
		refs := AgentReferencedNames(clause, "")
		if len(refs) == 1 && refs[0] == name && len([]rune(clause)) <= 90 && !strings.HasPrefix(strings.TrimSpace(clause), "【") &&
			strings.Count(clause, "（") == strings.Count(clause, "）") && !tellsAShot.MatchString(clause) {
			return clause + "。"
		}
	}
	return ""
}

func (m AgentMemory) bindVideo(p *facePlan, in JobInput, question string) string {
	const ambiguous = "要用的是哪一段视频？" + sayNumber
	got := videoMentions(p.Prompt + "\n" + p.EditVideo + "\n" + shotText(*p))
	if m.WithoutVideo || m.storyboardOnly(question) {
		if len(got) > 0 {
			return "你说了不用原视频，这版却还用着，需要按文字分镜重写一版。"
		}
		return ""
	}
	sources := m.ofKind("视频")
	if explicit := requestedVideos(in.Prompt); len(explicit) > 0 {
		sources = explicit
	}
	if len(sources) == 0 {
		return ""
	}
	if len(sources) > 1 {
		if !sameReferences(sources, videoMentions(p.Prompt)) {
			return ambiguous
		}
		return ""
	}
	source := sources[0]
	if len(got) > 0 && !slices.ContainsFunc(got, func(name string) bool { return name != source && !slices.Contains(m.Videos, name) }) && len(m.Videos) > 0 {
		return "" // the one this message brings, with that of the last work or without
	}
	if len(got) > 1 || (len(got) == 1 && got[0] != source) {
		return ambiguous
	}
	if m.Active().Edit == source || AgentRemakeEdit(question, true) {
		p.EditVideo = "@" + source
	} else if len(videoMentions(p.Prompt)) == 0 && p.EditVideo == "" {
		line := referenceClause(m.Active().Prompt, source)
		if line == "" {
			line = "参考@" + source + "的动作、运镜与节奏。"
		}
		p.Prompt += "\n" + line
	}
	return ""
}
