package core

import (
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// Only the materials a plan references as @图片1 / @视频1 / @音频1 go to the
// generator, and chat models write them loosely: no @ ("以图片1中的人物"),
// a space ("@图片 1", "@ 图片1"), full-width digits (图片１) or Chinese
// numerals (图片二的背景). MarkMaterials writes those mentions inside a
// reply's plan block (```plan, or ```json carrying a prompt) as @图片N, for
// the project's own materials (have: 图片1, 视频2 …); the prose before the
// plan, and numbers the project does not have, are left as they are.
var (
	planFence = regexp.MustCompile("(?s)```(plan|json)?[ \t]*\n?(.*?)```")
	// A Chinese numeral counts only before a word that ends the name
	// (图片二的、图片三中), so 视频一定 or 图片一张 are not names; digits
	// followed by a measure word (图片2张、视频3秒) are a count, not a name, and
	// so is what a film is to be like (视频 16:9、视频1080p、视频3-5秒).
	mention = regexp.MustCompile(`(?:图片|视频|音频)\s*(?:` + pairOf + `|` + sizeOf + `)|` +
		`([@＠]+\s*)?(图片|视频|音频)[\p{Zs}\t]*(?:([0-9０-９]+)(\s*[张个幅份条段秒组套]?)|([一二三四五六七八九十]+)([中的里、，。；：）)\s"”与和及]|$))`)
)

const (
	pairOf = `(?:16\s*[:：比]\s*9|9\s*[:：比]\s*16|21\s*[:：比]\s*9|(?:1\s*[:：比]\s*1|3\s*[:：比]\s*4|4\s*[:：比]\s*3)(?:$|[^0-9０-９@＠图视音个张位名号件种分秒点.\-–—~～至到]))`
	sizeOf = `[0-9]+(?:\.[0-9]+)?(?:\s*(?:[pPkKsS](?:$|[^a-zA-Z@＠图视音])|分钟|帧|倍|fps|FPS)|\s*[-–—~～至到]\s*[0-9]+(?:\.[0-9]+)?\s*(?:秒|s))`
)

func MarkMaterials(reply string, have map[string]bool) string {
	if len(have) == 0 {
		return reply
	}
	return planFence.ReplaceAllStringFunc(reply, func(block string) string {
		parts := planFence.FindStringSubmatch(block)
		if parts[1] != "plan" && !strings.Contains(parts[2], `"prompt"`) {
			return block
		}
		return shortNames(markedFiles(block, func(name string) bool { return have[name] }), have)
	})
}

var (
	shortName = regexp.MustCompile(`([^@＠片照截插地草蓝配])图\s*([0-9]{1,2})([^0-9张幅种]|$)`)
	rowAsset  = regexp.MustCompile(`"asset"\s*:\s*"([^"]*)"`)
	oneRow    = regexp.MustCompile(`"shots"\s*:`)
)

// shortNames writes "图3" out where a plan calls its pictures so all through ("产品外观与图3、
// 图4一致"), and its rows have the same numbers: they went to nobody, or as others.
func shortNames(block string, have map[string]bool) string {
	text := block
	if at := oneRow.FindStringIndex(block); at != nil {
		text = block[:at[0]]
	}
	if len(pictureRefs(text)) > 0 || !shortName.MatchString(text) {
		return block
	}
	shown := ""
	for _, row := range rowAsset.FindAllStringSubmatch(block, -1) {
		shown += row[1] + " "
	}
	rows := pictureRefs(shown)
	name := func(text string) string {
		return shortName.ReplaceAllStringFunc(text, func(m string) string {
			g := shortName.FindStringSubmatch(m)
			if name := "图片" + strconv.Itoa(materialNumber(g[2], "")); have[name] && slices.Contains(rows, name) {
				return g[1] + "@" + name + g[3]
			}
			return m
		})
	}
	return name(name(block)) // each takes the mark behind it along: "图3、图4"
}

// markedFiles writes each file that a text names as @图片1, if there is one of that name.
func markedFiles(text string, known func(name string) bool) string {
	return mention.ReplaceAllStringFunc(canonicalFiles(text), func(m string) string {
		g := mention.FindStringSubmatch(m)
		n := materialNumber(g[3], g[5])
		if n == 0 || !known(g[2]+strconv.Itoa(n)) || g[1] == "" && strings.TrimSpace(g[4]) != "" {
			return m
		}
		return "@" + g[2] + strconv.Itoa(n) + g[4] + g[6]
	})
}

// Older chats could reference project files by name without attaching
// them. Protect explicit mentions and the plan's numbered references,
// ignoring counts and ordinary prose outside the plan.
func appendMaterialNames(names []string, text string, explicit bool) []string {
	for _, m := range mention.FindAllStringSubmatch(text, -1) {
		if m[1] == "" && (explicit || strings.TrimSpace(m[4]) != "") {
			continue
		}
		if n := materialNumber(m[3], m[5]); n > 0 && n <= MaxAgentAssets {
			names = append(names, m[2]+strconv.Itoa(n))
		}
	}
	return names
}

func AgentReferencedNames(question, reply string) []string {
	var names []string
	if strings.ContainsAny(question, "@＠") {
		names = appendMaterialNames(names, canonicalFiles(question), true)
	}
	for _, block := range planFence.FindAllStringSubmatch(reply, -1) {
		if block[1] == "plan" || strings.Contains(block[2], `"prompt"`) {
			names = appendMaterialNames(names, canonicalFiles(block[2]), false)
		}
	}
	return names
}

// materialNumber reads 3, ３ or 三 (up to 九十九); 0 when it is none.
func materialNumber(digits, chinese string) int {
	if digits != "" {
		n, err := strconv.Atoi(strings.Map(func(r rune) rune {
			if r >= '０' && r <= '９' {
				return r - '０' + '0'
			}
			return r
		}, digits))
		if err != nil {
			return 0
		}
		return n
	}
	value := map[rune]int{'一': 1, '二': 2, '三': 3, '四': 4, '五': 5, '六': 6, '七': 7, '八': 8, '九': 9}
	r := []rune(chinese)
	switch {
	case len(r) == 1 && r[0] == '十':
		return 10
	case len(r) == 1:
		return value[r[0]]
	case len(r) == 2 && r[0] == '十':
		return 10 + value[r[1]]
	case len(r) == 2 && r[1] == '十':
		return value[r[0]] * 10
	case len(r) == 3 && r[1] == '十':
		return value[r[0]]*10 + value[r[2]]
	}
	return 0
}
