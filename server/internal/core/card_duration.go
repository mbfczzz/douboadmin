package core

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"unicode/utf8"
)

// The limit is for the models on sale that take this card's materials.
// A long text-only model cannot justify a long video made from pictures.
func cardLengths(p facePlan, models []Model) []int {
	images := len(pictureRefs(p.Prompt))
	audio := strings.Contains(p.Prompt, "@音频")
	var lengths []int
	for _, m := range models {
		if !m.Usable() || m.Kind != "video" || m.EditOnly() || len(m.Durations) == 0 ||
			m.Settings.PromptLimit("video") < utf8.RuneCountInString(p.Prompt) {
			continue
		}
		all := len(m.Modes) == 0 || slices.Contains(m.Modes, "omni_ref")
		takes := func(kind string, count int) bool {
			allowed, set := m.Settings.OmniReferences[kind]
			limit := m.Settings.RefLimits["omniRef."+kind+"Count"]
			return all && (!set || allowed) && (limit == 0 || float64(count) <= limit) && slices.Contains(m.ReferenceTypes, kind)
		}
		if audio && !takes("audio", 1) || images == 0 && !audio && len(m.Modes) > 0 && !slices.Contains(m.Modes, "t2v") {
			continue
		}
		if images > 0 && !takes("image", images) {
			stills := images == 1 && slices.Contains(m.Modes, "i2v") || images == 2 && slices.Contains(m.Modes, "keyframe")
			if audio || !stills || !slices.Contains(m.ReferenceTypes, "image") {
				continue
			}
		}
		for _, n := range m.Durations {
			if n > 0 && n <= MaxVideoSeconds {
				lengths = append(lengths, n)
			}
		}
	}
	return lengths
}

// Bound a single scripted clip before the final pace and preview checks.
// Never retime a source edit, an episode, or an audio-synchronised take.
func (m AgentMemory) CardDuration(reply string, in JobInput, models []Model) string {
	p, info, at := lastFilmPlan(reply)
	if at == nil || in.filmStep() != nil || p.Prompt == "" || p.Kind == "image" || p.Kind == "图片" ||
		readPart(info.Part) != 0 || p.EditVideo != "" || len(p.FaceReplacement) != 0 || len(videoMentions(p.Prompt)) != 0 {
		return reply
	}
	n := planSeconds(p)
	if n == 0 {
		n = memoryTimeline(p)
	}
	if n <= 0 || hanIn(p.Prompt) == 0 {
		return reply
	}
	var spec MemorySpec
	target := n
	if spec.adjust(AsGiven(in.Prompt)) == lengthNamed && spec.Duration > 0 {
		target = spec.Duration
	}
	lengths := cardLengths(p, models)
	if len(lengths) == 0 {
		return reply
	}
	longest := slices.Max(lengths)
	if n <= longest && (target == n || target <= longest && !slices.Contains(lengths, target)) {
		return reply
	}
	seconds := min(target, longest)
	if !slices.Contains(lengths, seconds) {
		seconds = 0
		for _, d := range lengths {
			if d <= target {
				seconds = max(seconds, d)
			}
		}
		if seconds == 0 {
			return fmt.Sprintf("按当前素材，单条视频不支持 %d 秒，请换一个时长。", target)
		}
	}
	if seconds == n {
		return reply
	}
	if fixedAudio(p.Prompt) || len(scriptCuts(in.Prompt)) > 0 {
		if n > longest {
			return fmt.Sprintf("按当前素材，一条视频最长 %d 秒。原时间轴需要 %d 秒，请分段生成，或先调整时长。", longest, n)
		}
		return reply
	}
	fields := map[string]json.RawMessage{}
	if json.Unmarshal([]byte(reply[at[4]:at[5]]), &fields) != nil {
		return reply
	}
	clock := timelineOf(p)
	if clock.steps == 1 && clock.start && len(clock.at) == 2 {
		clock.to = map[float64]float64{0: 0, clock.last: float64(seconds)}
	}
	if clock.to != nil || clock.fit(seconds) {
		p.Prompt = clock.within(p.Prompt)
		if len(p.Shots) != 0 {
			fields["shots"] = Data(clock.shots(fields["shots"]))
		}
	}
	p.Duration = Data(seconds)
	fields["duration"] = p.Duration
	fields["prompt"] = Data(sameSpec(p.Prompt, "", seconds))
	head := fmt.Sprintf("已按你要求的 %d 秒安排分镜。", seconds)
	if target > longest {
		head = fmt.Sprintf("按当前素材，单条视频最长 %d 秒，已按这个时长重新安排分镜。", longest)
	} else if target != seconds {
		head = fmt.Sprintf("按当前素材，单条视频不支持 %d 秒，已按 %d 秒重新安排分镜。", target, seconds)
	}
	if note := dialogueTimingNote(facePlan{Duration: p.Duration}, hanIn(p.Prompt)); note != "" {
		head += "\n\n" + note
	}
	return head + "\n\n" + reply[at[0]:at[4]] + planText(fields) + reply[at[5]:]
}
