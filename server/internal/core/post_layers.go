package core

import (
	"fmt"
	"slices"
	"strings"
	"unicode/utf8"
)

// What 后期 gives a finished video as a whole, however it is cut: how loud
// each of its sounds is, its colours, and a logo kept in a corner.

const (
	maxPostLooks = 3
	minPostLevel = 0.1 // times as loud
	maxPostLevel = 4
	maxLogoText  = 12
)

// PostLevels are how loud its sounds are: 1, or 0, as they are.
type PostLevels struct {
	Own       float64 `json:"own,omitempty"`
	Effects   float64 `json:"effects,omitempty"`
	Narration float64 `json:"narration,omitempty"`
}

// PostLogo stays on the picture from beginning to end.
type PostLogo struct {
	Image    string `json:"image,omitempty"`    // "asset:<id>"
	Text     string `json:"text,omitempty"`     // instead of a picture
	Position string `json:"position,omitempty"` // postCorners
	Size     string `json:"size,omitempty"`     // small, normal (""), large
}

var postCorners = []string{"", "top-left", "top-right", "bottom-left", "bottom-right"} // "": top-right

// postLook is a colour a picture can be given: as a job has it (written twice
// it is twice as strong), as the user reads it, and what else a plan calls it.
type postLook struct {
	word, label string
	said        []string
}

var postLooks = []postLook{
	{"bright", "调亮", []string{"亮"}},
	{"dark", "调暗", []string{"暗"}},
	{"vivid", "更鲜艳", []string{"鲜", "艳", "饱和"}},
	{"soft", "更柔和", []string{"柔"}},
	{"warm", "偏暖", []string{"暖"}},
	{"cool", "偏冷", []string{"冷"}},
	{"mono", "变黑白", []string{"黑白", "灰度"}},
	{"film", "电影感", []string{"电影", "胶片", "复古"}},
}

// lookLabels names colours for the user; "" is one there is none of.
func lookLabels(words []string) []string {
	labels := make([]string, len(words))
	for i, word := range words {
		if k := slices.IndexFunc(postLooks, func(l postLook) bool { return l.word == word }); k >= 0 {
			labels[i] = postLooks[k].label
		}
	}
	return labels
}

// checkLayers keeps to what there is a sound, or a corner, for.
func (p *PostEdit) checkLayers() error {
	for _, level := range []struct {
		at    *float64
		sound bool
	}{{&p.Levels.Own, p.Voice != "mute"}, {&p.Levels.Effects, p.Effects != ""}, {&p.Levels.Narration, p.Narration != ""}} {
		if *level.at == 1 || !level.sound {
			*level.at = 0
		}
		if v := *level.at; v != 0 && !(v >= minPostLevel && v <= maxPostLevel) {
			return fmt.Errorf("音量只能调到原来的 0.1 到 4 倍")
		}
	}
	if len(p.Look) > maxPostLooks || slices.Contains(lookLabels(p.Look), "") {
		return fmt.Errorf("不支持这种画面色调")
	}
	l := p.Logo
	if l == nil {
		return nil
	}
	l.Text = strings.Join(strings.Fields(l.Text), " ")
	switch {
	case (l.Image == "") == (l.Text == "") || l.Image != "" && !strings.HasPrefix(l.Image, "asset:"):
		return fmt.Errorf("请选择一张 logo 图片，或写上要显示的文字")
	case utf8.RuneCountInString(l.Text) > maxLogoText || strings.ContainsRune(l.Text, 0):
		return fmt.Errorf("角落里的文字最多 %d 字", maxLogoText)
	case !slices.Contains(postCorners, l.Position) || !slices.Contains([]string{"", "small", "normal", "large"}, l.Size):
		return fmt.Errorf("logo 的位置或大小不对")
	}
	return nil
}

// layerSteps names them, as the user reads it.
func (p PostEdit) layerSteps() (sound, picture []string) {
	for _, s := range []struct {
		name  string
		level float64
	}{{"原声", p.Levels.Own}, {"音效", p.Levels.Effects}, {"旁白", p.Levels.Narration}} {
		if s.level > 1 {
			sound = append(sound, s.name+"调大")
		} else if s.level > 0 && s.level < 1 {
			sound = append(sound, s.name+"调小")
		}
	}
	if len(p.Look) > 0 {
		looks := []string{}
		for _, label := range lookLabels(p.Look) {
			if !slices.Contains(looks, label) {
				looks = append(looks, label)
			}
		}
		picture = append(picture, "画面"+strings.Join(looks, "、"))
	}
	if p.Logo != nil {
		picture = append(picture, map[bool]string{true: "角落加字", false: "加 logo"}[p.Logo.Image == ""])
	}
	return sound, picture
}
