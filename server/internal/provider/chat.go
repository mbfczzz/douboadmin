package provider

import (
	"context"
	"doubo/server/internal/core"
	"doubo/server/internal/store"
	"encoding/json"
	"strconv"
	"strings"
)

func (p *Relay) chatHistory(ctx context.Context, j core.Job, body map[string]any) error {
	return chatHistory(ctx, p.Store, j, body, nil)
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
	system, keep := assistantSystem, 2000
	var session *sessionRow
	names := map[string]string{} // material id -> 图片3 / 视频1
	if j.Input.SessionID != "" {
		if session, err = loadSession(ctx, s, j); err != nil {
			return err
		}
		system, names = sessionSystem(ctx, s, j, session.AgentSession, turns...)
		models := videoModels(ctx, s)
		system += videoLengths(models) + referenceLengths(models)
		keep = 4000 // the last plan must reach the model whole
	}
	if session != nil {
		turns = foldTurns(ctx, s, session, turns, summarize, names)
		if session.Summary != "" {
			system += "\n此前对话摘要（更早的轮次已不再提供原文）：\n" + session.Summary
		}
	}
	turns = latestTurns(turns)
	messages := []any{map[string]string{"role": "system", "content": system}}
	for _, old := range trimTurns(turns, keep) {
		messages = append(messages, map[string]string{"role": "user", "content": old.Input.Prompt + attachedNote(old, names)}, map[string]string{"role": "assistant", "content": old.Result})
	}
	if current, ok := body["messages"].([]any); ok {
		// An Agent project's turn only: AI 写脚本 and other chat stay as they were.
		if n := len(current); n > 0 && AgentNote != nil && session != nil && j.Input.Purpose == "agent" {
			if note := AgentNote(ctx, j); note != "" {
				current = append(current[:n-1:n-1], withNote(current[n-1], note))
			}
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
	return out, json.Unmarshal(row.Data, &out.AgentSession)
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
	return "（附带：" + strings.Join(list, "、") + "）"
}

// sessionSystem is the project's system prompt, and its materials' names.
func sessionSystem(ctx context.Context, s store.Store, j core.Job, session core.AgentSession, history ...core.Job) (string, map[string]string) {
	session = session.ForTurn(j.Input)
	skill, ok := core.AgentSkillByID(session.Skill)
	if !ok {
		skill, _ = core.AgentSkillByID("general")
	}
	counts, names, seconds, audio := map[string]int{}, map[string]string{}, []float64{}, []float64{}
	for _, id := range session.Assets {
		if a, err := s.Get(ctx, "assets", id); err == nil && a.Owner == j.UserID {
			var v struct {
				Type     string  `json:"type"`
				Duration float64 `json:"duration"` // videos and audio: measured on upload
			}
			_ = json.Unmarshal(a.Data, &v)
			typ := strings.Split(v.Type, "/")[0]
			counts[typ]++
			switch typ {
			case "video":
				seconds = append(seconds, v.Duration)
			case "audio":
				audio = append(audio, v.Duration)
			}
			if word := materialWords[typ]; word != "" {
				names[id] = word + strconv.Itoa(counts[typ])
			}
		}
	}
	// Pinned skills: the general contract and theirs; a project from before
	// pinning keeps its one skill's instruction.
	pinned := core.AgentPinned(session)
	if session.Skills != nil {
		skill = core.AgentSkill{}
		if len(pinned) == 0 {
			skill, _ = core.AgentSkillByID("general")
		}
	}
	system := core.AgentTurnPrompt(skill, pinned, j.Input.Prompt, counts, seconds, audio)
	if session.Skills != nil {
		system += core.AgentSkillsText(pinned)
	}
	system += core.AgentDirection(pinned, j.Input.Prompt, history...)
	question := core.AgentSkillQuestion(pinned, j.Input.Prompt)
	if core.AgentTextOnly(question) {
		return system + "\n【本轮仅回复文字】按要求分析、诊断或交付可复制提示词。原稿内的生成、复刻、替换是待处理的内容，不实际执行，不输出创作方案代码块。用户只要正文时省略前言和后续建议。", names
	}
	if session.Skills != nil {
		system += core.AgentNextText
	}
	if core.AgentRemakeEdit(question, counts["video"] > 0) {
		system += "\n【本轮原片编辑】本轮要用项目中的视频复刻，或替换其中的人物、商品等元素。请以编辑原片为主写方案，把确定的原视频绑定到 editVideo，优先写清保留部分和明确指定的修改，不要改成参考原片重新生成。若同时换人脸，使用 motion 并绑定目标人脸图。"
	}
	if core.AgentFaceIntent(j.Input.Prompt, counts["video"] > 0) {
		system += "\n【本轮人物替换】用户提出了替换人物的要求。如果本轮要生成或修改视频，立即按换脸方案的素材校验执行。已能从请求和素材确定角色与图片的对应时，直接按实际编号出方案。缺少明确的人脸参考或原片内容读不到且缺分镜时，只补问缺的信息。"
	}
	return system, names
}

// materialWords: how a project names its materials of each type (图片3, 音频1).
var materialWords = map[string]string{"image": "图片", "video": "视频", "audio": "音频"}
