package core

import (
	"encoding/json"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
)

// AgentMemory is a derived, server-only view of one project's successful
// conversation and confirmed work. The original jobs remain authoritative.
type AgentMemory struct {
	Since                      time.Time
	Draft, Confirmed           MemoryWork
	ConfirmedRules             []string
	ConfirmedSubtitle          int
	Settings                   MemorySpec
	Files                      map[string]string // project label -> stable file ID, never a signed URL
	Rules                      []string
	Analysis, Direction, Brief string
	Subtitle                   int
	MaterialUse
	ConfirmedUse MaterialUse
}

type MemoryWork struct {
	JobID, Title, Kind, Prompt, Ratio, Resolution string
	Duration                                      int
	Edit                                          string
	EditMode                                      bool   // draft offers native editing
	SubmittedMode                                 string // only a generation job establishes the actual choice
}

func planWork(j Job) MemoryWork {
	blocks := planFence.FindAllStringSubmatch(j.Result, -1)
	for i := len(blocks) - 1; i >= 0; i-- {
		var p struct {
			Title, Kind, Prompt, Ratio, Resolution, EditVideo string
			Duration                                          json.RawMessage
			EditMode                                          bool
		}
		if json.Unmarshal([]byte(blocks[i][2]), &p) != nil || p.Prompt == "" {
			continue
		}
		if p.Kind == "图片" {
			p.Kind = "image"
		}
		if p.Kind == "视频" || p.Kind == "" {
			p.Kind = "video"
		}
		if p.Kind != "video" && p.Kind != "image" {
			continue
		}
		p.Prompt = canonicalFiles(p.Prompt)
		seconds, _ := strconv.Atoi(strings.Trim(string(p.Duration), "\"秒 s"))
		edit := strings.TrimPrefix(p.EditVideo, "@")
		if vids := videoMentions(p.Prompt); edit == "" && len(vids) == 1 && containsAny(p.Prompt, "编辑@视频", "编辑 @视频") {
			edit = vids[0]
		}
		return MemoryWork{JobID: j.ID, Title: p.Title, Kind: p.Kind, Prompt: p.Prompt, Ratio: p.Ratio, Resolution: p.Resolution, Duration: seconds, Edit: edit, EditMode: p.EditMode && edit != ""}
	}
	return MemoryWork{}
}

// Generation jobs number only the selected files. Rebind in one pass:
// @图片1 on a confirmed generation may be @图片13 in the project.
func confirmedWork(j Job, names map[string]string) (MemoryWork, map[string]string) {
	in := j.Input
	files := map[string]string{}
	local := map[string]string{}
	counts := map[string]int{}
	for _, id := range in.Assets {
		label := names[id]
		if label == "" {
			return MemoryWork{}, nil
		}
		kind := strings.TrimRight(label, "0123456789")
		counts[kind]++
		local[kind+strconv.Itoa(counts[kind])] = label
		files[label] = id
	}
	valid := true
	prompt := mention.ReplaceAllStringFunc(canonicalFiles(in.Prompt), func(token string) string {
		m := mention.FindStringSubmatch(token)
		if m[1] == "" {
			return token
		}
		label := local[m[2]+strconv.Itoa(materialNumber(m[3], m[5]))]
		if label == "" {
			valid = false
			return token
		}
		return "@" + label + m[4] + m[6]
	})
	if !valid {
		return MemoryWork{}, nil
	}
	w := MemoryWork{JobID: j.ID, Kind: in.Kind, SubmittedMode: NormalizeGenerationMode(in.Mode), Prompt: prompt, Ratio: in.Ratio, Resolution: in.Resolution, Duration: in.Duration}
	if v := videoMentions(prompt); len(v) == 1 && containsAny(prompt, "编辑@视频", "编辑 @视频") {
		w.Edit = v[0]
	}
	return w, files
}

