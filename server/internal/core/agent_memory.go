package core

import (
	"cmp"
	"encoding/json"
	"maps"
	"math"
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
	Timed                      bool              // the user named that length, see agent_length.go
	Files                      map[string]string // project label -> stable file ID, never a signed URL
	Looks                      map[string]string // project label -> what a person's photo was seen to show
	Pictures, Videos, Sounds   []string          // those this message carries, in order
	revised, replaces          bool              // see Answered
	fresh, back, moved         bool              // the drama was just put by, or taken up again: see hold; the last work just got another original: see rebase
	recasts                    []RecastModel     // see OnRecasts
	Analysis, Direction, Brief string
	Pending                    bool // a turn since the last draft gave none
	Subtitle                   int
	Given                      Given                   // the user's own lines for its film, see given_keep.go
	Earlier                    Given                   `json:",omitzero"`  // those of the script before that one
	Sound                      string                  `json:",omitempty"` // the voice asked for, while the user is asked for its lines (sound_wish.go)
	AskedSound                 bool                    `json:",omitempty"` // the last reply asked whether the original's sound stays
	SwapBefore                 string                  `json:",omitempty"` // a swap that has no plan yet: its words (swap_waits.go)
	Wish                       RecastWish              `json:",omitzero"`  // of 复刻模式 and what it cannot do (recast_wish.go)
	keepsSound                 bool                    // this server cannot send a video without its sound: see OnServer
	byReference                func(video string) bool // which videos a model takes by reference: see OnReference
	noSounds                   bool                    // none of the project's files is a sound: see inSound
	wholeDraft                 *Film                   // a request to make the unfilmed outline in one video, this turn only
	now                        *Given                  // those of this message
	Sent                       SentPictures
	MaterialUse
	ConfirmedUse MaterialUse
	FilmState
}

type MemoryWork struct {
	JobID, Title, Kind, Prompt, Ratio, Resolution string
	Duration                                      int
	Edit, Hurried                                 string    // the original it changes; what was said of its lines for its seconds (lines_fit.go)
	EditMode                                      bool      // draft offers native editing
	Recast, Prefer                                string    // …made for 复刻模式, this way of it (agent_recast.go); the way its card opens on
	SubmittedMode                                 string    // only a generation job establishes the actual choice
	Part                                          int       // of the project's long drama
	OldPart                                       int       `json:",omitempty"` // written on an older, misnumbered episode
	Role                                          string    // whom of its cast a picture draws
	Cuts                                          []float64 `json:",omitempty"` // the user’s shot boundaries, in seconds
	Rows                                          []PlanRow `json:",omitempty"` // as its card shows them
	Told                                          []string  `json:",omitempty"` // the lines that its plan was told beside the model's words (plan_timed.go)
	FilmStart                                               // what that part goes on from
}

