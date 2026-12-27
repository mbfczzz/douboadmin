package core

import (
	"regexp"
	"slices"
	"strings"
)

// Request reads what the user asked with a 一键复刻 (their words, the
// materials numbered as sent) the way the Agent reads a request: the
// original hair, build or clothes, the people kept, no captions and the
// further directions, each filed under its template row. The swaps already
// bind the pictures and the video, so the parts naming them are left out.
func (e *EditInstructions) Request(text string) error {
	if strings.TrimSpace(text) == "" {
		return nil
	}
	e.alone = len(e.people) == 1 && len(e.Notes) == 0
	text = e.saidOfVideo(e.toldLines(e.hideNames(punctuated(apiece(bothToo(wellQuoted(underHeads(text))))))))
	q := e.wholly(unspoken(text))
	var kept []string
	if e.HasPeople() {
		if err := checkRemakePortraits(text, e.people); err != nil {
			return e.alias.named(err)
		}
		e.others = strangers(strings.Join(e.Notes, "。"), e.people) // those the breakdown names
		q, kept = e.separateKept(e.faceToo(e.inRoles(q), true))
		e.setAppearance(q, "", faceOnlyRequest(q))
	}
	e.NoCaptions = e.NoCaptions || subtitlePreference(text) < 0
	// Each clause on its own (as the Agent reads a request), so each goes
	// under its own row.
	for _, part := range clauses(e.fromPhotos(text)) {
		if (slices.Contains(kept, part) || e.requestDirection(part)) && !slices.Contains(e.Notes, part) {
			e.Notes = append(e.Notes, e.numbered(part))
		}
	}
	return nil
}

// wholeSwap is the swap once more ("从头到脚都换"): on its own among the
// changes it would be for the whole picture.
var wholeSwap = regexp.MustCompile(`^(?:请|帮我|把|给我|只|仅)*(?:从头到脚|全身上下|全身|整个?人|[两三四五六几][个位]?人|整[体个]|整套|其[他它余]的?|别的|剩下的?|全部|统统|通通|全程|全片|从头到尾|(?:每一?个?|所有|全部)(?:镜头|画面)|整[条个](?:视频|片子)|[全都也要]|一起)*(?:替换|更换|换)(?:[掉了吧成为]|一下)*(?:一?[张个](?:照片|相片|图片?|人))?$`)

// onlyAsks is for whoever makes the video, and says nothing of it ("再来一次").
var onlyAsks = regexp.MustCompile(`^(?:请|帮我|麻烦|那就?|就|可以|好的?|行|再|重新?|直接|开始|确认|给我|[按照]这个|继续|快|然后)*(?:生成|来|做|试|出|弄|优化|修改|修复|修|改|[改修纠更]正|调整|处理|确认|开始|继续|提交|复刻|翻拍)(?:[这那]?[个条]?原?(?:视频|片子)|方案)?(?:一[次条个遍版下份]|过来)?(?:视频|方案|试试|看看)?[吧了啊哦呀]*$|` +
	`^(?:还?挺?好的?|还?可以|还?行|还?不错|对|没问题|就这样|就用这个|谢谢你?|辛苦|[你您]好|看看?(?:一下)?(?:效果)?|算了|先这样|(?:不|别)(?:用|要|再)*[改动调]?了)[吧了啊哦呀]*$|^[只就仅光](?:要|有|换|替换|给)*(?:[一1]个?人?)?(?:就[行好]|就可以)?[吧了]*$`)

// forMaker is on how to make the video: the mode, the model, the photo to
// choose, how many ("改成编辑模式", "换个模型", "换张参考图再试", "生成两条").
var forMaker = regexp.MustCompile(`^(?:请|帮我|给我|还是|就|不|别|要|改|换|用|使用|切换?|选|走|成|为|到|回)*(?:(?:编辑|参考|复刻)模式|参考原片重[拍做])|积分|(?i:happy\s*wan|seedance)|` +
	`^(?:请|帮我|给我|换|用|选|改|成|为|一下|[一1]?个|别的|其[他它]的?|(?:最好|便宜|高级|好一?点)的?|另外?|视频|生成)*模型(?:$|[用换选改试来做生吧])|` +
	`^(?:请|帮我|给我|重新|再)*(?:换|选|传|上传|找)(?:[一1]?[张个])?(?:新的?|别的|其[他它]的?|清晰的?)*(?:参考|人物)?图片?(?:再?[试来]一?下?)?$|` +
	`^(?:请|帮我|给我|同时|一次|再|多)*(?:生成|出|做|来)(?:[两二三四五几2-9][个条版份](?:视频|版本)?)$|^(?:[尽赶]快|快一?点)(?:生成|出|做|给我)?[吧啊]?$`)

// olderCut speaks of an earlier version, which a video model never sees.
var olderCut = regexp.MustCompile(`(?:上一?|前一?|第[一二三四五1-9]|[这那]一?|之前|原来)[版次]|[上这那]个?版本`)

// faceAgain is that it has the face first ("脸一定要换掉").
var faceAgain = regexp.MustCompile(`^(?:请|帮我|把|将|给我|的)*[侧正]?` + faceWord + `(?:一定|务必|必[须需]|[也都全要得]|给我)*(?:替换|更换|换)(?:[掉了]|一下)*$|^(?:主要是?|重点是?|关键是?|包括|尤其是?|特别是)` + faceWord + `$`)

// likePicture is what the swap makes of them ("跟图片一模一样").
var likePicture = regexp.MustCompile(`^(?:人物?|整个人|样子|长相|形象|[要得都也全])*(?:[跟和与同像]|按照?|照着?)@?(?:图片?\s*[0-9]*|照片)(?:[里中上]?的?(?:人物?|样子)?)(?:完全|高度|要|得)*(?:一模一样|一样|一致|像|来)$`)