func shortMemory(s string, n int) string {
	r := []rune(strings.TrimSpace(s))
	if len(r) <= n {
		return string(r)
	}
	return string(r[:n*2/3]) + "…" + string(r[len(r)-n/3:])
}

var memoryFollow = regexp.MustCompile(`继续|接着|上一[条轮版次个张段]|上次|刚才|之前|上面|原片|原视频|这[条张段版个]|同一个|保持|沿用|保留|调整|修改|改为|改成|只改|换成|换掉|替换|换脸|优化|再做|再生成|再来|再拍|按.{0,14}(?:方案|改|生成|做|拍)|确认生成|按此|在此基础|就这样|出方案|直接生成|开始生成|(?:^|帮我|可以|就)(?:生成|出片|做一条|出图)(?:吧|了|一下|就行)?[。！! ]*$`)

func freshBrief(q string) bool {
	return changesSubject(q) || containsAny(q, "重新创作", "新作品", "新任务", "另做", "另拍", "清空记忆", "忘掉之前", "不用之前", "不要沿用", "从头开始", "换一个主题", "重新开始", "只用本次", "只用新图")
}

func (m AgentMemory) Active() MemoryWork {
	if m.Draft.JobID != "" {
		return m.Draft
	}
	return m.Confirmed
}

// NewMemoryBrief keeps new uploads separate unless they modify an existing work.
func NewMemoryBrief(in JobInput, names map[string]string) bool {
	q := strings.TrimSpace(in.Prompt)
	if freshBrief(instructions(q)) {
		return true
	}
	if len(in.Assets) == 0 {
		return false
	}
	if !containsAny(q, "原片", "原视频", "刚才", "上一", "之前", "替换", "换成", "换脸", "换掉", "加到", "沿用", "接着", "继续", "一起用", "原来的", "刚上传的那", "视频里", "视频中") {
		for _, label := range AgentReferencedNames(q, "") {
			for id, name := range names {
				if label == name && !slices.Contains(in.Assets, id) {
					return false
				}
			}
		}
		return true
	}
	for _, id := range in.Assets {
		if strings.HasPrefix(names[id], "视频") {
			return true
		}
	}
	return false
}

func (m AgentMemory) ForTurn(in JobInput, names map[string]string) AgentMemory {
	q := strings.TrimSpace(in.Prompt)
	if NewMemoryBrief(in, names) {
		return AgentMemory{}
	}
	for name, id := range m.Files {
		if names[id] != name {
			return AgentMemory{}
		}
	}
	if containsAny(q, "按已确认", "上次生成的", "已生成的", "上次确认") && m.Confirmed.JobID != "" {
		m.Draft = MemoryWork{}
		m.Files = map[string]string{}
		m.bindText(m.Confirmed.Prompt, names)
		m.Rules = append([]string(nil), m.ConfirmedRules...)
		m.Subtitle = m.ConfirmedSubtitle
		m.MaterialUse = m.ConfirmedUse
		m.Settings = MemorySpec{m.Confirmed.Duration, m.Confirmed.Ratio, m.Confirmed.Resolution}
		m.Direction = ""
	}
	for _, id := range in.Assets {
		m.allow(names[id])
	}
	return m
}

func (m *AgentMemory) bindText(text string, names map[string]string) {
	if m.Files == nil {
		m.Files = map[string]string{}
	}
	for _, ref := range mention.FindAllStringSubmatch(canonicalFiles(text), -1) {
		if ref[1] == "" && strings.TrimSpace(ref[4]) != "" {
			continue
		}
		label := ref[2] + strconv.Itoa(materialNumber(ref[3], ref[5]))
		for id, name := range names {
			if name == label {
				m.Files[name] = id
				break
			}
		}
	}
}

