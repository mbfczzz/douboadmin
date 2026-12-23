package hotvideo

import (
	"doubo/server/internal/core"
	"doubo/server/internal/vision"
	"fmt"
	"regexp"
	"sort"
	"strings"
)

// 生成同款's description, built from the breakdown with no chat model (no
// extra charge or wait). With swaps the user's pictures take the subjects'
// places in every shot they are in, and the original's video only lends its
// pacing and camera work: a description that still describes the original
// people next to their full video makes the model copy them.

// Look is optional server-side context: a product's description, or the
// note kept on a person's photo (core.EditInstructions.SetLook).
type Swap struct {
	Name    string `json:"name"`
	Picture int    `json:"picture"`
	Look    string `json:"-"`
}

// Original is what the remake task keeps about the video, and Request what
// the user asked with it (their words, the materials numbered as sent).
type Original struct {
	Title, Text string
	Duration    float64
	Request     string
}

func RemakePrompt(b *vision.Breakdown, o Original, seconds, limit, images int, swaps []Swap) string {
	prompt, _ := CheckedRemakePrompt(b, o, seconds, limit, images, swaps)
	return prompt
}

// CheckedRemakePrompt lets the API distinguish a conflicting selection
// from a model length limit instead of reporting both as a size problem.
func CheckedRemakePrompt(b *vision.Breakdown, o Original, seconds, limit, images int, swaps []Swap) (string, error) {
	swaps, err := uniqueSwaps(swaps)
	if err != nil {
		return "", err
	}
	instructions, err := swapInstructions(b, images, swaps, o.Request)
	if err != nil {
		return "", err
	}
	if instructions.HasPeople() {
		return instructions.PersonPrompt(true, limit)
	}
	return scenePrompt(b, o, seconds, limit, images, swaps), nil
}

// scenePrompt: ordinary remakes and product swaps, the rows above the
// original's shots (see scene). Short limits keep the compact swap head.
func scenePrompt(b *vision.Breakdown, o Original, seconds, limit, images int, swaps []Swap) string {
	var req core.EditInstructions
	req.Request(o.Request)
	caption := ""
	if req.NoCaptions { // the line clients toggle stays last
		caption = "\n" + core.RemoveCaptionLine
		if limit > 0 {
			limit = max(1, limit-runes(caption))
		}
	}
	lock := images > 0 || len(swaps) > 0
	compact := func() string {
		head := strings.TrimSuffix(compactSwapHead(b, seconds, swaps), "\n分镜：")
		if kept := req.SoundKept(); kept == core.RemakeOriginalAudio {
			head += kept
		}
		if notes := req.Notes; len(notes) > 0 {
			head += "补充要求：" + strings.Join(notes, "；") + "。"
		}
		return head
	}
	head := sceneFor(b, seconds, images, swaps).head(req)
	if b == nil || len(b.Shots) == 0 { // no breakdown: the video itself, and what its caption says
		if limit > 0 && runes(head) > limit && len(swaps) > 0 {
			head = compact()
		}
		if limit > 0 && runes(head) > limit && lock {
			return ""
		}
		head += "\n【动作】画面内容、人物动作和场景以@视频1为准，按它的镜头顺序复刻。"
		if title := strings.TrimSpace(o.Title); title != "" && title != UploadTitle {
			head += "视频主题：" + title
		}
		if text := cut(strings.TrimSpace(o.Text), 300); text != "" {
			head += "\n原视频文案：" + text
		}
		return cut(head, limit) + caption
	}
	// The breakdown's hook is analysis (why it works); the first shots carry
	// what the opening shows.
	head += "\n【动作】分镜："
	list := beats(b.Shots, o.Duration, seconds, swapper(b, swaps))
	if limit > 0 && len(swaps) > 0 {
		minimum := runes(renderBeats("", list, 4))
		if runes(head)+minimum > limit {
			head = compact() + "\n分镜："
		}
	}
	if limit > 0 && runes(head) > limit && lock {
		return ""
	}
	return fitBeats(head, list, limit) + caption
}

// Unknown reports a swap naming no subject of the breakdown (one read
// before the breakdown changed): the page must load the subjects again.
func Unknown(b *vision.Breakdown, swaps []Swap) bool {
	for _, s := range swaps {
		known := false
		if b != nil {
			for _, subject := range b.Subjects {
				known = known || subject.Name == s.Name
			}
		}
		if !known {
			return true
		}
	}
	return false
}

// "@图片1中的人物", by what the subject is.
func pictureOf(b *vision.Breakdown, s Swap) string {
	what := "主体"
	if b != nil {
		for _, subject := range b.Subjects {
			if subject.Name == s.Name && subject.Kind == "person" {
				what = "人物"
			} else if subject.Name == s.Name && subject.Kind == "product" {
				what = "商品"
			}
		}
	}
	return fmt.Sprintf("@图片%d中的%s", s.Picture, what)
}

// swapper writes the picture wherever a shot names a replaced subject.
// v3 breakdowns mark the names (【眼镜女生】): then only the marks are
// replaced, kept ones lose their brackets, and plain words ("女生宿舍") are
// never hit.
// Older text without marks is matched by name: every subject's name takes
// part, longest first (kept ones as they are), so a swapped "主角" is not
// found inside a kept "男主角"; one-character names are not replaced.
func swapper(b *vision.Breakdown, swaps []Swap) func(string) string {
	to := map[string]string{}
	if b != nil {
		for _, subject := range b.Subjects {
			to[subject.Name] = subject.Name
		}
	}
	for _, s := range swaps {
		to[s.Name] = pictureOf(b, s)
	}
	marked, plain := []string{}, []string{}
	for _, name := range sortedNames(to) {
		marked = append(marked, "【"+name+"】", to[name])
		if runes(name) >= 2 {
			plain = append(plain, name, to[name])
		}
	}
	if b != nil && usesMarks(b.Shots) {
		return oneItem(strings.NewReplacer(append(marked, "【", "", "】", "")...).Replace)
	}
	return oneItem(strings.NewReplacer(plain...).Replace)
}

// ordinal is "第三套" right before a picture's product: the original showed
// several (an outfit-change video), the remake shows the one in the picture.
var ordinal = regexp.MustCompile(`第[一二三四五六七八九十百0-9]+[套件款身个]\s*(@图片\d+中的(?:商品|主体))`)

// oneItem drops such ordinals once the names are replaced, so no shot asks
// for "第十套" of a single item (which sends the model back to @视频1's).
func oneItem(put func(string) string) func(string) string {
	return func(text string) string { return ordinal.ReplaceAllString(put(text), "$1") }
}

// usesMarks: the breakdown writes its subjects as 【name】 (v3).
func usesMarks(shots []vision.Shot) bool {
	for _, s := range shots {
		if strings.Contains(s.Scene+s.Action+s.Camera, "【") {
			return true
		}
	}
	return false
}

// sortedNames: longest first, then in order (a stable replacement).
func sortedNames(to map[string]string) []string {
	names := make([]string, 0, len(to))
	for name := range to {
		names = append(names, name)
	}
	sort.Slice(names, func(i, j int) bool {
		if runes(names[i]) != runes(names[j]) {
			return runes(names[i]) > runes(names[j])
		}
		return names[i] < names[j]
	})
	return names
}

// sentence ends the text with exactly one 。.
func sentence(s string) string {
	return strings.TrimRight(strings.TrimSpace(s), "。.！!；;，, ") + "。"
}

func cut(s string, limit int) string {
	if r := []rune(s); limit > 0 && len(r) > limit {
		return string(r[:limit])
	}
	return s
}
