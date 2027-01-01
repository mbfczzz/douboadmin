package core

import (
	"encoding/json"
	"regexp"
	"strconv"
	"strings"
)

// A time-only request is an edit of the existing card, not a new screenplay.
// Keep it narrow: no new attachment, cut, different source, speed, or speaker.
var (
	durationOnly = regexp.MustCompile(`^(?:那就|就|请|帮我|给我|直接|把|将|这版|方案|这个|这条|它|之前的|原来的|上一版|视频|片子|成片|时长|秒数|片长|长度|整体|整个|整条|全片|总时长|总共|要|只|仅|改|改为|改成|变成|改到|缩到|调整到|缩短到|延长到|调成|做成|生成|拍成|按|控制在|设置为|：|:|参考视频)*[0-9一二两三四五六七八九十半]+(?:秒钟?|s|分钟)(?:左右|的|视频|成片|生成|就好|就行|即可|吧|方案|出片)*$`)
	keepContent  = regexp.MustCompile(`^(?:其他|其它|其余|别的|内容|台词|旁白|口播|文字|画面|素材|文案|分镜)(?:内容|部分|都|保持|全部|一字)*(?:不变|不动|不改|照旧|别动|别改|不要改|不要动)`)
	fromDuration = regexp.MustCompile(`^(?:只|仅|请|把|将|帮我|这条|整个|视频|片子|总时长|时长)*从([0-9一二两三四五六七八九十]+)秒(?:改|调|调整|缩短|延长)(?:成|为|到|至)([0-9一二两三四五六七八九十]+)秒$`)
)

// Preserve the standalone shorthand on an existing draft. The same
// interpretation must hold while retiming and when restoring settings.
func (m AgentMemory) referenceDuration(q string) int {
	if !strings.Contains(q, "参考视频") {
		return 0
	}
	return m.OnlyDuration(JobInput{Prompt: q})
}

// OnlyDuration returns the new length for an ordinary video, zero if the
// previous card cannot be used verbatim except for its times.
func (m AgentMemory) OnlyDuration(in JobInput) int {
	w := m.Active()
	if w.Kind != "video" || w.JobID == "" || w.Part != 0 || w.Edit != "" || w.Recast != "" || m.Pending || len(in.Assets) != 0 || in.About != "" || strings.ContainsAny(in.Prompt, "？?") || len(in.Prompt) > 270 {
		return 0
	}
	if seconds := m.secondsReply(in.Prompt); seconds > 0 {
		return seconds
	}
	n := 0
	for _, s := range clauses(strings.ToLower(in.Prompt)) {
		text := Compact(s)
		text = keepContent.ReplaceAllString(text, "")
		if text == "" || text == "只改时长" || text == "只改片长" {
			continue
		}
		if v := fromDuration.FindStringSubmatch(text); v != nil && n == 0 && w.Duration > 0 && filmNumber(v[1]) == w.Duration {
			n = filmNumber(v[2])
			continue
		}
		if n != 0 || !durationOnly.MatchString(text) || strings.Contains(text, "参考视频") && len(videoMentions(w.Prompt)) != 1 {
			return 0
		}
		var spec MemorySpec
		// On a draft already using exactly one reference, the standalone
		// shorthand “参考视频15秒” has always retimed that draft. Other
		// descriptions of an upload still go through outputSettings.
		if spec.adjust(strings.TrimPrefix(text, "参考视频")) != lengthNamed {
			return 0
		}
		n = spec.Duration
	}
	return n
}

// A bare number after timing a dialogue can be a new run time. Do not
// take small option numbers, a new project or an episode for seconds.
func (m AgentMemory) secondsReply(text string) int {
	n, err := strconv.Atoi(strings.TrimSpace(text))
	if err != nil || n < 10 || n > MaxVideoSeconds || m.Pending || !m.Timed || len(m.Given.Lines) < 2 {
		return 0
	}
	w := m.Active()
	if w.Kind != "video" || w.Edit != "" || w.Part != 0 || w.Duration == 0 || w.Hurried == "" {
		return 0
	}
	return n
}

// RetimeCard carries through the actual card (including its cast, camera
// and voice), then the same source checks as any other plan are run.
func (m AgentMemory) RetimeCard(previous, reply string, seconds int) string {
	p, _, b := lastFilmPlan(previous)
	if b == nil || seconds <= 0 || seconds > MaxVideoSeconds || p.Prompt == "" || p.EditVideo != "" || len(p.FaceReplacement) > 0 || !planFence.MatchString(reply) {
		return reply
	}
	fields := map[string]json.RawMessage{}
	if json.Unmarshal([]byte(previous[b[4]:b[5]]), &fields) != nil || len(fields["editPrompt"]) > 2 || len(fields["film"]) > 0 {
		return reply
	}
	if m.Draft.JobID == "" {
		// A confirmed job's references are numbered locally. Memory has the
		// project names, rebound to the files the user actually chose.
		p.Prompt = m.Confirmed.Prompt
		if p.Prompt == "" || strings.Contains(p.Prompt, subjectPriority+"将") {
			return reply
		}
		fields["ratio"], fields["resolution"] = Data(m.Confirmed.Ratio), Data(m.Confirmed.Resolution)
		fields["title"] = Data(firstText(m.Confirmed.Title, "视频方案"))
		if len(m.Confirmed.Rows) > 0 {
			var rows []map[string]string
			for _, r := range m.Confirmed.Rows {
				if r.To <= r.From {
					return reply
				}
				at := trimNumber(r.From) + "-" + trimNumber(r.To) + "秒"
				rows = append(rows, map[string]string{"time": at, "scene": r.Scene, "line": r.Line})
				p.Shots = append(p.Shots, planShot{Time: at, Scene: r.Scene, Line: r.Line})
			}
			fields["shots"] = Data(rows)
		}
	}
	t := timelineOf(p)
	if t.steps == 1 && t.start && len(t.at) == 2 {
		t.to = map[float64]float64{0: 0, t.last: float64(seconds)}
	}
	if t.to != nil || t.fit(seconds) {
		p.Prompt = t.within(p.Prompt)
		if len(p.Shots) > 0 {
			fields["shots"] = Data(t.shots(fields["shots"]))
		}
	}
	fields["kind"], fields["duration"] = Data("video"), Data(seconds)
	fields["prompt"] = Data(sameSpec(p.Prompt, "", seconds))
	return "已把上一版调到 " + strconv.Itoa(seconds) + " 秒，其他要求保持不变。\n\n```plan\n" + planText(fields) + "\n```"
}
