package core

import (
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"
)

var (
	sceneHeading = regexp.MustCompile(`镜头\s*(?:([0-9]+)|([一二三四五六七八九十]+))\s*[：:]`)
	sceneTiming  = regexp.MustCompile(`(?i)[0-9]\s*(?:秒|s)?\s*[-–—~～至到]\s*[0-9.]+\s*(?:秒|s)`)
)

// A numbered prompt is sent as-is by the app. Recover an omitted shot or
// a bare outline from its own preview. Never use the single asset thumbnail
// as the reference for an entire scene, or re-interpret an original edit.
func completeNumberedScenes(plan facePlan) string {
	p := plan.Prompt
	if len(plan.Shots) == 0 || len(plan.Shots) > 12 || sceneTiming.MatchString(p) || containsAny(p, "编辑@", "编辑 @", "一镜到底", "不切镜", "连续长镜头") {
		return p
	}
	headings := sceneHeading.FindAllStringIndex(p, -1)
	if len(headings) == 0 || len(headings) > len(plan.Shots) {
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
			if !addMissingScene(&out, plan, next) {
				return p
			}
		}
		end := len(p)
		if i+1 < len(headings) {
			end = headings[i+1][0]
		}
		body := p[h[1]:end]
		out.WriteString(label)
		switch strings.Trim(body, " ，。；.\n\r\t") {
		case "", "开场", "开场吸睛", "展示产品", "产品展示", "展示卖点", "产品特写", "细节特写", "使用场景", "结尾", "收尾定格":
			if scene := previewDetail(plan, n); scene != "" {
				body = scene + "\n"
			}
		}
		out.WriteString(body)
		next = n + 1
	}
	for ; next <= len(plan.Shots); next++ {
		if !addMissingScene(&out, plan, next) {
			return p
		}
	}
	if out.String() == p || utf8.RuneCountInString(out.String()) > MaxPlanPromptChars {
		return p
	}
	return strings.TrimSpace(out.String())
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
