package core

import (
	"encoding/json"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

var (
	// The outline itself is to change, not one part of it.
	filmShape = regexp.MustCompile(`(?:分|成|共|只|剩|留|到|减|少)[^第，,。；！？\n]{0,4}[段集]|大纲|结局|缩短|精简|删|合并|总共|一共|分钟|剧本`)
	// Names that fit the people of any video.
	plainRole = regexp.MustCompile(`^(?:[男女]主角?|主角|[男女][孩生人子士]|旁白|路人|.)$`)
)

// PlannedPart is the part of the drama a reply's plan makes, 0 for a plan of
// something else. What the user asked for counts before the number the model
// wrote.
func (m AgentMemory) PlannedPart(reply string, in JobInput) int {
	s := in.filmStep()
	p, said, _ := lastFilmPlan(reply)
	if s == nil || p.Prompt == "" || p.Kind == "image" || p.Kind == "图片" || p.EditVideo != "" || len(p.FaceReplacement) > 0 {
		return 0
	}
	part, film, q := readPart(said.Part), readFilm(said.Film), in.Prompt
	asked := GoesOn(q, true) || filmNamed.MatchString(filmText(q)) || m.asksOfCast(q)
	joins := s.Frame == "" || slices.Contains(pictureRefs(p.Prompt), s.Frame) || strings.Contains(p.Prompt, "【衔接】")
	switch {
	case m.Film != nil && s.Part == m.made()+1 && m.made() > 0 && restOfEpisode.MatchString(filmText(q)) && !NamesPart(q) && !filmRedo.MatchString(q):
		return s.Part
	case m.Film != nil && episodeHeader(filmText(q)) > 1 && s.Part > 1:
		return s.Part // an episode has its own title and may have an entirely new cast
	case film != nil && film.another(m.Film) && !(part != 1 && s.Part > 1 && GoesOn(q, true) && film.sharesCast(m.Film)):
		return 1 // a new drama
	case m.Film == nil && film == nil && part == 0 && !joins && maybeAnother(q):
		return 0 // 下一个视频, of something else
	case asked || film != nil && part == 0 || m.Film == nil && (part > 0 || s.Chosen || WantsFilm(q, s.longest())):
		return s.Part
	case part > 0:
		return part
	case m.ofFilm(p, s):
		return s.Part
	}
	return 0
}

// ofFilm: a plan that names no part still shows the drama's people or its
// last picture, or keeps much of the words before it.
func (m AgentMemory) ofFilm(p facePlan, s *FilmStep) bool {
	if s.Frame != "" && slices.Contains(pictureRefs(p.Prompt), s.Frame) || resembles(s.Last.Prompt, p.Prompt) ||
		m.Draft.Part == s.Part && resembles(m.Draft.Prompt, p.Prompt) {
		return true
	}
	return m.Film != nil && slices.ContainsFunc(m.Film.Cast, func(r FilmRole) bool {
		return !plainRole.MatchString(r.Name) && strings.Contains(p.Prompt, r.Name)
	})
}

// resembles: a good part of one text is in the other, word for word. The
// no-subtitle rule is the same in any video's words, and tells nothing.
func resembles(text, other string) bool {
	same, all := 0, 0
	text = strings.ReplaceAll(text, noSubtitlePrefix, "")
	for _, part := range strings.FieldsFunc(text, func(r rune) bool { return strings.ContainsRune("。；\n", r) }) {
		if len([]rune(part)) < 8 || strings.HasPrefix(part, "【画面文字限制】") {
			continue
		}
		if all++; strings.Contains(other, part) {
			same++
		}
	}
	return same > 0 && same*4 >= all
}

// PlannedStart is the second of the part before that a reply's plan would
// rather start from, 0 for none.
func PlannedStart(reply string) float64 {
	_, said, _ := lastFilmPlan(reply)
	return readSeconds(readRaw(said.StartAt))
}

func lastFilmPlan(reply string) (p facePlan, said filmPlan, at []int) {
	at = lastPlanBlock(reply)
	if at == nil {
		return p, said, nil
	}
	body := []byte(reply[at[4]:at[5]])
	if json.Unmarshal(body, &p) != nil || json.Unmarshal(body, &said) != nil {
		return facePlan{}, filmPlan{}, nil
	}
	return p, said, at
}

// BindFilm makes that plan fit to generate: it starts where the part before
// ended, keeps the drama's frame size and its people's own pictures, and
// carries the outline. What cannot be made comes back as text, with no plan.
func (m AgentMemory) BindFilm(reply string, in JobInput, have map[string]bool) string {
	s := in.filmStep()
	p, said, at := lastFilmPlan(reply)
	fields := map[string]json.RawMessage{}
	if s == nil || at == nil || json.Unmarshal([]byte(reply[at[4]:at[5]]), &fields) != nil {
		return reply
	}
	if s.Moved {
		return "写这一段时项目素材有变动，编号对不上了。再说一次「接着拍」，我按现在的素材重新出方案。"
	}
	named, absent := numberedTurnPhotos(in.Prompt, TurnFiles(in, s.Files, "图片"))
	if absent != "" {
		return "这次没有找到" + absent + "，请按本次上传顺序或项目图片编号指定。"
	}
	in.Prompt = named
	plan := planWork(Job{ID: "plan", Result: reply})
	total := m.requestedRun(s, in)
	if most := s.longest(); most > 0 && plan.Duration > most && total == 0 && !m.SplitClock {
		return "一条视频最长 " + strconv.Itoa(most) + " 秒，这版把 " + strconv.Itoa(plan.Duration) + " 秒的内容写进了一条。回复「分段做」，我按每段最长 " + strconv.Itoa(most) + " 秒重新出第 " + strconv.Itoa(s.Part) + " 段。"
	}
	m.updateRules(in.Prompt)
	told := readFilm(said.Film)
	var last *Film
	if told != nil && s.Part == 1 && told.another(m.Film) {
		last, m.Film = m.Film, nil
	}
	film := m.outlineFor(told, s, plan, in.Prompt)
	if changes, unclear := film.directPhotos(in.Prompt); unclear {
		return "角色和图片的对应有冲突，请按角色写清各自使用的图片编号。"
	} else if missing := changes.unavailable(s, have); missing != "" {
		return missing + " 不能用于这次角色参考，请核对图片编号。"
	}
	summary, problem := m.fitFilm(film, s, in, total, &p, fields)
	if problem != "" {
		return problem
	}
	if most := s.longest(); most > 0 && planSeconds(p) > most {
		return "本段时长超过可用模型的上限，请按原总时长重新分段。"
	}
	film.castWith(s, have, told != nil, last)
	for i, r := range film.Cast {
		if m.RefusesPicture(in.Prompt, r.Image) {
			film.Cast[i].Image = ""
		}
	}
	own := &film.Parts[s.Part-1]

	prompt, shots := m.sameRows(p.Prompt, s, film, in.Prompt), string(fields["shots"])
	pics := m.castPhotos(film, s, in.Prompt, have)
	if len(pics) > 0 {
		prompt, shots = pics.apply(film, prompt, shots)
	} else {
		prompt, shots = m.goBy(film, prompt, shots, in.Prompt)
	}
	if len(MaterialRoles(in.Prompt)["首帧"]) == 0 { // else the user's own choice for this part
		if s.Frame != "" {
			stale := s.stale(in.Prompt)
			prompt, shots = swapPictures(prompt, stale, s.Frame), swapPictures(shots, stale, s.Frame)
		}
		prompt = s.join(prompt, own.Story, m.leftInFrame(s, in.Prompt)...)
	}
	if !m.WithoutImage {
		prompt, problem = film.showCast(prompt, pics)
		if problem != "" {
			return problem
		}
	}
	if sample := s.VisualRef; sample != "" && !m.WithoutVideo && have[sample] && len(videoMentions(prompt)) == 0 && s.Source != sample {
		prompt = "仅参考@" + sample + "的场景与画面质感，动作和时长按本段分镜。\n" + prompt
	}
	prompt, shots = s.speakAlike(prompt, shots, in.Prompt)
	switch {
	case m.Subtitle < 0:
		prompt = videoPrompt(prompt, "不要字幕")
	case m.Subtitle > 0:
		prompt = videoPrompt(prompt, "保留字幕")
	}
	m.filmSpec(fields, s, in.Prompt)
	if again := m.Draft; total == 0 && summary == "" && again.Part == s.Part && again.Duration > 0 && !settingsRevision(in.Prompt) {
		if end := memoryTimeline(p); end == 0 || end == again.Duration { // only its words were to change
			fields["duration"], own.Seconds = Data(again.Duration), again.Duration
		}
	}
	prompt = sameSpec(prompt, readText(readRaw(fields["ratio"]), 8), own.Seconds)
	if len([]rune(prompt)) > MaxPlanPromptChars {
		return "这一段写得太长了，需要精简后重新出一版。"
	}
	if shots != "" {
		fields["shots"] = json.RawMessage(shots)
	}
	fields["prompt"], fields["part"], fields["film"] = Data(prompt), Data(s.Part), Data(film)
	for _, key := range []string{"from", "fromAt", "startAt"} {
		delete(fields, key)
	}
	if s.From != "" && s.Frame != "" {
		if fields["from"] = Data(s.From); s.At > 0 {
			fields["fromAt"] = Data(s.At)
		}
	}
	head := reply[:at[0]]
	if summary != "" {
		head = summary + "\n\n"
	}
	if note := s.unjoined(); note != "" && !containsAny(head, "接着拍", "截帧") {
		head = strings.TrimSpace(head) + "\n\n" + note + "\n\n"
	}
	return head + "```plan\n" + string(Data(fields)) + "\n```" + reply[at[1]:]
}

// filmSpec: every part has the frame size and clarity of the one before,
// unless the user asks for another now.
func (m AgentMemory) filmSpec(fields map[string]json.RawMessage, s *FilmStep, q string) {
	var asked, kept MemorySpec
	asked.adjust(q)
	if w := m.Active(); m.Film != nil && w.Part > 0 && w.Kind == "video" {
		kept = MemorySpec{0, w.Ratio, w.Resolution}
	}
	if ratio := firstText(asked.Ratio, kept.Ratio, s.Last.Ratio); ratio != "" && ParameterValuesAllowed("video", "", ratio, "", 1) {
		fields["ratio"] = Data(ratio)
	}
	if size := firstText(asked.Resolution, kept.Resolution, s.Last.Resolution); size != "" && ParameterValuesAllowed("video", size, "", "", 1) {
		fields["resolution"] = Data(size)
	}
}

// unjoined: what the user should know of a part that starts from no picture.
func (s *FilmStep) unjoined() string {
	if s.Part == 1 || s.Frame != "" || s.Apart {
		return ""
	}
	last := "第 " + strconv.Itoa(s.Part-1) + " 段"
	if s.Before == FilmMade {
		return last + "要接的画面这次没取到，这版按文字衔接。想接得更准，点那条视频的「截帧」取一张发过来，再说「接着拍」。"
	}
	return last + "还没有成片，这版先按文字衔接。等它生成好后说「接着拍」，会用它的画面重新接上。"
}

// outlineFor is the drama's outline with this part in it. A rewritten one
// that drops parts nobody asked to drop keeps them.
func (m AgentMemory) outlineFor(film *Film, s *FilmStep, plan MemoryWork, q string) *Film {
	old := m.Film
	switch {
	case film == nil && old != nil:
		film = old.clone()
	case film == nil:
		film = &Film{Title: plan.Title}
	case old != nil && s.Part > len(old.Parts) && !film.keeps(old): // only what comes after it was written
		film.Parts = append(slices.Clone(old.Parts), film.Parts...)
		film.Parts = film.Parts[:min(len(film.Parts), MaxFilmParts)]
		film.after(old)
		for _, was := range old.Cast {
			if !slices.ContainsFunc(film.Cast, func(r FilmRole) bool { return r.Name == was.Name }) && len(film.Cast) < maxFilmCast {
				film.Cast = append(film.Cast, was)
			}
		}
	case old != nil && len(film.Parts) == 1 && len(old.Parts) > 1: // only this part was written again
		own := film.Parts[0]
		film.Parts = slices.Clone(old.Parts)
		if film.after(old); s.Part <= len(film.Parts) && !sameStory(own.Story) {
			film.Parts[s.Part-1] = own
		}
	case old != nil:
		film.after(old)
		if len(film.Parts) < len(old.Parts) && !filmShape.MatchString(q) {
			film.Parts = append(film.Parts, old.Parts[len(film.Parts):]...)
		}
	}
	for n := len(film.Parts) + 1; n <= s.Part; n++ {
		next := FilmPart{Title: "第" + strconv.Itoa(n) + "段"}
		if n == s.Part-1 {
			next.Title, next.Seconds = firstText(s.Last.Title, next.Title), s.Last.Duration
		} else if n == s.Part {
			next.Title = firstText(plan.Title, next.Title)
		}
		film.Parts = append(film.Parts, next)
	}
	if _, fresh := m.episode(filmText(q)); fresh && s.Part > len(old.Parts) {
		film.entitle(len(old.Parts), q)
	}
	if old != nil && s.Part > len(old.Parts) && plan.Part > 0 && plan.Part != s.Part && (episodeHeader(filmText(q)) > 0 || restOfEpisode.MatchString(q)) {
		film.Parts[s.Part-1] = plan.asPart()
	}
	film.keepEpisodes(old, s.Part, q)
	if plan.Duration > 0 {
		film.Parts[s.Part-1].Seconds = plan.Duration
	}
	return film
}
