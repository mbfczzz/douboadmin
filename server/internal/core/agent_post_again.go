package core

import (
	"maps"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"
)

// A 后期 that is done is done again with something changed: 音乐小一点,
// 字幕大一点, 不要片名了. The plan says only what changes ("base":"成片3"); the
// rest, and the sounds made for it, come from that job. So nothing is laid
// over twice, made anew or paid for again.

// Reworked are the finished 后期 a reply's plan may be done over, or under
// the words of: the ones whose sounds are to be known before it is bound.
func (r *Reel) Reworked(reply string) (videos []*ReelVideo) {
	_, fields := lastPostPlan(reply)
	if r == nil || fields == nil {
		return nil
	}
	names := []string{readText(fields["base"], 40), r.About}
	for _, c := range readPost(fields).clips {
		names = append(names, c.video)
	}
	for _, v := range append([]*ReelVideo{r.revised(fields), r.meant()}, func() (named []*ReelVideo) {
		for _, name := range names {
			named = append(named, r.find(name))
		}
		return named
	}()...) {
		if v != nil && v.Edit != nil && v.Asset != "" && !slices.Contains(videos, v) {
			videos = append(videos, v)
		}
	}
	return videos
}

// under is a plan's job as it will be taken when its one video has words
// laid on it here: done under them (post_under.go), from the videos that one
// was made of.
func (r *Reel) under(in JobInput, total float64) (JobInput, float64) {
	if len(in.Assets) != 1 {
		return in, total
	}
	v := r.of(in.Assets[0])
	if v == nil || v.Edit == nil {
		return in, total
	}
	out, ok := in.Under(v.Edit.Input, v.Sounds)
	if !ok || slices.ContainsFunc(out.Assets, func(id string) bool { return r.of(id) == nil }) {
		return in, total
	}
	seconds, err := out.Mix.Post.Check(r.lengths(out.Assets))
	if err != nil {
		return in, total
	}
	return out, seconds
}

// revised is the one a plan names, else the one whose sounds, words or logo
// it would lay a second time, cut off with a new frame, or have to repair
// away.
func (r *Reel) revised(fields map[string]any) *ReelVideo {
	done := func(v *ReelVideo) bool { return v != nil && v.Edit != nil && v.Asset != "" }
	if v := r.find(readText(fields["base"], 40)); done(v) {
		if r.overDone(v, fields) {
			return nil
		}
		return v
	}
	asked := readPost(fields)
	one := r.meant()
	for i, c := range asked.clips {
		v := one
		if c.video != "" {
			v = r.find(c.video)
		}
		if i > 0 && v != one {
			return nil
		}
		one = v
	}
	if !done(one) || r.overDone(one, fields) {
		return nil
	}
	in, p := one.Edit.Input, one.Edit.Input.Post()
	scored := in.scored()
	// Words laid on its picture then would be cut off by another frame, or burned in under what takes them off:
	// done again from the video before them, they are set in the new frame, or left out.
	worded := p.Subtitles != nil || p.Title != "" || p.Logo != nil || len(p.Texts) > 0
	if asked.ratio != "" && asked.ratio != in.Ratio && worded || asked.erase && p.Subtitles != nil && len(in.PostSteps()) > 1 ||
		(asked.flip || asked.turn != 0) && worded && in.turnsUnder(asked.flip, asked.turn) {
		return one
	}
	if asked.wantsMusic && scored || asked.narration != "" && p.Narration != "" || asked.subtitles != nil && p.Subtitles != nil || asked.title != "" && p.Title != "" ||
		asked.logo != nil && p.Logo != nil || asked.levels.Own > 0 && (scored || p.Effects != "" || p.Narration != "") ||
		asked.levels.Effects > 0 && asked.effects == "" || asked.levels.Narration > 0 && asked.narration == "" {
		return one
	}
	return nil
}

// again is the whole plan of a 后期 done once more: what it did (before), but
// for what this one says.
func (r *Reel) again(v *ReelVideo, before, said map[string]any) map[string]any {
	plan := maps.Clone(before)
	for one, other := range map[string]string{"voice": "translate", "translate": "voice"} { // never both: the one said now
		if text, _ := said[one].(string); text != "" && said[other] == nil {
			delete(plan, other)
		}
	}
	for key, now := range said {
		had := before[key]
		switch {
		case slices.Contains([]string{"base", "clips", "video", "from", "to"}, key):
		case now == nil || now == false || now == "":
			delete(plan, key)
		case now == true && had != nil: // as it was
		default:
			plan[key] = overlaid(key, had, now)
		}
	}
	cut := []any{}
	for _, c := range readPost(said).clips {
		if c.video == "" || r.find(c.video) == v {
			cut = append(cut, r.shownFrom(v.Edit.Input, c.from, c.to)...)
		} else {
			cut = append(cut, planClip(c.video, c.from, c.to))
		}
	}
	if len(cut) > 0 {
		plan["clips"] = cut
	}
	return plan
}

