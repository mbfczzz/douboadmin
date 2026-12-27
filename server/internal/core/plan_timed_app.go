package core

import (
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

// What the mini-program reads out of a plan for more than words
// (utils/agent-plan.ts): it takes the length of the film from the seconds
// that it finds in the prompt and the card (timeline), and with a prompt
// that tells seconds it sends along the shots whose seconds are not in it
// (planPrompt), and only the materials that the prompt names (sentMaterials
// in pages/agent/plan.ts). What is added to a prompt (plan_timed.go) leaves
// all of it as it was.

// summary: the mini-program takes the prompt for a summary of its shots,
// being shorter than they are together (spaces and the @ of a material's
// name, which it writes in its own way, are not counted).
func (p timedPlan) summary(prompt string) bool {
	size := 0
	for _, r := range prompt {
		if !unicode.IsSpace(r) && r != '@' && r != '＠' {
			size++
		}
	}
	for _, shot := range p.Shots {
		size -= utf8.RuneCountInString(strings.TrimSpace(shot.Scene))
	}
	return size < 0
}

// sentAlong: the mini-program sends something along with this prompt: the
// material or the line of a shot that it leaves out. What that is, and how
// it is labelled, depends on whether the prompt tells seconds, and takes room
// of its own: such a plan goes out as it always did.
func (p timedPlan) sentAlong(prompt string) bool {
	named := appendMaterialNames(nil, canonicalFiles(prompt), false)
	for _, shot := range p.Shots {
		if m := rowFile.FindStringSubmatch(canonicalFiles(shot.Asset)); m != nil && !slices.Contains(named, namedFile(m)) {
			return true
		}
		if line := readText(shot.Line, 300); line != "" && !strings.Contains(prompt, line) {
			return true
		}
	}
	return false
}

// namedFile is the material that a match of rowFile names.
func namedFile(m []string) string {
	kind := strings.TrimLeft(m[1], "@＠ \t")
	if kind == "图" {
		kind = "图片"
	}
	return kind + strconv.Itoa(materialNumber(m[2], ""))
}

// besideShots: the seconds that a row tells lie within those of the shots
// that stand in the prompt (spans; none: it may tell no seconds).
func besideShots(row string, spans [][2]float64) bool {
	for _, at := range memoryRange.FindAllStringSubmatchIndex(row, -1) {
		if from, to := rangeAt(row, at); len(spans) == 0 || from < spans[0][0] || to > spans[len(spans)-1][1] {
			return false
		}
	}
	return true
}

var (
	// oneLength is a number of seconds, and beforeLength and behindLength what
	// makes it the length of a whole video to the mini-program.
	oneLength    = regexp.MustCompile(`(?i)([0-9]{1,3})\s*(?:秒钟?|s\b)`)
	beforeLength = regexp.MustCompile(`(?:[一做拍来][个条段]|做|拍|生成|制作|时长|长度|总长|全长)(?:为|是|约|大约|大概|在)?$`)
	behindLength = regexp.MustCompile(`(?i)^\s*(?:左右)?(?:的)?[^，。！？；,.!?;\n]{0,12}?(?:视频|短片|片子|宣传片|广告|影片|vlog)`)
)

// lengthsSaid are the seconds in a text that the create page takes for the
// length of the video ("停2秒后切到广告牌", promptSeconds in
// utils/prompt-length.ts), and asks about before it makes one of another.
func lengthsSaid(text string) (said []string) {
	for _, at := range oneLength.FindAllStringSubmatchIndex(text, -1) {
		head := strings.TrimSpace(text[:at[0]])
		if !endsWithAny(head, "-", "–", "—", "~", "～", "至", "到", "前", "后", "每", "第", "末") &&
			(beforeLength.MatchString(head) || behindLength.MatchString(text[at[1]:])) {
			said = append(said, sub(text, at, 1))
		}
	}
	return said
}

var (
	singleTakes = []string{"一镜到底", "不切镜", "连续长镜头"}
	rowEdits    = regexp.MustCompile(`编辑\s*(?:[@＠]|视频)`)
	rowFile     = regexp.MustCompile(`([@＠]\s*图片?|图片|视频|音频)\s*([0-9０-９]+)`) // "视频一开始" names none
	// ownShots numbers shots in a way of the prompt's own.
	ownShots = regexp.MustCompile(`(?i)第[一二三四五六七八九十0-9]+[镜幕]|分镜\s*[0-9一二三四五六七八九十]|shot\s*[0-9]|(?m:^\s*[0-9]+\s*[.．、)）])`)
)

// joinsParts: a 【衔接】 as the one that ties a part of a drama to the part
// before: it names a first frame or a material. No row added here does.
func joinsParts(row string) bool { return strings.Contains(row, "首帧") || rowFile.MatchString(row) }

// plainRow: the row tells in words alone. What the mini-program reads out of
// a prompt for more than words is in it only where the prompt (told, with
// the shots' seconds if they stand in it) had the same before: seconds
// (besideShots), the number of a shot where it tells neither numbers nor
// seconds, a material (only what a prompt names is sent with it), a single
// take, an original to edit, a line or the time of one of the card's shots,
// the length of a video (lengthsSaid).
func (p timedPlan) plainRow(field, row, told string, spans [][2]float64) bool {
	if !besideShots(row, spans) || len(lengthsSaid(row)) > 0 || rowEdits.MatchString(row) || field == "join" && joinsParts(row) ||
		shotName.MatchString(row) && !shotName.MatchString(told) && !memoryRange.MatchString(told) ||
		containsAny(row, singleTakes...) && !containsAny(told, singleTakes...) {
		return false
	}
	named := appendMaterialNames(nil, canonicalFiles(told), false)
	for _, m := range rowFile.FindAllStringSubmatch(row, -1) {
		if !slices.Contains(named, namedFile(m)) {
			return false
		}
	}
	for _, shot := range p.Shots {
		time := readText(shot.Time, shotTimeRunes)
		if memoryRange.MatchString(time) {
			time = "" // told by its seconds
		}
		for _, text := range []string{readText(shot.Line, 300), time} {
			if text != "" && strings.Contains(row, text) && !strings.Contains(told, text) {
				return false
			}
		}
	}
	return true
}

// plainScene: what happens in a shot can stand in the prompt as a line of
// the shots listed under it: it tells in words alone, as a row does, and
// nothing that the prompt may rule out (a caption, a sticker, a watermark).
func plainScene(scene string) bool {
	return !memoryRange.MatchString(scene) && !sceneTiming.MatchString(scene) && len(lengthsSaid(scene)) == 0 && !shotName.MatchString(scene) && !strings.ContainsAny(scene, "@＠【】") &&
		!containsAny(scene, "图片", "视频", "音频", "编辑", "花字", "贴纸", "水印", "字幕") && !containsAny(scene, singleTakes...)
}
