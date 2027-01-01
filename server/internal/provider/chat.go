package provider

import (
	"context"
	"doubo/server/internal/core"
	"doubo/server/internal/store"
	"encoding/json"
	"slices"
	"strings"
)

func (p *Relay) chatHistory(ctx context.Context, j core.Job, body map[string]any) error {
	if err := chatHistory(ctx, p.Store, j, body, nil); err != nil {
		return err
	}
	// The pictures already looked at (a relay turn looks at none itself).
	withPictureNotes(body, renderPictureNotes(seenPictures(ctx, p.Store, j.UserID, agentNames(ctx, p.Store, j))))
	return nil
}

const assistantSystem = "你是豆播的创作助手，帮助用户策划影像、编写脚本和生成提示词。"

// Summarizer condenses earlier turns (see summarize); nil keeps only the
// latest turns.
type Summarizer func(ctx context.Context, text string) (string, error)

// History is reconstructed from this user's successful jobs, never supplied
// by a client. An Agent project (SessionID) sees only its own turns, with its
// skill's instruction, material list and a summary of turns too old to send;
// other agent chat sees the latest turns outside projects.
func chatHistory(ctx context.Context, s store.Store, j core.Job, body map[string]any, summarize Summarizer) error {
	if j.Input.Purpose != "" && j.Input.Purpose != "agent" {
		if direction := core.WritingDirection(j.Input); direction != "" {
			current, ok := body["messages"].([]any)
			if ok && len(current) > 0 {
				body["messages"] = append([]any{map[string]string{"role": "system", "content": direction}}, current...)
			}
		}
		return nil
	}
	turns, err := recentTurns(ctx, s, j)
	if err != nil {
		return err
	}
	system, keep, film := assistantSystem, 2000, filmStep(j)
	var session *sessionRow
	var memory core.AgentMemory
	asked := j.Input
	names := map[string]string{} // material id -> 图片3 / 视频1
	if j.Input.SessionID != "" {
		if session, err = loadSession(ctx, s, j); err != nil {
			return err
		}
		files := projectMaterials(ctx, s, j, session.AgentSession)
		names = files.names
		if !files.complete(session.AgentSession, j.Input) {
			return core.ErrNotFound
		}
		memory = projectMemory(ctx, s, j, names)
		asked = memory.Asked(j.Input, names)
		if memory.NewBrief(asked, names) {
			turns = nil
			session.Summary = ""
		} else if !memory.Since.IsZero() {
			for len(turns) > 0 && turns[0].CreatedAt.Before(memory.Since) {
				turns = turns[1:]
			}
			if session.SummaryUntil < memory.Since.UnixNano() {
				session.Summary = ""
			}
		}
		models := videoModels(ctx, s)
		system = projectInstructions(j, session.AgentSession, files, memory, turns, models)
		lengths := videoLengths(models)
		if film != nil { // longer than any one video: it is split, not cut to the nearest length
			lengths, _, _ = strings.Cut(lengths, "用户要的时长不在其中时")
		}
		system += lengths + referenceLengths(models) + editedWhole(j, models, files.seconds)
		keep = 4000 // the last plan must reach the model whole
	}
	if session != nil {
		// Queued turns can run out of order. Do not include decisions
		// made later, or replace a newer summary with a partial replay.
		if session.SummaryUntil > 0 && session.SummaryUntil >= j.CreatedAt.UnixNano() {
			session.Summary, session.SummaryUntil = "", 0
			summarize = nil
		}
		turns = foldTurns(ctx, s, session, turns, summarize, names)
		if session.Summary != "" {
			system += "\n此前对话摘要（更早的轮次已不再提供原文）：\n" + session.Summary
		}
	}
	turns = latestTurns(turns)
	numbered := numberedNote(ctx, s, j)
	if plan, ok := planBack(ctx, s, j); ok {
		turns = planLast(turns, plan)
	}
	messages := []any{map[string]string{"role": "system", "content": system}}
	kept := trimTurns(turns, keep, numbered)
	reel := reelOf(j).Note()
	if film != nil || reel != "" { // their rules and notes take room of the history: a turn holds no more
		more := j.Input.TurnRules()
		messages[0] = map[string]string{"role": "system", "content": system + more}
		kept = trim(turns, keep, max(historyRunes-len([]rune(more+reel+numbered+memory.Note(asked, nil))), historyRunes/4))
	}
	for _, old := range kept {
		result := core.RepairSharedPicture(old.Result, core.SingleTurnPicture(old.Input, names), true)
		if film != nil {
			result = core.WithoutFilm(result)
		}
		messages = append(messages, map[string]string{"role": "user", "content": old.Input.Prompt + attachedNote(old, names)}, map[string]string{"role": "assistant", "content": result})
	}
	if current, ok := body["messages"].([]any); ok {
		if n := len(current); n > 0 && session != nil && j.Input.Purpose == "agent" {
			last := withMore(current[n-1], heardLines(ctx, s, j, memory, names, current[n-1])) // the lines for another voice
			if note := strings.TrimSpace(numbered + "\n" + turnNotes(ctx, j, asked, memory, kept, names)); note != "" {
				last = withNote(last, note)
			}
			current = append(current[:n-1:n-1], last)
		}
		messages = append(messages, current...)
	}
	body["messages"] = messages
	return nil
}