func (m *AgentMemory) Observe(j Job, names map[string]string) {
	in := j.Input
	if in.Kind == "video" || in.Kind == "image" {
		w, files := confirmedWork(j, names)
		if w.JobID == "" {
			// A new attachment from the standalone editor may not exist
			// in this project. Do not fall back to an unrelated old file.
			*m = AgentMemory{}
			return
		}
		w.Title = m.Active().Title
		m.Draft, m.Confirmed, m.Files = MemoryWork{}, w, files
		m.Direction = ""
		m.Settings = MemorySpec{w.Duration, w.Ratio, w.Resolution}
		for label := range files {
			m.allow(label)
		}
		m.ConfirmedUse = m.MaterialUse
		m.Subtitle = subtitlePreference(w.Prompt)
		if strings.Contains(w.Prompt, noSubtitlePrefix) {
			m.Subtitle = -1
		}
		m.ConfirmedRules = append([]string(nil), m.Rules...)
		m.ConfirmedSubtitle = m.Subtitle
		return
	}
	if in.Kind != "chat" || (in.Purpose != "" && in.Purpose != "agent") {
		return
	}
	q := strings.TrimSpace(in.Prompt)
	if len(in.Assets) == 0 && sideRequest(q) {
		return
	}
	*m = m.ForTurn(in, names)
	if NewMemoryBrief(in, names) {
		m.Since = j.CreatedAt
	}
	plan := planWork(j)
	// A request for a copyable prompt can be followed by "按这个生成"
	// long after the original text has left the ordinary context window.
	if plan.JobID == "" && (strings.Contains(q, "提示词") || in.AgentTurn != nil && slices.Contains(in.AgentTurn.Skills, "optimize")) &&
		!containsAny(q, "诊断", "为什么", "只检查", "只分析", "只要文案") && !containsAny(j.Result, "```plan", "回复达到长度上限") &&
		len([]rune(j.Result)) >= 50 {
		kind := m.Active().Kind
		if kind == "" && isStill(briefSubject(q)) {
			kind = "image"
		}
		plan = MemoryWork{JobID: j.ID, Kind: kind, Title: "提示词草稿", Prompt: shortMemory(j.Result, MaxPlanPromptChars)}
	}
	if plan.JobID != "" && m.Active().JobID != "" && !m.follows(q) && len(in.Assets) == 0 {
		*m = AgentMemory{Since: j.CreatedAt}
	}
	if m.Files == nil {
		m.Files = map[string]string{}
	}
	for _, id := range in.Assets {
		if name := names[id]; name != "" {
			m.Files[name] = id
		}
	}
	m.bindText(q, names)
	if old := m.Active().Kind; old != "" && plan.Kind != "" && plan.Kind != old {
		m.Settings = MemorySpec{}
	}
	m.updateRules(q)
	if (plan.JobID != "" || len(in.Assets) > 0) && (m.Brief == "" || !m.follows(q) || materialDetail(q) != "") {
		m.Brief = shortMemory(q, 480)
	}
	if plan.JobID != "" {
		before := m.Files
		m.Files = map[string]string{}
		m.bindText(plan.Prompt, names)
		m.bindText(plan.Edit, names)
		if len(m.Files) == 0 && len(in.Assets) > 0 && !containsAny(q, "不引用", "只用文字", "不带素材") {
			for _, id := range in.Assets {
				if ref := names[id]; ref != "" {
					m.Files[ref] = id
				}
			}
		}
		// Older revisions sometimes omitted the original clip. Keep a
		// unique source available without changing the stored reply.
		if plan.Kind != "image" && len(m.ofKind("视频")) == 0 {
			for ref, id := range before {
				if strings.HasPrefix(ref, "视频") {
					m.Files[ref] = id
				}
			}
		}
		m.Settings.fill(plan)
		m.Draft = plan
		m.Direction = ""
	} else if len(in.Assets) > 0 {
		m.Analysis = shortMemory(j.Result, 900)
	} else if m.follows(q) {
		m.Direction = shortMemory(q, 320)
		if AgentTextOnly(q) || (m.Draft.JobID == "" && m.Confirmed.JobID == "" && len(m.Files) > 0) {
			m.Direction += "\n调整稿：" + shortMemory(j.Result, 1200)
		}
	}
}
