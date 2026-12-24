package core

import (
	"slices"
	"strings"
)

// How a plan says the layers of post_layers.go: "loud":1.6, "look":"调亮",
// "logo":{"file":"图片1","position":"左上"}.

func (p *postAsked) readLayers(v map[string]any) {
	loud, _ := v["loud"].(map[string]any)
	if loud == nil {
		loud = map[string]any{"own": v["loud"]}
	}
	p.levels = PostLevels{readLevel(loud["own"]), readLevel(loud["effects"]), readLevel(loud["narration"])}
	if loud["own"] == 0.0 && p.voice == "" { // not to be heard at all
		p.voice = "mute"
	}
	p.look, p.strange = readLooks(v["look"])
	p.readLogo(v["logo"])
}

// readLevel reads 1.5, "1.5倍", "150%" and 大一点, 0 for none of them.
func readLevel(raw any) float64 {
	level := readSeconds(raw)
	switch text, _ := raw.(string); {
	case level == 0 && containsAny(text, "大", "响", "高"):
		level = 1.8
	case level == 0 && containsAny(text, "小", "轻", "低", "半"):
		level = 0.5
	case level == 0:
		return 0
	case strings.Contains(text, "%") || level > 10 && !strings.Contains(text, "倍"): // in percent; 5 is five times
		level /= 100
	}
	return min(max(level, minPostLevel), maxPostLevel)
}

// readVolume reads music's, in hundredths: 30, "30%", 0.3 told below, 小一点.
func readVolume(raw any) float64 {
	text, _ := raw.(string)
	volume := readSeconds(raw)
	switch {
	case volume > 0 || text == "" || strings.HasPrefix(text, "0"):
		return volume
	case containsAny(text, "小", "轻", "低"):
		return 15
	case containsAny(text, "大", "响", "高"):
		return 50
	}
	return 30
}

// readLooks reads "bright", ["调亮","偏暖"] or 调亮、偏暖; strange: one of them is
// no colour there is.
func readLooks(raw any) (words []string, strange bool) {
	list, _ := raw.([]any)
	if text, ok := raw.(string); ok {
		for _, one := range strings.FieldsFunc(text, func(r rune) bool { return strings.ContainsRune("、，,+和 ", r) }) {
			list = append(list, one)
		}
	}
	for _, one := range list {
		text := strings.ToLower(readText(one, 20))
		i := slices.IndexFunc(postLooks, func(l postLook) bool { return text == l.word || containsAny(text, l.said...) })
		if i < 0 {
			strange = true
		} else if len(words) < maxPostLooks {
			words = append(words, postLooks[i].word)
		}
	}
	return words, strange
}

func (p *postAsked) readLogo(raw any) {
	switch v := raw.(type) {
	case string:
		p.logo = &PostLogo{Text: readText(v, 40)}
	case bool:
		if v {
			p.logo = &PostLogo{}
		}
	case map[string]any:
		if len(v) > 0 {
			p.logo = &PostLogo{Text: readText(v["text"], 40), Position: wordFor(v["position"], postWords.corner), Size: wordFor(v["size"], postWords.size)}
			p.logoFile = pictureName(readText(v["file"], 60))
		}
	}
	if p.logo == nil {
		return
	}
	if name := pictureName(p.logo.Text); p.logoFile == "" && name != "" {
		p.logoFile = name
	}
	if p.logoFile != "" {
		p.logo.Text = ""
	}
}

// pictureName reads 图片1, @图1 or 图片 1; "" for any other words. A file no
// longer among the project's goes by its asset (nameOf).
func pictureName(text string) string {
	if strings.HasPrefix(text, "asset:") {
		return text
	}
	name := strings.TrimPrefix(canonicalFiles("@"+strings.TrimLeft(text, "@＠ ")), "@")
	if number, ok := strings.CutPrefix(name, "图片"); ok && materialNumber(number, "") > 0 {
		return name
	}
	return ""
}
