// Package director is the Agent's plan as the chat model hands it over: fields
// it fills through a tool, in place of prose that patterns would have to read.
//
// The division of labour is the point of it. What the user means is for the
// model to say. The server checks what can be counted or looked up (files,
// seconds, the user's own words, what the video models make), tells the model
// what is wrong for it to put right, and writes the prompt and the card from
// the one set of fields, so that they cannot disagree. Nothing in here reads a
// wish out of the user's words, and nothing rewrites the model's.
package director

import (
	"slices"
	"strings"
)

// Plan is one video or picture to be made.
type Plan struct {
	// Asks: what the user has asked for and still holds, in short words of theirs.
	Asks       []string  `json:"asks,omitempty"`
	Kind       string    `json:"kind"` // video or image
	Title      string    `json:"title,omitempty"`
	Duration   int       `json:"duration,omitempty"`
	FixedTotal bool      `json:"fixed_total,omitempty"` // the user set that, and nothing but their word changes it
	FixedTimes bool      `json:"fixed_times,omitempty"` // the user set when each shot runs
	Ratio      string    `json:"ratio,omitempty"`
	Resolution string    `json:"resolution,omitempty"`
	Original   *Original `json:"original,omitempty"`
	Cast       []Role    `json:"cast,omitempty"`
	Rules      []string  `json:"rules,omitempty"`
	Captions   string    `json:"captions,omitempty"`      // laid over the picture: none, only what the shots say, or the speech
	Letters    string    `json:"captions_look,omitempty"` // how those look: 大字, 黄色, 放在上方
	Scene      string    `json:"scene,omitempty"`
	Style      string    `json:"style,omitempty"`
	Light      string    `json:"light,omitempty"`
	Color      string    `json:"color,omitempty"`
	Camera     string    `json:"camera,omitempty"`
	Sound      string    `json:"sound,omitempty"`
	Picture    string    `json:"picture,omitempty"` // of an image
	Shots      []Shot    `json:"shots,omitempty"`
	Series     *Series   `json:"series,omitempty"`
	// Work is the number of the card that this work began with: a project can
	// have several. Ours to know, and not the model's to say.
	Work int `json:"work,omitempty"`
}

// Series is a story told in several videos, made one after the other; the rest
// of the plan is its first. The others are written once the one before them is
// there to go on from, by the Agent's own way for that (provider/chat_film.go).
type Series struct {
	Title string `json:"title,omitempty"`
	Total int    `json:"total,omitempty"` // as the user said it
	Parts []Part `json:"parts"`
}

// Part is one video of a series.
type Part struct {
	Title   string `json:"title,omitempty"`
	Seconds int    `json:"seconds"`
	Story   string `json:"story"`
}

// Original is a video of the project that the work is made from.
type Original struct {
	Video   string   `json:"video"`             // 视频1
	Use     string   `json:"use"`               // change: that video with something else in it; reference: a new one after it
	For     string   `json:"for,omitempty"`     // reference: what is taken from it
	Swaps   []Swap   `json:"swaps,omitempty"`   // change: who is replaced by whom
	Changes []string `json:"changes,omitempty"` // change: everything else that is to be otherwise
	Stays   []string `json:"stays,omitempty"`   // change: what the user said is to stay; it stays anyway
	Lines   []Line   `json:"lines,omitempty"`   // change: what is said in place of its own words
	Mute    bool     `json:"mute,omitempty"`    // change: without the sound it has
	Sound   string   `json:"sound,omitempty"`   // change: what else of that is to be otherwise
	Way     string   `json:"way,omitempty"`     // recast, ref or edit, only where the user named it
}

// Swap puts the person of a picture in the place of one of the original.
type Swap struct {
	Who  string   `json:"who"`
	To   string   `json:"to"`             // 图片1, or 视频2 until a picture is cut from it…
	At   float64  `json:"-"`              // …at this second
	Keep []string `json:"keep,omitempty"` // of the original: hair, outfit, body
	// Wears is what they have on, where that is neither the picture's nor the
	// original's: 红色唐装, @图片3 那件风衣.
	Wears string `json:"wears,omitempty"`
}

// Role is somebody or something that files of the project show.
type Role struct {
	Name  string   `json:"name"`
	Files []string `json:"files,omitempty"`
	Use   string   `json:"use,omitempty"`  // what the files are taken for
	Look  string   `json:"look,omitempty"` // what they do not show
}

// Shot is one shot, in order.
type Shot struct {
	Seconds float64 `json:"seconds"`
	Picture string  `json:"picture"`
	Camera  string  `json:"camera,omitempty"`
	Lines   []Line  `json:"lines,omitempty"`
	Kept    bool    `json:"kept,omitempty"` // its seconds were asked for, see Fit

	// Of the edit at hand (Edit.Apply): it gives these seconds, and they are
	// other ones than before; and what an edit calls this shot, whose place in
	// the film may be another now.
	now, other bool
	held       bool // it is to linger, whatever the others have to give
	called     string
}

// Line is something said, to the letter.
type Line struct {
	Who     string `json:"who,omitempty"`
	Text    string `json:"text"`
	Voice   string `json:"voice,omitempty"`   // empty: with moving lips; else 旁白, 画外音 or 内心独白
	How     string `json:"how,omitempty"`     // in what manner
	Caption string `json:"caption,omitempty"` // laid under it, where that is not what is said: Chinese under an English line
}

// Files are all files of the project that the plan takes, in order.
func (p Plan) Files() (out []string) {
	add := func(list ...string) {
		for _, n := range list {
			if n != "" && !slices.Contains(out, n) {
				out = append(out, n)
			}
		}
	}
	if p.Original != nil {
		add(p.Original.Video)
		for _, s := range p.Original.Swaps {
			add(s.To)
		}
	}
	for _, r := range p.Cast {
		add(r.Files...)
	}
	add(sentAlong(p.words())...)
	return out
}

// words is all that the model wrote of the plan, for the files it names there.
func (p Plan) words() string {
	list := append([]string{p.Scene, p.Style, p.Sound, p.Picture, p.Light, p.Color, p.Camera, p.Letters}, p.Rules...)
	for _, l := range p.Lines() {
		list = append(list, l.How)
	}
	if o := p.Original; o != nil {
		list = append(append(append(list, o.For, o.Sound), tagged(strings.Join(o.Changes, "\n"))), o.Stays...) // as they are sent
		for _, s := range o.Swaps {
			list = append(list, s.Wears)
		}
	}
	for _, r := range p.Cast {
		list = append(list, r.Use, r.Look)
	}
	for _, s := range p.Shots {
		list = append(list, s.Picture, s.Camera)
	}
	return strings.Join(list, "\n")
}

// Lines are all that is said, in order.
func (p Plan) Lines() (out []Line) {
	if p.Original != nil {
		out = append(out, p.Original.Lines...)
	}
	for _, s := range p.Shots {
		out = append(out, s.Lines...)
	}
	return out
}