// overlaid lays what a plan says of one thing over what there was of it.
func overlaid(key string, had, now any) any {
	if key == "look" {
		was, _ := readLooks(had)
		if is, _ := readLooks(now); len(is) > 0 && slices.Equal(was, is) { // 再亮一点
			return strings.Join(append(is, is[0]), "、")
		}
	}
	if whole, _ := had.(string); cutShort(whole, now) {
		return had
	}
	before, _ := had.(map[string]any)
	after, _ := spelled(key, now).(map[string]any)
	if before == nil || after == nil {
		return now
	}
	after = maps.Clone(after)
	if whole, _ := before["text"].(string); cutShort(whole, after["text"]) {
		delete(after, "text")
	}
	if _, words := after["lines"].(string); words { // told as 12 行
		delete(after, "lines")
	}
	if key == "loud" {
		louderStill(before, after)
	}
	out := maps.Clone(before)
	for _, pair := range [][2]string{{"file", "note"}, {"file", "text"}, {"auto", "lines"}} { // one stands for the other
		for i, name := range pair {
			if after[name] != nil {
				delete(out, pair[1-i])
			}
		}
	}
	maps.Copy(out, after)
	return out
}

// cutShort: it is that text as how told it, cut short.
func cutShort(whole string, now any) bool {
	text, _ := now.(string)
	short := strings.TrimRight(text, "….")
	return whole != "" && short != text && utf8.RuneCountInString(short) >= howText/2 && strings.HasPrefix(whole, short)
}

// louderStill: the levels there are, said again, are 再大一点 or 再小一点.
func louderStill(before, after map[string]any) {
	for name, v := range after {
		if readLevel(v) != readLevel(before[name]) {
			return
		}
	}
	for name, v := range after {
		if level := readLevel(v); level > 1 {
			after[name] = min(trimSeconds(level*1.4), maxPostLevel)
		} else if level > 0 && level < 1 {
			after[name] = max(trimSeconds(level*0.6), minPostLevel)
		}
	}
}

// spelled is a thing in full: 旁白, music, a logo and how loud may be said in
// one word or number, and how subtitles look.
func spelled(key string, v any) any {
	part := map[string]string{"music": "note", "narration": "text", "logo": "text", "loud": "own"}[key]
	text, one := v.(string)
	if key == "subtitles" && one {
		return saidSubtitles(text)
	}
	if _, full := v.(map[string]any); full || part == "" {
		return v
	}
	if key == "logo" && pictureName(text) != "" {
		part = "file"
	}
	return map[string]any{part: v}
}

// keep has the sounds made for an earlier 后期 used again where this one,
// seconds long, asks for the same: of the same video, in the same words.
func (in *JobInput) keep(v *ReelVideo, seconds float64) {
	old, p, was := v.Edit.Input, in.Post(), v.Edit.Input.Post()
	made := map[string]string{}
	take := func(same bool, part, from string) {
		if ref := v.Sounds[from]; same && ref != "" {
			made[part] = ref
		}
	}
	take(in.Mix.AIMusic && old.Mix.AIMusic && in.Mix.MusicNote == old.Mix.MusicNote && seconds <= float64(old.Duration)+3, "music", "music")
	take(p.Narration != "" && p.Narration == was.Narration && in.Voice == old.Voice, "reading", "reading")
	for i, id := range in.Assets {
		k := slices.IndexFunc(old.Assets, func(asset string) bool { return strings.TrimPrefix(asset, "asset:") == id })
		if k < 0 {
			continue
		}
		for name, same := range map[string]bool{"effects": p.Effects != "" && p.Effects == was.Effects, "translate": p.Translate != "" && p.Translate == was.Translate,
			"separate": (p.Voice == "vocal" || p.Voice == "backing") && p.Voice == was.Voice} {
			take(same, name+"-"+strconv.Itoa(i), name+"-"+strconv.Itoa(k))
		}
	}
	if p.Made = nil; len(made) > 0 {
		p.Made = made
	}
}
