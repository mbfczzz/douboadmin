package core

import (
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// Between the parts of a long drama the talk may turn to a work of its own:
// someone replaced in a video of the user's, an advertisement, a poster. The
// drama is then held as it stood, and what is said is about that work (继续,
// 女主是深色长发的那个) until the drama is spoken of again. Nothing of one is
// taken for the other: its length, its files, its next part.

var (
	// The drama is given up, whatever is being made.
	filmGone = regexp.MustCompile(`清空记忆|忘掉之前|不用之前|从头开始|重新开始`)
	// Another work, beside it.
	filmBeside = regexp.MustCompile(`另做|另拍|新作品|新任务|只用本次|只用新图`)
	// The drama itself is spoken of.
	filmBack = regexp.MustCompile(`大纲|连续剧|[这那整]部(?:短?剧|片子?|戏)|(?:回到|继续|接着)` + filmRest + `{0,4}(?:短剧|长剧|剧集|故事|剧情)`)
	nextStep = regexp.MustCompile(filmYes + `下一步(?:吧|呢)?[。！!~？?\s]*$`)
)

// filmOver is a length that takes more than one video, where those the models
// make are not at hand.
const filmOver = 30

// Aside: the talk is of another work than the project's drama.
func (m AgentMemory) Aside() bool { return m.Held != nil }

// hold puts the drama by: what comes next begins a work of its own.
func (m AgentMemory) hold() AgentMemory {
	drama, state := m, m.FilmState
	drama.FilmState, state.Held = FilmState{}, &drama
	return AgentMemory{Since: m.Since, FilmState: state, recasts: m.recasts, fresh: true}
}

// Resumed has the drama taken up again where it was left: with the part whose
// plan waited then, now far above.
func (m AgentMemory) Resumed() AgentMemory {
	if m.Held == nil {
		return m
	}
	drama, state := *m.Held, m.FilmState
	state.Held = nil
	drama.FilmState, drama.recasts, drama.back = state, m.recasts, true
	return drama
}

// turned has the drama held, or taken up again, as a message does.
func (m AgentMemory) turned(in JobInput, names map[string]string) AgentMemory {
	q := instructions(strings.TrimSpace(in.Prompt))
	fresh := freshBrief(q)
	switch {
	case m.Film != nil && newStoryboard(in, names):
		m.FilmState, m.fresh = FilmState{}, true
	case filmGone.MatchString(q) || fresh && (m.Film == nil || filmAsked(q)): // nothing of it is left, or another one is to be made
		m.FilmState = FilmState{}
	case m.Film == nil:
	case m.Aside():
		if m.returns(in, names) {
			return m.Resumed()
		}
	case m.Draft.Part > 0 && m.made() == 0 && len(in.Assets) == 0 && completeRequest.MatchString(q):
		one := m.undivided()
		one.wholeDraft = m.Film
		one.Settings.Duration = wholeSeconds(m.Brief, m.Film)
		one.Timed = one.Settings.Duration > 0
		return one
	case m.Draft.Part > 0 && AsksInOne(q) || m.scriptAgain(in, names):
		return m.undivided()
	case filmBeside.MatchString(q) || m.OwnWork(in, names) || m.leaves(in, names):
		captions := m.lastingCaptions(in, names)
		m = m.hold()
		m.Subtitle = captions
		m.fresh = !saidBefore.MatchString(q) && (!m.keptApart(q) || bringsOwn(in))
	case fresh: // 换个主题
		m.FilmState = FilmState{}
	}
	return m
}

// filmAsked: a long one is to be made, by its words or its length.
func filmAsked(q string) bool {
	return WantsFilm(q, 0) || FilmSeconds(q) > filmOver && makesVideo(filmText(q))
}

// leaves: a video of the user's is to be changed or copied, not gone on from.
func (m AgentMemory) leaves(in JobInput, names map[string]string) bool {
	q, attached := in.Prompt, TurnFiles(in, names, "视频")
	if GoesOn(q, false) || len(attached) == 0 && len(videoMentions(canonicalFiles(q))) == 0 {
		return false
	}
	videos := 0
	for _, name := range names {
		if strings.HasPrefix(name, "视频") {
			videos++
		}
	}
	var pinned, editors, editable []string
	if t := in.AgentTurn; t != nil {
		pinned, _ = TurnSkill(t.Skills, q)
		editors, editable, m.recasts = t.Editors, t.EditVideos, t.Recasts
	}
	question := m.EditTurn(m.VideoQuestion(pinned, q), q, editors, editable, videos, attached...)
	return AgentEditing(question) || AgentRemakeEdit(question, videos > 0)
}

// returns: the drama is what a message speaks of, while another work was.
func (m AgentMemory) returns(in JobInput, names map[string]string) bool {
	q := strings.TrimSpace(filmText(in.Prompt))
	named := func(name string, least int) bool {
		return len([]rune(name)) >= least && strings.Contains(q, strings.ToLower(name))
	}
	switch {
	case m.leaves(in, names), m.keptApart(q), m.ofItsLines(q), m.newScript(in, names): // 把视频2的女主换成第1段里的那个
		return false
	case filmBack.MatchString(q), named(m.Film.Title, 3):
		return true
	case filmNamed.MatchString(q), filmAsked(in.Prompt): // "第一段太拖沓", "分段给我看": of the plan on the screen, which has its 段 as well
		return !m.PlanWaits() || m.Draft.Kind != "video" || len(m.Given.Lines) == 0 && len(m.Draft.Rows) < 2 || GoesOn(in.Prompt, false) || filmRedo.MatchString(q) || makesVideo(q)
	case AgentFaceIntent(q, true), replacesWithMaterial(q): // 下一个视频也换成她
		return false
	case GoesOn(in.Prompt, false):
		return true
	case m.Draft.JobID != "" || m.Confirmed.JobID == "" || m.Pending: // that work is not done
		return false
	}
	return filmBare.MatchString(q) || nextStep.MatchString(q) || slices.ContainsFunc(m.Film.Cast, func(r FilmRole) bool {
		return named(r.Name, 2) && !plainRole.MatchString(r.Name) && !strings.Contains(m.Confirmed.Prompt, r.Name)
	})
}

// followed has the drama held, or taken up again, as one job of the project
// tells: a message, then the plan it was answered with, or what was made.
func (m AgentMemory) followed(j Job, names map[string]string) AgentMemory {
	in, ours := j.Input, false
	switch {
	case in.Kind == "chat" && (in.Purpose == "" || in.Purpose == "agent"):
		m = m.turned(in, names)
		plan := planWork(j)
		if plan.JobID == "" || HasPostPlan(j.Result) {
			return m
		}
		ours = plan.Part > 0 || plan.Role != ""
	case in.Kind == "video":
		ours = m.partMade(in, m.Draft) > 0
	case in.Kind == "image":
		ours = m.Draft.Kind == "image" && m.Draft.Role != ""
	default:
		return m // 后期 is of whichever video it works on
	}
	if ours {
		return m.Resumed()
	}
	if m.Film != nil && !m.Aside() {
		return m.hold()
	}
	return m
}

// Planned is the memory a reply's plan is checked against: one of another
// work than the drama takes nothing over from it.
func (m AgentMemory) Planned(reply string, in JobInput) AgentMemory {
	switch plan := planWork(Job{ID: "plan", Result: reply}); {
	case m.Film == nil || plan.JobID == "":
	case in.filmStep() != nil:
		m = m.Resumed()
	case in.filmTurn() && !m.Aside() && plan.Role == "" && !(m.PlanWaits() && SmallTalk(in.Prompt)): // "可以" is of the plan on the screen
		m = m.hold()
	}
	return m.Answered(reply)
}

// PlansPart: a reply's plan is of a part of a drama.
func PlansPart(reply string) bool { return planWork(Job{Result: reply}).Part > 0 }

// heldNote tells of the drama in a turn that is about another work.
func (m AgentMemory) heldNote() string {
	made := 0
	for i := range m.Film.Parts {
		if m.Video(i+1) != "" {
			made++
		}
	}
	return "【项目里的连续剧情】系统提供：还有一部没拍完的" + string(Data(m.Film.Title)) + "，共 " + strconv.Itoa(len(m.Film.Parts)) + " 段，拍好 " + strconv.Itoa(made) +
		" 段。现在做的是另一件作品，按它回答，不写 part 和 film，也不主动说起这部；用户想接着拍它时，告诉他说「接着拍」就行。"
}