// swapsOnly says no more than whom to replace ("换成男主", "他全身都换"), or
// that it is to be done and how.
func (e EditInstructions) swapsOnly(line string) bool {
	line = strings.TrimPrefix(line, e.ownName(line))
	for _, p := range e.people {
		if hasName(line, p.Role) {
			line = strings.ReplaceAll(line, p.Role, "")
		}
	}
	line = theyOnly.ReplaceAllString(Compact(line), "")
	return line == "" || likePicture.MatchString(line) || wholeSwap.MatchString(line) || faceAgain.MatchString(line) || onlyAsks.MatchString(line) || forMaker.MatchString(line) || olderCut.MatchString(line) && !turned.MatchString(line)
}

// requestDirection: a part of the request the swaps and switches do not
// already say.
func (e *EditInstructions) requestDirection(part string) bool {
	q, bare := instructions(part), subjectOf(part)
	switch {
	case e.photoWish(part):
		return true
	case part == "", strings.ContainsAny(bare, "@＠"), len(pictureRefs(bare)) > 0, len(videoMentions(bare)) > 0, exceptFor.MatchString(part):
		return false // the swaps' bindings and the video
	case saidLine.MatchString(part):
		return true // whatever is said in it ("旁白：同款在左下角")
	case subtitlePreference(part) != 0:
		return false // the caption line (keeping them is the default)
	case e.HasPeople() && (lookNote(q) || e.swapsOnly(q) || ofOriginal.MatchString(q) || asOriginal(q)):
		return false // the hair and clothes rules, the swap itself, who is who
	}
	return plainChange(part) || !containsAny(bare, "一键复刻", "复刻", "同款", "换脸", "换人", "替换人物", "人脸", "只换", "仅换", "整人替换", "整个人", "全身替换", "换主体")
}

// splitOutsideQuotes splits at any of seps, never inside quoted words.
func splitOutsideQuotes(text, seps string) []string {
	var out []string
	depth, start := 0, 0
	for i, r := range text {
		switch {
		case strings.ContainsRune("“「『", r):
			depth++
		case strings.ContainsRune("”」』", r):
			depth = max(0, depth-1)
		case depth == 0 && strings.ContainsRune(seps, r):
			out = append(out, text[start:i])
			start = i + len(string(r))
		}
	}
	return append(out, text[start:])
}

// PersonScope projects an older Agent hand-off onto appearance flags only.
// Never replay its project labels or creative notes in the remake draft.
func (o *RemakeOrigin) PersonScope(role, picture string) string {
	if o == nil || o.Project == "" || picture == "" || o.Note == "" {
		return ""
	}
	return EditInstructions{people: []faceReference{{Role: role}}}.personScope(o.Note, picture, o.Refs)
}

// personScope is what the note keeps of the one person swapped, in our own
// words: nothing when it speaks of another person or another file.
func (e EditInstructions) personScope(note, picture string, refs map[string]string) string {
	note = e.hideNames(note)
	role, photo := e.people[0].Role, ""
	q := directions(canonicalFiles(punctuated(bothToo(note))))
	for _, name := range appendMaterialNames(nil, q, false) {
		id := refs[name]
		if id == "" || strings.HasPrefix(name, "音频") || strings.HasPrefix(name, "图片") && id != picture {
			return ""
		}
		if id == picture {
			photo = "@" + name
		}
	}
	e = EditInstructions{people: []faceReference{{role, photo}}, others: e.others, alone: e.alone}
	q = photoPerson.ReplaceAllString(e.fromPhotos(q), "$1")
	q, _ = e.separateKept(e.inRoles(q))
	for _, part := range memoryClause.Split(q, -1) {
		for _, named := range reviewRole.FindAllString(part, -1) {
			// Keeping a different actor unchanged does not assign them the swap.
			other := !strings.Contains(role, strings.TrimSuffix(named, "角"))
			if other && (keptNote(part) && !faceOnlyRequest(part) || !otherSex(role, named) && len(pictureRefs(part)) == 0) {
				continue
			}
			if other || part == named+"保持原样" || part == named+"不替换" || part == named+"不变" {
				return ""
			}
		}
	}
	if keepOriginalPerson(q, role) {
		return "保留原人物"
	}
	q = e.faceToo(negatedFaceOnly.ReplaceAllString(q, "整人替换"), true)
	e.setAppearance(q, "", faceOnlyRequest(q))
	var scope []string
	if e.KeepHair {
		scope = append(scope, "保留原片发型")
	}
	if e.KeepBody {
		scope = append(scope, "保留原片身形")
	}
	if e.KeepOutfit {
		scope = append(scope, "保留原片服装")
	}
	return strings.Join(scope, "，")
}

// Older clients append the user's original request after the rendered
// template. Normalize only a standalone face instruction whose styling
// has already been incorporated. Leave dialogue and custom prose intact.
var legacyFaceClause = regexp.MustCompile(`^(?:` + faceOnlyScope + `|` + namedFaceAction.String() + `|换(?:一?[个张])?` + faceWord + `(?:就[行好]|就可以|即可|而已)[了吧]?)$`)

func containsFaceDirective(text string) bool {
	plain := sceneHeading.ReplaceAllString(scopeDirections(text), "\n")
	for _, part := range splitOutsideQuotes(plain, subjectSeparators) {
		part = strings.TrimSpace(part)
		for _, tag := range []string{"【修改】", "【约束】", "【位置】", "【动作】"} {
			part = strings.TrimSpace(strings.TrimPrefix(part, tag))
		}
		if legacyFaceClause.MatchString(part) {
			return true
		}
	}
	return false
}
