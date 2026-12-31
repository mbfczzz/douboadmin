package core

import (
	"encoding/json"
	"fmt"
	"strings"
	"unicode"
)

func numberedHeading(label string, n int) bool {
	m := sceneHeading.FindStringSubmatch(label)
	return m != nil && materialNumber(m[1], m[2]) == n
}

// Some replies copy the previous client's exact missing-line appendix. Only
// fold it back if every quoted line agrees, with no extra stage directions.
func withoutLineAppendix(text string, plan facePlan) string {
	if !strings.Contains(text, "\n分镜：\n") {
		return text
	}
	var tail strings.Builder
	tail.WriteString("\n分镜：")
	for i, shot := range plan.Shots {
		if line := strings.TrimSpace(shot.Line); line != "" {
			fmt.Fprintf(&tail, "\n镜头%d：台词：“%s”", i+1, line)
		}
	}
	return strings.TrimSuffix(text, tail.String())
}

// Only repair ordinary Agent cards before the client has to append an
// unlabelled 台词 list. Preserve the entire audio arrangement of mixed plans.
func bindSceneDialogue(plan facePlan, visual, request string) (string, string, map[int]string) {
	n := len(plan.Shots)
	if n == 0 || n > maxRows || visual == "" || sceneTiming.MatchString(visual) || len(videoMentions(visual)) > 0 {
		return visual, "", nil
	}
	script := strings.ReplaceAll(captionOnce(visual), noSubtitlePrefix, "")
	if hasOtherAudio(plan, request, script) {
		return visual, "", nil
	}
	brief, directions := voiceDirections(request)
	global, _ := voiceDirections(script)
	role := sceneSpeaker(brief)
	if role == "" {
		role = sceneSpeaker(global)
	}
	base := withoutLineAppendix(visual, plan)
	headings := sceneHeading.FindAllStringIndex(base, -1)
	if len(headings) == 0 && n == 1 {
		prefix := dialogueStart(base)
		headings = [][]int{{prefix, prefix}}
	} else if len(headings) != n || containsAny(visual, "连续长镜头", "一镜到底", "不切镜") {
		return visual, "", nil
	}
	var out strings.Builder
	out.WriteString(base[:headings[0][0]])
	var corrected map[int]string
	chars := 0
	for i, h := range headings {
		if h[0] != h[1] && !numberedHeading(base[h[0]:h[1]], i+1) {
			return visual, "", nil
		}
		out.WriteString(base[h[0]:h[1]])
		end := len(base)
		if i+1 < n {
			end = headings[i+1][0]
		}
		body := base[h[1]:end]
		shot := plan.Shots[i]
		line := strings.TrimSpace(shot.Line)
		if line == "" {
			out.WriteString(body)
			continue
		}
		speaker := role
		if len(shot.OnCamera) != 0 {
			var named string
			if json.Unmarshal(shot.OnCamera, &named) != nil || offScreen.MatchString(named) {
				return visual, "", nil
			}
			if speaker == "" && speakerName.MatchString(named) && named != "无" &&
				(strings.Contains(script, named) || strings.Contains(shot.Scene, named) || strings.Contains(request, named)) {
				speaker = named
			}
		}
		if speaker == "" || mention.MatchString(line) || strings.ContainsAny(line, "\n：:`") {
			return visual, "", nil
		}
		if speakerSilent(speaker, brief, directions[i+1], global, body, shot.Scene) || misplacedDialogue(base, body, line, plan) {
			return visual, "", nil
		}
		body, spoken := alignDialogue(body, line, request, speaker)
		if line != spoken {
			if corrected == nil {
				corrected = make(map[int]string)
			}
			corrected[i] = spoken
		}
		out.WriteString(inlineDialogue(body, speaker, spoken))
		for _, r := range spoken {
			if unicode.Is(unicode.Han, r) {
				chars++
			}
		}
	}
	return out.String(), dialogueTimingNote(plan, chars), corrected
}

func inlineDialogue(body, speaker, line string) string {
	quoted := quoteDialogue(line)
	cue := speaker + "在画面中开口说：" + quoted + "（嘴部可见，口型同步）"
	if strings.Contains(body, line) {
		// Never repeat existing dialogue or change its delivery.
		before, after, found := strings.Cut(body, "台词："+quoted)
		if found && (strings.TrimSpace(before) == "" || endsWithAny(strings.TrimSpace(before), "。", "，", "；")) {
			return before + cue + after
		}
		return body
	}
	scene, _, _ := strings.Cut(body, "【约束】")
	if at := linePlaceholder.FindStringSubmatchIndex(scene); at != nil && !strings.ContainsAny(scene[:at[0]], "“「『\"") {
		before := body[:at[0]]
		if before != "" && !endsWithAny(before, "，", "。", "；", " ") {
			before += "，"
		}
		return before + cue + body[at[2]:]
	}
	// Speak before a closing action (e.g. drinking soup), not over it.
	if containsAny(scene, "喝汤", "喝水", "进食", "吃饭", "转过身", "背对镜头") {
		return cue + "。说完后，" + body
	}
	return cue + "。" + body
}

// This is an estimate for the chat reply only. Do not change the user's
// duration, split a job, or put the warning into the generated video.
func dialogueTimingNote(plan facePlan, chars int) string {
	if chars == 0 {
		return ""
	}
	seconds := memoryTimeline(plan)
	if seconds == 0 {
		seconds = planSeconds(plan)
	}
	// A finished film says about 4.4 characters a second with no haste; half of
	// the warnings at 3.5 were of lines that were all said in time.
	if seconds <= 0 || chars*2 <= seconds*9 {
		return ""
	}
	need := (chars + 3) / 4
	return fmt.Sprintf("这段现场对白约%d字，正常语速约需%d秒，还要留出动作和停顿。当前%d秒可能说不完，建议加长或分段生成。", chars, need, seconds)
}
