package core

import (
	"encoding/json"
	"maps"
	"math"
	"slices"
	"strconv"
	"strings"
)

// A 后期 job told back as the plan that asks for it, in the fields the Agent
// writes: what it was made of, and what a change of it starts from.

func (in JobInput) scored() bool { return in.Mix != nil && (in.Mix.AIMusic || in.Mix.Music != "") }

// planOf is nil when one of its videos is gone.
func (r *Reel) planOf(in JobInput) map[string]any {
	p, plan := in.Post(), map[string]any{}
	for _, c := range p.Clips {
		if c.Asset >= len(in.Assets) || r.of(in.Assets[c.Asset]) == nil {
			return nil
		}
	}
	put := func(yes bool, key string, value any) {
		if yes {
			plan[key] = value
		}
	}
	put(true, "clips", r.shownFrom(in, 0, 0))
	put(p.Joint != "", "joint", p.Joint)
	put(p.Rate() != 1, "speed", p.Rate())
	put(in.Ratio != "", "ratio", in.Ratio)
	put(in.Ratio != "" && !p.Crop, "fit", "whole") // as an older job, and a mini-program before this, made every new frame
	put(p.Erase, "erase", true)
	put(p.Voice != "", "voice", p.Voice)
	put(p.Translate != "", "translate", p.Translate)
	put(p.Effects != "", "effects", p.Effects)
	put(p.Levels != PostLevels{}, "loud", p.Levels)
	put(p.Title != "", "titleText", p.Title)
	put(len(p.Look) > 0, "look", lookLabels(p.Look))
	put(p.Narration != "", "narration", map[string]any{"text": p.Narration, "voice": in.Voice})
	p.movesSaid(plan)
	if in.scored() {
		music := map[string]any{"volume": math.Round(in.Mix.MusicVolume * 100), "note": in.Mix.MusicNote}
		if in.Mix.Music != "" {
			music = map[string]any{"volume": music["volume"], "file": nameOf(r.Sounds, in.Mix.Music)}
		}
		plan["music"] = music
	}
	if s := p.Subtitles; s != nil {
		words := map[string]any{"auto": true}
		if len(s.Lines) > 0 {
			words = map[string]any{"lines": s.Lines}
		}
		plan["subtitles"] = withSaid(words, map[string]string{"position": s.Position, "size": s.Size, "style": in.Mix.CaptionStyle})
	}
	if l := p.Logo; l != nil {
		logo := map[string]any{"text": l.Text}
		if l.Image != "" {
			logo = map[string]any{"file": nameOf(r.Pictures, l.Image)}
		}
		plan["logo"] = withSaid(logo, map[string]string{"position": saidAs(l.Position, postWords.corner), "size": l.Size})
	}
	var fields map[string]any // numbers and lists as a model's own plan has them
	_ = json.Unmarshal(Data(plan), &fields)
	return fields
}

// withLines is a plan's subtitles with these lines.
func withLines(subtitles any, lines []PostLine) map[string]any {
	words, _ := subtitles.(map[string]any)
	if words = maps.Clone(words); words == nil {
		words = map[string]any{}
	}
	words["lines"] = lines
	return words
}

func withSaid(fields map[string]any, more map[string]string) map[string]any {
	for key, value := range more {
		if value != "" {
			fields[key] = value
		}
	}
	return fields
}

// shownFrom is what a finished 后期 shows between two of its seconds (to 0:
// its end), in clips of the videos it was made from.
func (r *Reel) shownFrom(in JobInput, from, to float64) (clips []any) {
	p, at := in.Post(), 0.0
	if to <= 0 {
		to = math.Inf(1)
	}
	if p.Reverse && (from > 0 || !math.IsInf(to, 1)) { // its seconds, from the other end
		long := r.lasts(in)
		from, to = max(long-to, 0), long-from
	}
	for i, c := range p.Clips {
		if i > 0 && p.Overlaps() {
			at -= PostOverlap
		}
		v := r.of(in.Assets[c.Asset])
		start, end := c.Span(v.Seconds)
		long := (end - start) / p.Rate()
		first, last := max(from-at, 0), min(to-at, long)
		if last-first >= p.leastClip(from <= 0 && math.IsInf(to, 1)) {
			if end = start + last*p.Rate(); last == long && c.To <= 0 {
				end = 0
			}
			clips = append(clips, planClip(v.Name, start+first*p.Rate(), end))
		}
		at += long
	}
	return clips
}

func planClip(video string, from, to float64) map[string]any {
	clip := map[string]any{"video": video}
	if from > 0 {
		clip["from"] = math.Round(from*100) / 100
	}
	if to > 0 {
		clip["to"] = math.Round(to*100) / 100
	}
	return clip
}

// of finds a video by its asset, whose length is known.
func (r *Reel) of(asset string) *ReelVideo {
	i := slices.IndexFunc(r.Videos, func(v ReelVideo) bool {
		return v.Asset != "" && v.Asset == strings.TrimPrefix(asset, "asset:") && v.Seconds > 0
	})
	if i < 0 {
		return nil
	}
	return &r.Videos[i]
}

// nameOf is what a project calls a file, its asset when it was taken out of
// the project since; storedAs reads either.
func nameOf(files map[string]string, asset string) string {
	for name, id := range files {
		if id == strings.TrimPrefix(asset, "asset:") {
			return name
		}
	}
	return asset
}

func storedAs(files map[string]string, name string) string {
	if id, ok := strings.CutPrefix(name, "asset:"); ok {
		return id
	}
	return files[name]
}

const howText = 40 // characters of a text it is told, as it begins

// how tells the Agent what a 后期 did, to change something of it. A text is
// told by how it begins: what stays need not be written again.
func (r *Reel) how(v ReelVideo) string {
	if v.Edit == nil {
		return ""
	}
	plan := r.planOf(v.Edit.Input)
	if clips, _ := plan["clips"].([]any); len(clips) == 1 && len(clips[0].(map[string]any)) == 1 {
		delete(plan, "clips") // all of it
	}
	if words, _ := plan["subtitles"].(map[string]any); words["lines"] != nil {
		lines, _ := words["lines"].([]any)
		words["lines"] = strconv.Itoa(len(lines)) + " 行"
	}
	if text := readText(plan["effects"], MaxPostNote); text != "" {
		plan["effects"] = begins(text)
	}
	if read, _ := plan["narration"].(map[string]any); read != nil {
		read["text"] = begins(readText(read["text"], MixScriptLimit))
	}
	if len(plan) == 0 {
		return ""
	}
	return "，做法 " + string(Data(plan))
}

func begins(text string) string {
	if r := []rune(text); len(r) > howText {
		return string(r[:howText]) + "…"
	}
	return text
}
