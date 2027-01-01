package director

import (
	"fmt"
	"math"
	"slices"
	"strings"

	"doubo/server/internal/core"
)

// filmed fills in a video made anew: the prompt with each shot's seconds, and
// the same shots as the card shows them.
func (f Facts) filmed(p Plan, fields map[string]any) (notes []string) {
	p = p.timeless(p.Duration).lettered()
	shots, body, at, run := []map[string]any{}, []string{}, 0.0, 0.0
	for i, s := range p.Shots {
		lines, lips, away := []string{}, []string{}, []string{}
		for _, l := range s.Lines {
			if p.off(s, l) {
				l.Voice = "画外音"
			}
			if lines = append(lines, ended(p.tells(l))); !l.aloud() {
				continue
			} else if s.turnedAway(l.Who) {
				away = append(away, l.Who)
			} else {
				lips = append(lips, l.Who)
			}
		}
		run += s.Seconds
		end := math.Round(run*10) / 10 // the card and the prompt tell the same seconds
		said := strings.Join(lines, "")
		text := fmt.Sprintf("镜头%d（%s—%s秒），%s", i+1, clock(at), clock(end), ended(s.Picture)+ended(s.Camera)+said)
		if len(lips) > 0 {
			who := ""
			if len(away) > 0 { // and not of those who have their back to us
				who = strings.Join(slices.Compact(slices.Clone(lips)), "、")
			}
			text = ended(text) + who + "说话时嘴部可见，口型同步。"
			if len(lips)+len(away) < len(s.Lines) {
				text += "内心独白、旁白和画外音不张嘴。"
			}
		}
		body = append(body, text)
		r := map[string]any{"time": fmt.Sprintf("%g-%g秒", at, end), "scene": clip(ended(s.Picture)+ended(s.Camera), 400), "asset": p.shows(s), "line": ""}
		if len(s.Lines) == 1 {
			r["line"] = s.Lines[0].Text
		} else if len(lines) > 1 { // as it stands in the prompt, for the app not to add it again
			if first := strings.Index(said, "“"); first >= 0 {
				r["line"] = said[first:]
			}
		}
		if len(slices.Compact(lips)) == 1 && len(lips) == len(s.Lines) {
			r["onCamera"] = lips[0]
		}
		shots, at = append(shots, r), end
	}
	head, first := "", ""
	if p.Captions == "none" {
		first = core.NoSubtitleLine // as it is put there when the job is sent
	}
	if o := p.Original; o != nil {
		take := o.For
		if take == "" {
			take = core.ShotOrder
		}
		head = "参考@" + o.Video + "，只参考" + strings.TrimRight(marked(take), "。") + "，其余不照搬。"
	}
	fields["prompt"] = joined(append(append([]string{first, head, row("约束", p.rules()), row("主体", p.cast()), row("环境", p.Scene), row("风格", p.Style), p.onPicture()}, body...),
		row("声音", p.Sound), row("光线", p.Light), row("色彩", p.Color), row("运镜", p.Camera))...)
	fields["duration"], fields["shots"] = p.Duration, shots
	fields["light"], fields["color"], fields["camera"] = p.Light, p.Color, p.Camera
	if p.Series != nil { // as the Agent's way for dramas keeps one (core.Film): it goes on from here
		film := core.Film{Title: p.Series.Title}
		for _, r := range p.Cast {
			role := core.FilmRole{Name: r.Name, Look: r.Look}
			for _, n := range r.Files {
				if strings.HasPrefix(n, "图片") && role.Image == "" {
					role.Image = n
				}
			}
			film.Cast = append(film.Cast, role)
		}
		for _, one := range p.Series.Parts {
			film.Parts = append(film.Parts, core.FilmPart{Title: one.Title, Seconds: one.Seconds, Story: one.Story})
		}
		fields["part"], fields["film"] = 1, film
	}
	return f.pace(p)
}

// clock is a second as the card writes it: 05, 04.5.
func clock(s float64) string {
	if whole := math.Trunc(s); s == whole {
		return fmt.Sprintf("%02d", int(whole))
	}
	return fmt.Sprintf("%04.1f", s)
}

// shows is the picture a shot is shown with: that of whoever it is most about,
// of those its picture names. Who speaks counts most, then who is named first
// and how often. None, where that one has none.
func (p Plan) shows(s Shot) string {
	for _, n := range mentions(s.Picture) {
		if strings.HasPrefix(n, "图片") {
			return n
		}
	}
	first, at := "", len(s.Picture)
	for _, r := range p.Cast {
		if i := strings.Index(s.Picture, r.Name); r.Name != "" && i >= 0 && i < at {
			first, at = r.Name, i
		}
	}
	best, most := "", 0
	for _, r := range p.Cast {
		if r.Name == "" {
			continue
		}
		score := 2 * strings.Count(s.Picture, r.Name)
		if r.Name == first {
			score++
		}
		if (score > 0 || first == "") && slices.ContainsFunc(s.Lines, func(l Line) bool { return l.aloud() && l.Who == r.Name }) {
			score += 4
		}
		if score <= most {
			continue
		}
		best, most = "", score
		for _, n := range r.Files {
			if strings.HasPrefix(n, "图片") {
				best = n
				break
			}
		}
	}
	return best
}

// pace tells when there is more to say than there is time for. Whether it can
// be said is a matter of counting, so the model is not asked.
func (f Facts) pace(p Plan) []string {
	words, tight, set := 0, []string{}, p.FixedTimes || p.unhurried() // else it is the whole that is short
	for _, l := range p.Lines() {
		words += spoken(l.Text)
	}
	for i, s := range p.Shots {
		if set = set || s.holds(); float64(s.said())/hurried > s.Seconds+0.5 {
			tight = append(tight, fmt.Sprintf("镜头 %d 只有 %g 秒，要说约 %d 个字，正常要 %.0f 秒左右", i+1, s.Seconds, s.said(), math.Ceil(s.needs())))
		}
	}
	if len(tight) > 0 && set {
		return []string{"提醒：" + strings.Join(tight, "；") + "，照这个时间念不完。要重新分配时间或精简台词，说一声就改。"}
	}
	ease := p.ease()
	if p.unhurried() {
		return nil
	}
	how := "按正常语速念不完，只能赶着念"
	if float64(words)/hurried > float64(p.Duration) {
		how = "怎么赶都念不完"
	}
	longest := 0
	for _, m := range f.Makers {
		for _, d := range m.Seconds {
			longest = max(longest, d)
		}
	}
	way := fmt.Sprintf("想从容说完，可以改成 %d 秒左右。", ease)
	if longest > 0 && ease > longest {
		way = fmt.Sprintf("现在一条最长 %d 秒，想一字不少地说完，可以分成几条拍，或者精简台词。", longest)
	}
	return []string{fmt.Sprintf("提醒：台词一共约 %d 个字，正常语速要 %d 秒左右，%d 秒%s。%s", words, ease, p.Duration, how, way)}
}