type sessionRow struct {
	core.AgentSession
	row core.Record
}

func loadSession(ctx context.Context, s store.Store, j core.Job) (*sessionRow, error) {
	row, err := s.Get(ctx, "agent_sessions", j.Input.SessionID)
	if err != nil {
		return nil, err
	}
	out := &sessionRow{row: row}
	if row.Owner != j.UserID || json.Unmarshal(row.Data, &out.AgentSession) != nil || out.Deleted {
		return nil, core.ErrNotFound
	}
	return out, nil
}

// attachedNote names what an earlier question carried (the files are not
// sent again), so "刚才那张图" can be matched to 图片3.
func attachedNote(j core.Job, names map[string]string) string {
	list := []string{}
	for _, id := range j.Input.Assets {
		if n := names[id]; n != "" {
			list = append(list, n)
		}
	}
	if len(list) == 0 {
		return ""
	}
	if told := (core.SentPictures{}).After(j.Input, names).Told(names); told != "" {
		list[len(list)-1] += "；" + told
	}
	return "（附带：" + strings.Join(list, "、") + "）"
}

// sessionSystem is the project's system prompt, and its materials' names.
func sessionSystem(ctx context.Context, s store.Store, j core.Job, session core.AgentSession, history ...core.Job) (string, map[string]string) {
	files := projectMaterials(ctx, s, j, session)
	return projectInstructions(j, session, files, core.AgentMemory{}.OnRecasts(turnRecasts(j)).OnServer(keepsSound(j)).OnCard(opensRecast(j)), history, videoModels(ctx, s)), files.names
}