func planWork(j Job) MemoryWork {
	blocks := planFence.FindAllStringSubmatch(j.Result, -1)
	for i := len(blocks) - 1; i >= 0; i-- {
		var p struct {
			Title, Kind, Prompt, Ratio, Resolution, EditVideo string
			Recast, Prefer                                    string
			Duration, Part, From, FromAt, Role, Shots         json.RawMessage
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
		plain, told := plainOf(blocks[i][2], p.Prompt) // as the model wrote it
		p.Prompt = canonicalFiles(plain)
		seconds, _ := strconv.Atoi(strings.Trim(string(p.Duration), "\"秒 s"))
		edit := strings.TrimPrefix(p.EditVideo, "@")
		if vids := videoMentions(p.Prompt); edit == "" && len(vids) == 1 && containsAny(p.Prompt, "编辑@视频", "编辑 @视频") {
			edit = vids[0]
		}
		return MemoryWork{JobID: j.ID, Title: p.Title, Kind: p.Kind, Prompt: p.Prompt, Ratio: p.Ratio, Resolution: p.Resolution, Duration: seconds, Edit: edit, EditMode: p.EditMode && edit != "", Recast: planRecast(p.Recast, p.EditMode && edit != ""), Prefer: p.Prefer,
			Part: readPart(p.Part), FilmStart: FilmStart{readText(readRaw(p.From), 64), readSeconds(readRaw(p.FromAt))}, Role: readText(readRaw(p.Role), 12), Rows: planRows(p.Shots), Told: told, Hurried: tightNote.FindString(j.Result)}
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

func (m AgentMemory) Active() MemoryWork {
	if m.Draft.JobID != "" {
		return m.Draft
	}
	return m.Confirmed
}

// Observe follows one job of the project, oldest first.
func (m *AgentMemory) Observe(j Job, names map[string]string) {
	message, sent := j.Input.Prompt, m.Sent
	if j.Input.Kind == "chat" {
		j.Input.Prompt = AsGiven(message)
		sent = sent.After(j.Input, names)
		j.Input.Prompt = sent.Named(j.Input.Prompt, names)
	}
	sent.Last = sent.Last && j.Input.Kind != "image"
	*m = m.followed(j, names)
	film, draft, was, had, earlier := m.FilmState, m.Draft, m.Active().Prompt, m.Given, m.Earlier
	m.observe(j, names)
	m.Sent, m.Given.Made = sent, m.Given.Made || j.Input.Kind == "video" && len(m.Given.Lines) > 0
	if j.Input.Kind == "chat" && (j.Input.Purpose == "" || j.Input.Purpose == "agent") {
		m.keepLines(message, planWork(j).Prompt, was)
	}
	m.Earlier = m.Given.after(had, earlier)
	m.observeFilm(film, draft, filmTurnLabels(j, names))
	m.fresh, m.back, m.moved = false, false, false
	m.wholeDraft = nil
}

func (m *AgentMemory) observe(j Job, names map[string]string) {
	in := j.Input
	if in.Kind == "video" || in.Kind == "image" {
		w, files := confirmedWork(j, names)
		if w.JobID == "" {
			// A new attachment from the standalone editor may not exist
			// in this project. Do not fall back to an unrelated old file.
			*m = AgentMemory{Wish: m.Wish.next(false)}
			return
		}
		w.Title, w.Prompt = m.Active().Title, withoutTold(w.Prompt, m.Active()) // made from the plan at hand: as the model wrote that
		m.Wish.made(w.Recast, m.Active().Recast)
		if rows := m.Active().Rows; len(rows) > 0 && int(math.Ceil(rows[len(rows)-1].To)) == w.Duration {
			w.Rows = rows
		}
		set := m.Draft.Duration > 0 && m.Draft.Duration != w.Duration // on its card
		m.Draft, m.Confirmed, m.Files = MemoryWork{}, m.timedDraft(w, ""), files
		m.Sound, m.AskedSound, m.SwapBefore = "", false, "" // nothing waits once a work is made
		m.Direction, m.Pending = "", false
		m.Timed = m.Timed || set
		m.Settings = MemorySpec{w.Duration, w.Ratio, w.Resolution}
		for label := range files {
			m.allow(label)
		}
		m.ConfirmedUse = m.MaterialUse
		m.Subtitle = captionsIn(w.Prompt)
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
		m.Pending, m.AskedSound = true, false // what was asked before it is answered by the next message only
		m.Wish.hearWay(q, m.Active().Recast != "")
		return
	}
	since, last := j.CreatedAt, m.Active()
	if !m.NewBrief(in, names) {
		since = m.Since
	}
	*m = m.forTurn(in, names)
	m.Since = since
	plan, follows := planWork(j), m.Answered(j.Result).follows(q)
	plan.Hurried = cmp.Or(plan.Hurried, last.Hurried) // said once is enough
	// A request for a copyable prompt can be followed by "按这个生成"
	// long after the original text has left the ordinary context window.
	if plan.JobID == "" && (toldAnew(q, j.Result) || (strings.Contains(q, "提示词") || in.AgentTurn != nil && slices.Contains(in.AgentTurn.Skills, "optimize")) &&
		!containsAny(q, "诊断", "为什么", "只检查", "只分析", "只要文案")) && !containsAny(j.Result, "```plan", "回复达到长度上限") &&
		len([]rune(j.Result)) >= 50 {
		kind := m.Active().Kind
		if kind == "" && isStill(briefSubject(q)) {
			kind = "image"
		}
		plan = MemoryWork{JobID: j.ID, Kind: kind, Title: "提示词草稿", Prompt: shortMemory(j.Result, MaxPlanPromptChars)}
	}
	part := plan.Part > 1 || plan.Part > 0 && m.Film != nil // a drama goes on, however its next part is asked for
	if !part && len(in.Assets) == 0 && m.anotherWork(q, plan) {
		if !saidBefore.MatchString(q) {
			since = j.CreatedAt
		}
		*m = AgentMemory{Since: since, Wish: m.Wish.next(false)}
	}
	m.noSounds = soundless(maps.Values(names))
	m.awaitSound(q, j.Result, plan.JobID != "")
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
	m.rulesWith(q, plan, !part && len(in.Assets) > 0)
	revises := last.JobID != "" && m.Active().JobID == last.JobID // 台词短一点 is no brief
	if (plan.JobID != "" || len(in.Assets) > 0) && (m.Brief == "" || !follows && !revises || materialDetail(q) != "" && !(revises && outfitWords.MatchString(q))) {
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
		if !m.Timed && plan.Kind == "video" {
			m.Settings.Duration = plan.Duration
		}
		if m.Settings.fill(plan); plan.Part > 0 { // "做个3分钟的" is the whole drama's length
			m.Settings = MemorySpec{plan.Duration, plan.Ratio, plan.Resolution}
		}
		m.Draft, m.Direction = m.timedDraft(plan, q), ""
		m.Wish.planned(plan.Recast, j.Result)
	} else if len(in.Assets) > 0 && (analysisContext(q) || len([]rune(j.Result)) > 100) { // a question of ours tells nothing of them
		m.Analysis = shortMemory(j.Result, 900)
	} else if follows {
		m.Direction = shortMemory(q, 320)
		if AgentTextOnly(q) || (m.Draft.JobID == "" && m.Confirmed.JobID == "" && len(m.Files) > 0) {
			m.Direction += "\n调整稿：" + shortMemory(j.Result, 1200)
		}
	}
}
