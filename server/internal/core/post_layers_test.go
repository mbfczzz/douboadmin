package core

import (
	"math"
	"slices"
	"strings"
	"testing"
)

func TestTheLayersOfAPostEditAreChecked(t *testing.T) {
	p := PostEdit{Clips: []PostClip{{}}, Voice: "mute", Levels: PostLevels{Own: 2, Effects: 0.5, Narration: 1}, Narration: "很久以前", Look: []string{"bright", "bright", "warm"},
		Logo: &PostLogo{Text: " 小王  奶茶 ", Position: "bottom-left"}}
	if _, err := p.Check([]float64{15}); err != nil || p.Levels != (PostLevels{}) || p.Logo.Text != "小王 奶茶" { // nothing to be louder
		t.Fatalf("%v %+v %+v", err, p.Levels, p.Logo)
	}
	p.Voice, p.Effects, p.Levels = "", "雨声", PostLevels{Own: 1.5, Effects: 0.5}
	in := postInput(p, "a")
	if got := strings.Join(in.PostSteps(), "，"); got != "配音效，旁白，原声调大，音效调小，画面调亮、偏暖，角落加字" {
		t.Error(got)
	}
	if got := in.Mix.Words(); !slices.Contains(got, "小王 奶茶") {
		t.Error("the words in the corner are checked like the others", got)
	}
	copied := p.Clone()
	copied.Look[0], copied.Logo.Text = "dark", "别人"
	if p.Look[0] != "bright" || p.Logo.Text == "别人" {
		t.Error("the copy shares them")
	}
	for name, change := range map[string]func(*PostEdit){
		"too loud":        func(p *PostEdit) { p.Levels.Own = 9 },
		"below nothing":   func(p *PostEdit) { p.Levels.Own = -1 },
		"no number":       func(p *PostEdit) { p.Levels.Own = math.NaN() },
		"no such colour":  func(p *PostEdit) { p.Look = []string{"neon"} },
		"too many":        func(p *PostEdit) { p.Look = slices.Repeat([]string{"warm"}, 4) },
		"an empty logo":   func(p *PostEdit) { p.Logo = &PostLogo{} },
		"two logos":       func(p *PostEdit) { p.Logo = &PostLogo{Image: "asset:x", Text: "店"} },
		"a picture's url": func(p *PostEdit) { p.Logo = &PostLogo{Image: "https://x.test/a.png"} },
		"long words":      func(p *PostEdit) { p.Logo = &PostLogo{Text: strings.Repeat("字", 13)} },
		"in the middle":   func(p *PostEdit) { p.Logo = &PostLogo{Text: "店", Position: "middle"} },
		"huge":            func(p *PostEdit) { p.Logo = &PostLogo{Text: "店", Size: "huge"} },
	} {
		bad := p.Clone()
		if change(bad); bad != nil {
			if _, err := bad.Check([]float64{15}); err == nil {
				t.Error("accepted", name)
			}
		}
	}
}

func TestTheSoundsOfAPostEditAreNamed(t *testing.T) {
	p := PostEdit{Translate: "英语", Effects: "雨声", Narration: "很久以前"}
	if got := strings.Join(p.SoundParts(2, true), " "); got != "translate-0 effects-0 translate-1 effects-1 music reading" {
		t.Error(got)
	}
	if got := (PostEdit{Voice: "mute", Erase: true}).SoundParts(2, false); len(got) != 0 {
		t.Error(got)
	}
}