func projectInstructions(j core.Job, session core.AgentSession, files projectFiles, memory core.AgentMemory, history []core.Job, models []core.Model) string {
	j.Input.Prompt = core.AsGiven(j.Input.Prompt) // the lines of a script are no wishes
	session = session.ForTurn(j.Input)
	counts, names := files.counts, files.names
	skill, ok := core.AgentSkillByID(session.Skill)
	if !ok {
		skill, _ = core.AgentSkillByID("general")
	}
	// Pinned skills: the general contract and theirs; a project from before
	// pinning keeps its one skill's instruction.
	pinned, adapt := memory.CreativeSkill(core.AgentPinned(session), j.Input.Prompt)
	if session.Skills != nil || adapt != "" {
		skill = core.AgentSkill{}
		if len(pinned) == 0 {
			skill, _ = core.AgentSkillByID("general")
		}
	}
	system := core.AgentTurnPrompt(skill, pinned, j.Input.Prompt, counts, files.seconds, files.audio)
	if filmStep(j) == nil && !slices.Contains(pinned, "remake") { // 一键复刻 plans after a video: nothing is added to those
		system += core.TimedGuide
	}
	plain, card := turnShows(j)
	if adapt != "" {
		system += adapt
	} else if session.Skills != nil && (plain || card) {
		system += core.AgentPlainText(pinned)
	} else if session.Skills != nil {
		system += core.AgentSkillsText(pinned)
	}
	system += memory.DirectionFor(pinned, j.Input.Prompt, history)

	if picture := memory.TurnPicture(j.Input, names); picture != "" {
		system += "\n【本轮图片】本条只附带 @" + picture + "。本次创作只引用这张图。历史对话、方案和摘要里的图片编号仅供理解，不能追加到本次正文、分镜、素材标签中。重复出镜仍用同一编号，不把同一主体写成两张图。"
	}
	editors, editable := turnEdit(j)
	question, videos := turnQuestion(j, memory, pinned, counts["video"], core.TurnFiles(j.Input, names, materialWords["video"])...)
	system += "\n回答时区分用户说法和已核实的结果。无法查看成片或调用记录时，不声称看过，不断言失败原因。不保证换脸成功或哪个模式一定更好。模型可用性、费用以当前方案卡为准，不虚构模型、价格或执行状态。"
	if videos > 0 && (len(editable) == 0 || len(editors) == 0) {
		system += "\n本轮未确认有可编辑的原片和模型，不要宣称可以直接编辑、推荐具体编辑模型或断定平台不支持。"
	}
	source := memory.AdviceOriginal(j.Input.Prompt, "", len(files.seconds))
	canRef := canReferencePerson(models, files.seconds, source)
	if core.SkipModeAdvice(j.Input.Prompt) {
		system += "\n仅回答用户指定的问题，不附加模式建议。"
	} else if tip := wayToRetry(j, memory, files.original(source), memory.FaceRetryTip(j.Input.Prompt, editors, editable, videos)); tip != "" && (tip != core.RetryReference || canRef) {
		system += "\n用户反馈换脸效果不符合预期，先回应具体问题。系统会根据模型可用性决定是否附上以下建议，正文不要重复或反向推荐：" + tip
	}
	if !core.AgentEditing(question) {
		system += core.AgentResponseGuide(pinned, j.Input.Prompt)
	}
	recast := memory.RecastNamed(j.Input.Prompt) // 复刻模式: told of only on a turn that speaks of it
	if recast {
		system += core.RecastNote(turnRecasts(j), j.Input.AgentTurn.RecastOwn)
	}
	if card {
		system += core.AgentTakeText
	}
	if core.AgentTextOnly(question) && !postOnly(j) { // 先给视频加个标题 is 后期
		if memory.EditAdvice(j.Input.Prompt, editors, editable, videos) {
			if memory.PreferReference(j.Input.Prompt) {
				system += "\n结合视频说明整人替换时人物一致性与保留原片的取舍。系统另附模式建议，不承诺一定成功。"
			} else {
				system += "\n结合视频回答替换可行性，说明在原片上局部修改的利弊，仅给建议，不承诺一定成功。"
			}
		}
		return system + "\n【本轮仅回复文字】按要求分析、诊断或交付可复制提示词。原稿内的生成、复刻、替换是待处理的内容，不实际执行，不输出创作方案代码块。用户只要正文时省略前言和后续建议。"
	}
	if t := j.Input.AgentTurn; t != nil && t.Film {
		system += core.FilmGuide
	}
	if t := j.Input.AgentTurn; t != nil && t.Post != nil { // its videos have buttons: told of those, not of the pages before them
		system = strings.Replace(system, core.AgentToolPages, "", 1) + t.Post.Guide()
	}
	if session.Skills != nil && !plain {
		system += core.AgentNext(card)
	}
	if core.AgentEditing(question) {
		system += core.AgentEditGuide(canRef && memory.PreferReference(j.Input.Prompt), recastOpen(j, memory, source))
	} else if recast {
		system += core.RecastAsk
	} else if core.AgentRemakeEdit(question, videos > 0) {
		if core.AgentReferenceRemake(question) {
			system += "\n【本轮参考复刻】用“参考”加实际的 @视频编号开头，默认声音和台词沿用原片，包括完整复刻。除非用户明确要求修改，否则不要转写或编写台词，不单列声音，分镜 line 留空。人物替换仅写角色绑定和明确修改，不展开分镜。其他复刻按目标时长写完整分镜。替换对象每次出镜都绑定对应图片，换脸使用 motion，editVideo 留空。"
		} else {
			system += "\n【本轮原片编辑】请以编辑原片为主写方案，把确定的原视频绑定到 editVideo，优先写清保留部分和明确指定的修改。若同时换人脸，使用 motion 并绑定目标人脸图。"
		}
	}
	// Another voice for someone replaced in a video: the lines are all there
	// is to hear, so the model writes them out (also once they were asked for,
	// when the wish follows the plan, and when it came before the photo).
	swaps := core.AgentEditing(question) || core.AgentFaceIntent(j.Input.Prompt, videos > 0) || memory.SwapAtHand() || memory.AwaitsLines(j.Input.Prompt) ||
		core.AgentFaceIntent(memory.Standing(j.Input.Prompt), videos > 0) || core.SwapsInWords(j.Input.Prompt) // asked before the photo came, or in words of its own
	if videos > 0 && filmStep(j) == nil && swaps && memory.WantsVoice(j.Input.Prompt) {
		system += core.RevoiceGuide
	}
	if filmStep(j) == nil && core.AgentFaceIntent(j.Input.Prompt, videos > 0) && (core.AgentEditing(question) || !recast) { // 复刻模式 that cannot be made yet says what is missing
		system += "\n【本轮人物替换】用户提出了替换人物的要求。如果本轮要生成或修改视频，立即按换脸方案的素材校验执行。已能从请求和素材确定角色与图片的对应时，直接按实际编号出方案。缺少人脸参考时只补问这一项；原片读不到也照样出方案，按用户说的角色写，不编看不到的内容。"
	}
	return system
}
