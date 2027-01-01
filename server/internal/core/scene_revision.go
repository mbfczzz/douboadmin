package core

import (
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
)

var (
	localPart   = regexp.MustCompile(`^(?:请|帮我|把|将|只改|只调整|修改|调整|改成|改一下|再改一下|那个|视频的)*第([一二两三四五六七八九十0-9]+)段`)
	sceneAnswer = regexp.MustCompile(`^第[一二两三四五六七八九十0-9]+段[，,：:]?([\p{Han}a-zA-Z]{1,8}?)问完(?:后|以后|之后)?[，,、]?([\p{Han}a-zA-Z]{1,8}?)(?:回答|回应|答道|答|说道|说)[：:,，]?(.{1,80})$`)
)

// The user may call one of an existing preview's rows “第一段”.
// Only do this for an ordinary draft, never an episode, a source edit,
// a separate generation request, or new materials.
func (m AgentMemory) SceneRevision(in JobInput) bool {
	w := m.Draft
	if m.Film != nil || w.JobID == "" || w.Kind != "video" || w.Edit != "" || w.Recast != "" || w.Part > 0 || len(w.Rows) < 2 ||
		len(in.Assets) != 0 || in.About != "" || in.Revises != "" || in.filmStep() != nil {
		return false
	}
	q := Compact(in.Prompt)
	if g := totalForParts.FindStringSubmatch(q); g != nil {
		return filmNumber(g[1]) >= 2 && filmNumber(g[1]) <= shownShots && filmNumber(g[2]) == w.Duration
	}
	g := localPart.FindStringSubmatch(q)
	if g == nil || len([]rune(q)) > 140 || filmNumber(g[1]) < 1 || filmNumber(g[1]) > len(w.Rows) {
		return false
	}
	text := unspoken(q)
	if containsAny(text, "分段拍", "分段做", "分段生成", "第一集", "下一集", "续集", "接着拍", "单独", "生成出来", "拍出来", "分别生成", "大纲", "第一段开始", "分开拍", "继续生成", "先拍") || filmSplit.MatchString(text) {
		return false
	}
	return containsAny(text, "问", "说", "答", "对白", "对话", "台词", "旁白", "镜头", "画面", "动作", "背景", "表情", "服装", "口播", "字幕", "机位", "运镜")
}

// A local revision can be mistaken for the beginning of a series. When
// the requested edit could not be applied to the full card, don't offer
// its first few seconds as a replacement for the entire draft.
func (m AgentMemory) TruncatedRevision(reply string, in JobInput) bool {
	w := m.Draft
	if w.JobID == "" || w.Kind != "video" || w.Edit != "" || w.Recast != "" || w.Part != 0 || w.Duration <= 0 || len(w.Rows) < 2 || m.Film != nil ||
		in.filmStep() != nil || len(in.Assets) > 0 || in.About != "" || in.Revises != "" || !strings.Contains(reply, `"part"`) {
		return false
	}
	q := scopeDirections(in.Prompt)
	if !onlyOther.MatchString(q) && !containsAny(q, "台词不变", "对白不变", "保持原台词", "保留原台词") {
		return false
	}
	p, metadata, at := lastFilmPlan(reply)
	if at == nil || readPart(metadata.Part) == 0 || planSeconds(p) <= 0 || planSeconds(p) >= w.Duration ||
		max(len(p.Shots), len(shotStarts(p.Prompt))) >= len(w.Rows) {
		return false
	}
	return !containsAny(q, "单独", "只要第", "只保留第", "只留", "截取", "删掉", "去掉这一段", "去掉第", "重拍", "分集", "分开", "分段", "拆成", "剪成") &&
		!AgentTextOnly(q) && !WantsFilm(q, MaxVideoSeconds) && !GoesOn(q, false)
}

func sceneChangeGuide(q string) string {
	if g := totalForParts.FindStringSubmatch(Compact(q)); g != nil {
		return fmt.Sprintf("保留原作的全部台词和镜头，归成 %d 段内容，共用一条 %d 秒视频。只给一张完整方案卡，不写 part 和 film。", filmNumber(g[1]), filmNumber(g[2]))
	}
	return "用户说的第几段指上一版哪一镜。只改点名的部分，其余画面、台词、人物和总时长照旧。同一回答只写一次，不拆成多条视频。"
}

// Sometimes the model has turned a local answer into a new series and
// dropped the rest of the ad. If the preceding shot already says exactly
// what was requested, preserve it, including the speaker and all other lines.
func confirmedAnswer(q string, p facePlan) bool {
	g := sceneAnswer.FindStringSubmatch(Compact(q))
	if g == nil {
		return false
	}
	n := filmNumber(localPart.FindStringSubmatch(Compact(q))[1])
	heads := shotStarts(p.Prompt)
	if n < 1 || n > len(heads) {
		return false
	}
	end := len(p.Prompt)
	if n < len(heads) {
		end = heads[n][0]
	}
	body := p.Prompt[heads[n-1][1]:end]
	quotes := dialogueQuote.FindAllStringIndex(body, -1)
	if len(quotes) < 2 {
		return false
	}
	norm := func(s string) string { return strings.ReplaceAll(s, "客户", "顾客") }
	for i, at := range quotes[1:] {
		before := quotes[i]
		start := 0
		if i > 0 {
			start = quotes[i-1][1]
		}
		question, answer := body[start:before[0]], body[before[1]:at[0]]
		if strings.Contains(norm(question), norm(g[1])) && strings.Contains(question, "问") &&
			strings.Contains(norm(answer), norm(g[2])) && spokenCue(strings.TrimRight(answer, "：: ")) && bareText(body[at[0]:at[1]]) == bareText(g[3]) {
			return true
		}
	}
	return false
}

func (m AgentMemory) KeepSingleCard(reply string, in JobInput, last func() string) string {
	if last == nil || !m.SceneRevision(in) || !planFence.MatchString(reply) {
		return reply
	}
	p, fields, at := lastFilmPlan(reply)
	if at == nil || readPart(fields.Part) == 0 && len(p.Film) == 0 {
		return reply
	}
	previous := last()
	old, _, b := lastFilmPlan(previous)
	if b == nil || old.Kind == "image" || old.EditVideo != "" || len(old.Film) > 0 || len(old.FaceReplacement) > 0 {
		return reply
	}
	head := "已按先提问、后回答的顺序保留这段对白，后面的内容和总时长不变。"
	raw := map[string]json.RawMessage{}
	if json.Unmarshal([]byte(previous[b[4]:b[5]]), &raw) != nil {
		return reply
	}
	if counts := totalForParts.FindStringSubmatch(Compact(in.Prompt)); counts != nil {
		n := filmNumber(counts[1])
		if len(old.Shots) < n {
			return "原方案的镜头不足，无法直接按要求合并。请说明每段从哪里开始。"
		}
		if len(old.Shots) > n {
			var rows []map[string]any
			if json.Unmarshal(raw["shots"], &rows) != nil {
				return reply
			}
			raw["shots"] = Data(foldRows(rows, n, old.Prompt))
			raw["folded"] = Data(true)
		}
		head = fmt.Sprintf("按一条 %d 秒的视频安排，预览分 %d 段。原来的对白和画面全部保留。", m.Draft.Duration, n)
	} else if !confirmedAnswer(in.Prompt, old) {
		return "这次是修改原方案里的一个镜头，这版只写了其中一段。请回复「保留整条视频，只改指定镜头」重新出完整方案。"
	}
	return head + "\n\n" + previous[b[0]:b[4]] + planText(raw) + previous[b[5]:b[1]]
}
