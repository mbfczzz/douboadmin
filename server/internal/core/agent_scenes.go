package core

import (
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"
)

// maxRows is as many shots as a plan may have before they are folded into those
// that the app takes.
const maxRows = 40

var (
	sceneHeading = regexp.MustCompile(`镜头\s*(?:([0-9]+)|([一二三四五六七八九十]+))\s*[：:]`)
	sceneTiming  = regexp.MustCompile(`(?i)[0-9]\s*(?:秒|s)?\s*[-–—~～至到]\s*[0-9.]+\s*(?:秒|s)`)
)

// A numbered prompt is sent as-is by the app. Recover an omitted shot or
// a bare outline from its own preview. Never use the single asset thumbnail
// as the reference for an entire scene, or re-interpret an original edit.
func completeNumberedScenes(plan facePlan) string {
	p := plan.Prompt
	if len(plan.Shots) == 0 || len(plan.Shots) > maxRows || sceneTiming.MatchString(p) || containsAny(p, "编辑@", "编辑 @", "一镜到底", "不切镜", "连续长镜头") {
		return p
	}
	p = withoutEchoes(p)
	headings := sceneHeading.FindAllStringIndex(p, -1)
	if len(headings) == 0 {
		return tellScenes(plan, p)
	}
	if len(headings) > len(plan.Shots) {
		return p
	}
	var out strings.Builder
	out.WriteString(p[:headings[0][0]])
	next := 1
	for i, h := range headings {
		label := p[h[0]:h[1]]
		number := sceneHeading.FindStringSubmatch(label)
		n := materialNumber(number[1], number[2])
		if n < next || n > len(plan.Shots) {
			return p
		}
		for ; next < n; next++ {
			if !sceneTold(plan, p, next) && !addMissingScene(&out, plan, next) {
				return p
			}
		}
		end := len(p)
		if i+1 < len(headings) {
			end = headings[i+1][0]
		}
		body, rest := p[h[1]:end], ""
		if i+1 == len(headings) { // what is said of all of the film stays behind the shots
			if cut := shotsEnd.FindStringIndex(body); cut != nil {
				body, rest = body[:cut[0]], body[cut[0]:]
			}
		}
		out.WriteString(label)
		switch strings.Trim(body, " ，。；.\n\r\t") {
		case "", "开场", "开场吸睛", "展示产品", "产品展示", "展示卖点", "产品特写", "细节特写", "使用场景", "结尾", "收尾定格":
			if scene := previewDetail(plan, n); scene != "" {
				body = scene + "\n"
			}
		}
		out.WriteString(body)
		next = n + 1
		if rest == "" {
			continue
		}
		for ; next <= len(plan.Shots); next++ {
			if !sceneTold(plan, p, next) && !addMissingScene(&out, plan, next) {
				return p
			}
		}
		out.WriteString(rest)
	}
	for ; next <= len(plan.Shots); next++ {
		if !sceneTold(plan, p, next) && !addMissingScene(&out, plan, next) {
			return p
		}
	}
	if out.String() == p || utf8.RuneCountInString(out.String()) > MaxPlanPromptChars {
		return p
	}
	return strings.TrimSpace(out.String())
}

// sceneTold: the prompt tells of a row in another shot of its, by its line or
// by most of what happens in it.
func sceneTold(plan facePlan, prompt string, n int) bool {
	shot := plan.Shots[n-1]
	return pieceAt(prompt, shot.Line) != nil || pairsIn(shot.Scene, prompt) >= 0.4
}

// withoutEchoes is a prompt without the shots behind what is said of all of the
// film that only tell again what one before did.
func withoutEchoes(prompt string) string {
	headings := sceneHeading.FindAllStringIndex(prompt, -1)
	for i := len(headings) - 1; i > 0; i-- {
		from, body := headings[i][0], prompt[headings[i][1]:]
		if shotsEnd.FindStringIndex(prompt[headings[i-1][1]:from]) == nil || pairsIn(body, prompt[:from]) < 0.4 ||
			slices.ContainsFunc(dialogueQuote.FindAllString(body, -1), func(quote string) bool { return !says(prompt[:from], quote) }) {
			break
		}
		prompt = strings.TrimRight(prompt[:from], "，, \n")
	}
	return prompt
}

// tellScenes adds the shots to a prompt that tells none of them, as the app
// does with a summary.
func tellScenes(plan facePlan, prompt string) string {
	if len(videoMentions(prompt)) > 0 { // which has them
		return prompt
	}
	told, all := 0.0, 0
	var out strings.Builder
	for i, shot := range plan.Shots {
		scene := strings.TrimSpace(shot.Scene)
		if scene == "" || sceneHeading.MatchString(scene) || sceneTiming.MatchString(scene) || containsAny(scene, "花字", "贴纸", "水印") ||
			slices.ContainsFunc(mention.FindAllString(scene, -1), func(ref string) bool { return !strings.Contains(prompt, ref) }) {
			return prompt
		}
		told += pairsIn(scene, prompt)
		all += utf8.RuneCountInString(scene)
		out.WriteString("\n镜头" + strconv.Itoa(i+1) + "：" + scene)
	}
	if n := len(plan.Shots); n < 2 || told/float64(n) > 0.35 || utf8.RuneCountInString(prompt) >= all && told/float64(n) > 0.2 {
		return prompt
	}
	if at := strings.Index(prompt, "【约束】"); at > 0 {
		return strings.TrimRight(prompt[:at], "\n ") + out.String() + "\n" + prompt[at:]
	}
	return strings.TrimRight(prompt, "\n ") + out.String()
}

func addMissingScene(out *strings.Builder, plan facePlan, n int) bool {
	scene := previewDetail(plan, n)
	if scene == "" {
		return false
	}
	out.WriteString("\n镜头" + strconv.Itoa(n) + "：" + scene + "\n")
	return true
}

func previewDetail(plan facePlan, n int) string {
	scene := strings.TrimSpace(plan.Shots[n-1].Scene)
	if scene == "" || strings.Contains(plan.Prompt, scene) || sceneHeading.MatchString(scene) || sceneTiming.MatchString(scene) ||
		mention.MatchString(scene) || containsAny(scene, "字幕", "花字", "贴纸", "水印") {
		return ""
	}
	return scene
}
