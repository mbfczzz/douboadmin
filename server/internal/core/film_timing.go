package core

import (
	"encoding/json"
	"fmt"
	"slices"
)

func usablePart(seconds int, allowed []int) bool {
	return seconds > 0 && seconds <= MaxVideoSeconds && (len(allowed) == 0 || slices.Contains(allowed, seconds))
}

// A response can contain the correct outline but a full-length first
// card. Trust a usable outline if its sum agrees with the user's request.
func fitsFilm(parts []FilmPart, total int, allowed []int, ends []float64) bool {
	if sumParts(parts) != total {
		return false
	}
	at := 0
	for _, v := range parts {
		at += v.Seconds
		if !usablePart(v.Seconds, allowed) || len(ends) > 0 && !slices.Contains(ends, float64(at)) {
			return false
		}
	}
	return true
}

func (m AgentMemory) fitFilm(f *Film, s *FilmStep, in JobInput, total int, p *facePlan, fields map[string]json.RawMessage) (string, string) {
	q := in.Prompt
	order := requestedClips(filmText(q))
	if s.Part == 1 && m.made() == 0 && order.conflict {
		return "", "你给的段数、每段秒数和总时长对不上。请确认要保留哪一项，再出分段方案。"
	}
	if total == 0 && s.Part == 1 && m.made() == 0 && s.From == "" && order.specified() {
		if !order.fill(f.Parts, s.Lengths) {
			return "", "这版大纲无法按指定段数和每段时长制作，请核对段数和可用时长。"
		}
		total = sumParts(f.Parts)
	}
	asked := total > 0
	if total == 0 {
		if !m.SplitClock || m.Film == nil || s.Part > len(m.Film.Parts) || len(f.Parts) != len(m.Film.Parts) ||
			settingsRevision(q) || movesCuts(q) || filmShape.MatchString(q) || eachClipNamed(q) {
			return "", ""
		}
		for i := range f.Parts {
			f.Parts[i].Seconds = m.Film.Parts[i].Seconds
		}
		total = sumParts(f.Parts)
	} else {
		count := len(f.Parts)
		if n := namedClipCount(filmText(q)); n > 1 && n != count {
			return "", fmt.Sprintf("你要把 %d 秒分成 %d 段，当前大纲的段数对不上。请回复「总长 %d 秒，分 %d 段拍」重新安排。", total, n, total, n)
		}
		if count < 2 {
			return "", fmt.Sprintf("全片总长 %d 秒，这版还没有分出完整的各段。请回复「总共 %d 秒分段制作」，我会按原顺序拆分。", total, total)
		}
		ends := scriptCuts(q)
		if len(ends) == 0 && m.Active().Part == 0 {
			ends = m.Active().Cuts
		}
		if len(ends) == 0 && m.SplitClock {
			ends = m.ScriptCuts
		}
		if clockEnd(ends) != total {
			ends = nil
		}
		if !fitsFilm(f.Parts, total, s.Lengths, ends) || !order.matches(f.Parts) {
			times := order.times(total, count, s.Lengths, ends)
			if len(times) == 0 {
				return "", fmt.Sprintf("按当前模型支持的时长，%d 秒无法按原要求分成 %d 段。请调整段数或分镜时间。", total, count)
			}
			for i, n := range times {
				f.Parts[i].Seconds = n
			}
		}
	}
	sec := f.Parts[s.Part-1].Seconds
	if !usablePart(sec, s.Lengths) {
		return "", "本段的时长不在当前模型支持的范围内，请重新安排分段。"
	}
	section, issue := m.sectionOfScript(p, fields, f, s.Part)
	if issue != "" {
		return "", issue
	}
	if !section && (sec != planSeconds(*p) || memoryTimeline(*p) > 0 && memoryTimeline(*p) != sec) {
		if fixedAudio(p.Prompt) {
			return "", "这一段要和原声同步，当前分段时长对不上。请先确定原声的切点。"
		}
		if !retimePart(p, fields, sec) {
			return "", "本段的分镜时间和大纲对不上，请按原总时长重新分段。"
		}
	} else if !section && !asked {
		return "", ""
	}
	if s.Part == 1 {
		return splitSummary(f.Parts, total), ""
	}
	return fmt.Sprintf("全片共 %d 秒，第 %d 段按大纲安排为 %d 秒。", total, s.Part, sec), ""
}

// Use the same timeline transformation as the single-card editor. Never
// touch spoken words, or stretch a product specification into a shot.
func retimePart(p *facePlan, fields map[string]json.RawMessage, seconds int) bool {
	t := timelineOf(*p)
	if t.steps == 1 && t.start && len(t.at) == 2 {
		t.to = map[float64]float64{0: 0, t.last: float64(seconds)}
	}
	if t.to != nil || t.fit(seconds) {
		p.Prompt = t.within(p.Prompt)
		if len(p.Shots) > 0 {
			fields["shots"] = Data(t.shots(fields["shots"]))
		}
	} else if len(p.Shots) > 1 || t.steps > 0 {
		return false
	}
	p.Prompt = sameSpec(p.Prompt, "", seconds)
	p.Duration = Data(seconds)
	fields["duration"] = p.Duration
	return true
}
