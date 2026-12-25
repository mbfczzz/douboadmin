package core

import (
	"encoding/json"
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
	Rules, ConfirmedRules      []string
	ConfirmedSubtitle          int
	Settings                   MemorySpec
	Files                      map[string]string // project label -> stable file ID, never a signed URL
	Looks                      map[string]string // project label -> what a person's photo was seen to show
	Pictures                   []string          // those this message carries, in order
	revised, replaces          bool              // see Answered
	recasts                    []RecastModel     // see OnRecasts
	Analysis, Direction, Brief string
	Pending                    bool // a turn since the last draft gave none
	Subtitle                   int
	MaterialUse
	ConfirmedUse MaterialUse
	FilmState
}

type MemoryWork struct {
	JobID, Title, Kind, Prompt, Ratio, Resolution string
	Duration                                      int
	Edit                                          string
	EditMode                                      bool   // draft offers native editing
	Recast                                        string // …made for 复刻模式, this way of it (agent_recast.go)
	SubmittedMode                                 string // only a generation job establishes the actual choice
	Part                                          int    // of the project's long drama
	Role                                          string // whom of its cast a picture draws
	FilmStart                                            // what that part goes on from
}

func planWork(j Job) MemoryWork {
	blocks := planFence.FindAllStringSubmatch(j.Result, -1)
	for i := len(blocks) - 1; i >= 0; i-- {
		var p struct {
			Title, Kind, Prompt, Ratio, Resolution, EditVideo string
			Recast                                            string
			Duration, Part, From, FromAt, Role                json.RawMessage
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
		return MemoryWork{JobID: j.ID, Title: p.Title, Kind: p.Kind, Prompt: p.Prompt, Ratio: p.Ratio, Resolution: p.Resolution, Duration: seconds, Edit: edit, EditMode: p.EditMode && edit != "", Recast: planRecast(p.Recast, p.EditMode && edit != ""),
			Part: readPart(p.Part), FilmStart: FilmStart{readText(readRaw(p.From), 64), readSeconds(readRaw(p.FromAt))}, Role: readText(readRaw(p.Role), 12)}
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
	w := MemoryWork{JobID: j.ID, Kind: in.Kind, SubmittedMode: NormalizeGenerationMode(in.Mode), Prompt: prompt, Ratio: in.Ratio, Resolution: in.Resolution, Duration: in.Duration, Part: in.Part, Recast: in.RecastMode}
	if v := videoMentions(prompt); len(v) == 1 && containsAny(prompt, "编辑@视频", "编辑 @视频") {
		w.Edit = v[0]
	}
	return w, files
}

// GeneratedWork is a finished generation as the project names its materials.
func GeneratedWork(j Job, names map[string]string) MemoryWork {
	if w, _ := confirmedWork(j, names); w.JobID != "" {
		return w
	}
	return MemoryWork{JobID: j.ID, Kind: j.Input.Kind, Ratio: j.Input.Ratio, Resolution: j.Input.Resolution, Duration: j.Input.Duration, Part: j.Input.Part}
}

func shortMemory(s string, n int) string {
	r := []rune(strings.TrimSpace(s))
	if len(r) <= n {
		return string(r)
	}
	return string(r[:n*2/3]) + "…" + string(r[len(r)-n/3:])
}

func (m AgentMemory) Active() MemoryWork {
	if m.Draft.JobID != "" {
		return m.Draft
	}
	return m.Confirmed
}

func (m AgentMemory) ForTurn(in JobInput, names map[string]string) AgentMemory {
	q := strings.TrimSpace(in.Prompt)
	if m.NewBrief(in, names) {
		return AgentMemory{}
	}
	for name, id := range m.Files {
		if names[id] != name {
			return AgentMemory{FilmState: m.FilmState}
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
	if s := in.filmStep(); s != nil && s.Frame != "" {
		m.WithoutImage = withoutPictures(q) // said of an earlier part, it does not cut this one off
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

// Observe follows one job of the project, oldest first.
func (m *AgentMemory) Observe(j Job, names map[string]string) {
	film, draft := m.FilmState, m.Draft
	m.observe(j, names)
	m.observeFilm(film, draft, j)
}

func (m *AgentMemory) observe(j Job, names map[string]string) {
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
		m.Direction, m.Pending = "", false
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
	if len(in.Assets) == 0 && sideRequest(q) || HasPostPlan(j.Result) { // 后期 changes no draft, and no rule for the next one
		m.Pending = true
		return
	}
	*m = m.ForTurn(in, names)
	if m.NewBrief(in, names) {
		m.Since = j.CreatedAt
	}
	plan, follows := planWork(j), m.Answered(j.Result).follows(q)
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
	part := plan.Part > 1 || plan.Part > 0 && m.Film != nil // a drama goes on, however its next part is asked for
	if plan.JobID != "" && m.Active().JobID != "" && !follows && !part && len(in.Assets) == 0 {
		*m = AgentMemory{Since: j.CreatedAt}
	}
	if m.Pending = plan.JobID == ""; m.Files == nil {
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
	if (plan.JobID != "" || len(in.Assets) > 0) && (m.Brief == "" || !follows || materialDetail(q) != "") {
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
		if m.Settings.fill(plan); plan.Part > 0 { // "做个3分钟的" is the whole drama's length
			m.Settings = MemorySpec{plan.Duration, plan.Ratio, plan.Resolution}
		}
		m.Draft = plan
		m.Direction = ""
	} else if len(in.Assets) > 0 {
		m.Analysis = shortMemory(j.Result, 900)
	} else if follows {
		m.Direction = shortMemory(q, 320)
		if AgentTextOnly(q) || (m.Draft.JobID == "" && m.Confirmed.JobID == "" && len(m.Files) > 0) {
			m.Direction += "\n调整稿：" + shortMemory(j.Result, 1200)
		}
	}
}
