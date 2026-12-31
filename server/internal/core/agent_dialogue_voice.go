package core

import (
	"regexp"
	"strings"
)

// onCamera is an optional hint from the planner, never inferred from the shot
// thumbnail. Older plans can also explicitly name one speaker for the film.
const globalCue = `(?:^|[，。；！？,、】\n])(?:全片|全程|整段|整部片|整个视频)?`
const dialogueRole = `([男女]主角?|[男女]人|[男女]子|[男女]生|[男女]主播|主持人|主角)`
const otherVoice = `(?:旁白|画外音|画外声|内心独白|内心旁白|解说|配音)`

var (
	speakerName     = regexp.MustCompile(`^[\p{Han}A-Za-z][\p{Han}A-Za-z0-9·]{0,15}$`)
	allDialogue     = regexp.MustCompile(globalCue + `(?:(?:全部|所有)?(?:台词|对白)(?:全部|全都|均|都|只|仅|统一)?|全部|全都|均)(?:由|让)` + dialogueRole + `(?:本人|亲自|亲口|现场|开口)*(?:说|讲|念)(?:出|完|话|台词|对白)?(?:[。！？，、,；;\n]|$)`)
	onlySpeaker     = regexp.MustCompile(globalCue + `(?:只有|仅有|只让|只允许)` + dialogueRole + `(?:一人|一个人)?(?:在|能|可以)?(?:开口(?:说话|说台词)?|说话|说台词|讲话|发言)(?:[。！？，、,；;\n]|$)`)
	noVoiceOver     = regexp.MustCompile(`(?:不要|不用|禁止|不得|不许|不加|不|无|没有)(?:使用|添加|采用|安排|用|有|加)?(?:任何)?` + otherVoice + `(?:[、和或及](?:任何|其[他它]|额外的?|第三方)?` + otherVoice + `)*`)
	offScreen       = regexp.MustCompile(`(?i)` + otherVoice + `|内心\s*OS|独白|静音|(?:^|全片|全程|整段|[。！？；，、,\n])无声|(?:无|没有|不需要|不要|不用|禁止)(?:任何)?(?:人声|对白|台词)|(?:纯|仅|只有|只显示|只用)字幕|不出镜|voice[ -]?over|\bv\.?o\b`)
	silentDirection = regexp.MustCompile(`(?:全程|全片|始终|都|均)*(?:不要|不许|禁止|不得|不能|不)(?:开口|说话|讲话|发言)`)
	dialogueQuote   = regexp.MustCompile(`“[^”]*”|「[^」]*」|『[^』]*』|"[^"]*"`)
	linePlaceholder = regexp.MustCompile(`说(?:出|完)(?:第[一二三四五六七八九十0-9]+句|剩余几句|最后一句|关于[\p{Han}]{1,12}的句子)(?:台词|对白)?([，。；\s]|$)`)
)

// Separate film-wide directions from stage directions in individual shots.
// A silent opening shot must not mute the same actor in a later shot.
func voiceDirections(text string) (string, map[int]string) {
	text = instructions(text)
	headers := sceneHeading.FindAllStringIndex(text, -1)
	if len(headers) == 0 {
		return text, nil
	}
	global := text[:headers[0][0]]
	local := make(map[int]string)
	for i, h := range headers {
		end := len(text)
		if i+1 < len(headers) {
			end = headers[i+1][0]
		}
		body := text[h[1]:end]
		n := sceneHeading.FindStringSubmatch(text[h[0]:h[1]])
		index := materialNumber(n[1], n[2])
		local[index] += "\n" + body
		if _, tail, ok := strings.Cut(body, "【约束】"); ok {
			global += "\n" + tail
		}
		for _, part := range memoryClause.Split(body, -1) {
			if containsAny(part, "全片", "全程", "始终") && silentDirection.MatchString(part) {
				global += "\n" + part
			}
		}
	}
	return global, local
}

func sceneSpeaker(text string) string {
	text = strings.ReplaceAll(text, " ", "")
	var speaker string
	for _, re := range []*regexp.Regexp{allDialogue, onlySpeaker} {
		for _, match := range re.FindAllStringSubmatch(text, -1) {
			if speaker == "" {
				speaker = match[1]
			} else if speaker != match[1] && !sameDialogueRole(speaker, match[1]) {
				return ""
			}
		}
	}
	return speaker
}

// An older card can call its sole speaker both 男主角 and 男人.
func sameDialogueRole(a, b string) bool {
	for _, prefix := range []string{"男", "女"} {
		if strings.HasPrefix(a, prefix) && strings.HasPrefix(b, prefix) {
			return true
		}
	}
	return false
}

// Keep voice-over and mixed plans intact. A quoted utterance such as
// “这段旁白是谁配音的？” describes the story, not the sound mix.
func hasOtherAudio(plan facePlan, request, script string) bool {
	for _, text := range []string{request, script} {
		if offScreen.MatchString(noVoiceOver.ReplaceAllString(instructions(text), "")) {
			return true
		}
	}
	for _, shot := range plan.Shots {
		if offScreen.MatchString(noVoiceOver.ReplaceAllString(instructions(shot.Scene), "")) {
			return true
		}
		line := strings.TrimSpace(shot.Line)
		if offScreen.MatchString(line) && !strings.Contains(request, quoteDialogue(line)) {
			return true
		}
	}
	return false
}

// Explicit silence wins over a stray onCamera hint. Scope a direction to
// the named actor, so a silent listener does not mute the other actor.
func speakerSilent(speaker string, texts ...string) bool {
	for _, text := range texts {
		for _, part := range memoryClause.Split(instructions(text), -1) {
			at := silentDirection.FindStringIndex(part)
			if at == nil {
				continue
			}
			subject := strings.TrimSpace(part[:at[0]])
			if subject == "" || strings.HasSuffix(subject, speaker) ||
				endsWithAny(subject, "所有人", "全员", "两人", "两个人", "双方", "所有角色", "所有人物") {
				return true
			}
		}
	}
	return false
}
