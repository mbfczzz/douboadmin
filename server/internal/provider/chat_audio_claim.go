package provider

import (
	"doubo/server/internal/core"
	"regexp"
	"strings"
	"unicode/utf8"
)

// Reference recordings reach the video model by name, never the chat model
// as sound. A requested line is a direction and not a transcript.
const (
	audioLimitNote = "录音只能作为声音参考，我听不到录音内容，无法核对原话或保证和画面同步。"
	audioGuide     = "录音只按编号和时长引用。不能说你听过、确认某句就在录音里、保证原声照搬或动作同步。用户给的台词是创作要求，不是识别结果。"
)

var (
	fileAudio      = regexp.MustCompile(`(?:@?音频\s*[0-9０-９一二三四五六七八九十]+|录音|音频文件|这段音频|你的音频|上传的音频|音频[里中])`)
	audioClaim     = regexp.MustCompile(`(?:这句|这段话|这句话|原话|台词|口播|文案|[」”])(?:话|台词|内容|本身|原本|原来|已经|确实|就|是|有|都)*在\s*(?:你(?:发|上传)的)?\s*[@＠]?(?:音频|录音)[^。！？\n]{0,12}[里中]|(?:我|已经|刚才|仔细|刚刚)(?:都|已|经|仔细|刚才|刚|完整|重新|全部|帮你)*(?:听[了过完到出清]|核对过|辨认出|识别出|听取了)|(?:音频|录音)[^，,。！？\n]{0,12}(?:里|中|原声|内容)(?:面|的|就|确实|已经|有|包含|说|讲|念|录|唱|读|这句|这段|了|到)*(?:有|包含|说|讲|唱|读|念|是|为|[：:])|(?:保证|确保|一定|完全|绝对|百分百|精准|精确|一字不差)[^，,。！？\n]{0,20}(?:同步|对齐|照搬|一字不差|复现|还原)|(?:原声|录音|原音)(?:会|能|一定|保证|完全)*(?:原样|一字不差|原封不动)`)
	uncertainAudio = regexp.MustCompile(`听不到|没(?:有)?听|不(?:会|能|敢)|无法|不保证|不能保证|没法|如果|假如|是否|[吗么？?]|你(?:说|提供|给出|写|指定)的|按你说的|希望|尽量|目标是`)
	audioQuotes    = regexp.MustCompile(`“[^”\n]*”|「[^」\n]*」|"[^"\n]*"`)
	audioSentence  = regexp.MustCompile(`(?:“[^”\n]*”|「[^」\n]*」|[^“「。！？!?\n])+[。！？!?]?`)
)

// Leave the actual plan (including quoted dialogue), and any fenced text,
// byte for byte intact. The same filter applies to visible streaming prose.
func honestAudio(text string) string {
	if !strings.Contains(text, "音频") && !strings.Contains(text, "录音") {
		return text
	}
	told := false
	fix := func(s string) string {
		if s == audioLimitNote {
			told = true
			return s
		}
		prose := audioQuotes.ReplaceAllString(s, "「」")
		if !fileAudio.MatchString(prose) || !audioClaim.MatchString(prose) || uncertainAudio.MatchString(prose) {
			return s
		}
		if told {
			return ""
		}
		told = true
		return audioLimitNote
	}
	changed := false
	chunks := strings.Split(text, "```")
	for i := 0; i < len(chunks); i += 2 {
		if fileAudio.MatchString(chunks[i]) && audioClaim.MatchString(chunks[i]) {
			clean := audioSentence.ReplaceAllStringFunc(chunks[i], fix)
			changed = changed || clean != chunks[i]
			chunks[i] = clean
		}
	}
	if !changed {
		return text
	}
	return strings.Join(chunks, "```")
}

func hasRecordings(messages []any) bool {
	if len(messages) == 0 {
		return false
	}
	system, _ := messages[0].(map[string]string)
	return system["role"] == "system" && core.AgentNamesAudio(system["content"])
}

// The app receives append-only deltas. Never replace a sentence whose first
// words have already been sent. In a project with audio, publish complete
// sentences, keeping the original text for usage, stop and recovery.
func recordingPreview(text string) string {
	head, _, complete := strings.Cut(text, "```")
	if complete {
		return honestAudio(head)
	}
	end := 0
	var closing rune
	for i, c := range head {
		if c == '\n' {
			closing = 0
		}
		if closing != 0 {
			if c == closing {
				closing = 0
			}
			continue
		}
		switch c {
		case '“':
			closing = '”'
		case '「':
			closing = '」'
		case '"':
			closing = c
		case '。', '！', '？', '!', '?', '\n':
			end = i + utf8.RuneLen(c)
		}
	}
	return honestAudio(head[:end])
}
