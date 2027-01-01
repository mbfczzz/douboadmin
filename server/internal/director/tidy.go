package director

import (
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// Tidy brings what a model writes in more than one way into one: @图片1 and
// 图片 1, 竖屏 for 9:16, a line in quotes of its own.
func (p Plan) Tidy() Plan {
	p.Kind = map[bool]string{true: "image", false: "video"}[p.Kind == "image" || p.Kind == "图片"]
	p.Title = clip(strings.TrimSpace(strings.NewReplacer("《", "", "》", "").Replace(p.Title)), 16)
	p.Ratio, p.Resolution = ratioOf(p.Ratio), resolutionOf(p.Resolution, p.Kind)
	p.Cast, p.Shots = slices.Clone(p.Cast), slices.Clone(p.Shots)
	for i := range p.Cast {
		r := &p.Cast[i]
		if r.Files = names(r.Files); strings.TrimSpace(r.Name) == "" && len(r.Files) > 0 {
			r.Name = "主体"
		}
	}
	p.Cast = slices.DeleteFunc(p.Cast, func(r Role) bool { return strings.TrimSpace(r.Name) == "" })
	if p.Original != nil {
		o := *p.Original
		o.Video, o.Swaps = name(o.Video), slices.Clone(o.Swaps)
		for i := range o.Swaps {
			s := &o.Swaps[i]
			if m := moment.FindStringSubmatch(s.To); m != nil && strings.HasPrefix(name(s.To), "视频") {
				s.At, _ = strconv.ParseFloat(m[1], 64)
			}
			s.To, s.Who = name(s.To), calledIn(s.Who)
			s.Wears = strings.TrimSpace(strings.TrimPrefix(strings.TrimPrefix(strings.TrimSpace(s.Wears), "穿着"), "穿"))
			if len(o.Swaps) == 1 && s.wearsOwn(o.Video) { // "视频1里那件红围裙" is what they have on there; of two it may be the other's
				s.Wears = ""
				if !slices.Contains(s.Keep, "outfit") {
					s.Keep = append(slices.Clone(s.Keep), "outfit")
				}
			}
		}
		o.Lines = p.tidied(o.Lines)
		if p.Original = &o; o.Video == "" {
			p.Original = nil
		} else if o.Use == "change" && p.castAgain() { // who is who stands in the swaps
			p.Cast = nil
		}
	}
	for i := range p.Shots {
		p.Shots[i].Lines = p.tidied(p.Shots[i].Lines)
	}
	if p.Series != nil && len(p.Series.Parts) > 1 { // its first video is this one
		p.Duration = p.Series.Parts[0].Seconds
	}
	if p.Duration == 0 && p.Original == nil {
		p.Duration = p.asLong()
	}
	if p.Kind == "image" {
		p.Shots, p.Duration, p.Camera, p.Sound, p.Series, p.FixedTotal, p.FixedTimes = nil, 0, "", "", nil, false, false
	} else {
		p.Picture = ""
	}
	return p
}

// wearsOwn: they have on what they wear in the original, and nothing beside that:
// "原片那身", "红色围裙，与原片一致", not "白衬衫，裤子与原片一致", nor what somebody else
// wears there.
func (s Swap) wearsOwn(video string) bool {
	text := strings.ReplaceAll(tagged(s.Wears), "@"+video, "原片")
	if m := ofWhom.FindStringSubmatch(text); m != nil && strings.Trim(m[1], "里中上") != "" {
		return !onTop.MatchString(text) && (nobody.MatchString(m[1]) || strings.Contains("她他它本人", m[1]) || sameName(m[1], s.Who))
	}
	return theirOwn.MatchString(text) && !onTop.MatchString(text)
}

const asThere = `(?:[同与跟和照按]|沿用|保留|保持)?着?(?:原片|原视频|视频)(?:里|中|上)?`

var (
	ofWhom   = regexp.MustCompile(`^` + asThere + `的?([^，,、。；@图的穿]{1,8})(?:的|身上的?|穿的)(?:衣服|服装|穿着|穿搭|那[件身条套][^，,、。；换改成变不和与跟@]*)$`)
	theirOwn = regexp.MustCompile(`^(?:穿?得|穿着|衣服|服装)?` + asThere + `(?:原来|本来)?(?:保持|完全)?(?:` +
		`(?:身上)?(?:穿的?)?的?那[件身条套][^，,、。；换改成变不和与跟@]*|(?:的|一致|一样|一模一样|穿的(?:完全)?一样|相同)[^，,、。；换改成变不和与跟@]*|(?:服装|衣服|穿着|穿搭|搭配|穿)?(?:[和及与]配饰)?(?:不变|不动)?)$|` +
		`^[^，,、。；@和与跟配不]{1,12}[，,]\s*(?:完全)?(?:[同与跟和照按]|沿用|保留|保持)着?(?:原片|原视频|视频)(?:里|中|上)?(?:的?那[件身条套]|的)?(?:保持)?(?:完全)?(?:一致|一样|一模一样|相同|同款)?$`)
	// nobody is what stands where else the one who wears them is named: 和原片一样的衣服.
	nobody = regexp.MustCompile(`一样|相同|一致|同款|原来|本来|原有|人物|角色|色$`)
	// onTop is something worn with them that they do not have there.
	onTop = regexp.MustCompile(`外面|再|套[上着]|套一[件条身]|[披戴系][上着一]|外披|加|[搭配][上一]`)
)

// moment is a second of a video: 视频1第3秒.
var moment = regexp.MustCompile(`([0-9]+(?:\.[0-9]+)?)\s*(?:秒|[sS])`)

// castAgain: the cast of a change tells nothing that its swaps and changes do not.
func (p Plan) castAgain() bool {
	named := sentAlong(tagged(strings.Join(p.Original.Changes, "\n")))
	for _, s := range p.Original.Swaps {
		named = append(append(named, s.To), sentAlong(tagged(s.Wears))...)
	}
	return !slices.ContainsFunc(p.Cast, func(r Role) bool {
		if changesIt(r.Look) && !slices.ContainsFunc(p.Original.Swaps, func(s Swap) bool { return sameName(s.Who, calledIn(r.Name)) || slices.Contains(r.Files, s.To) }) { // somebody else is to look otherwise: that is for the changes
			return true
		}
		return slices.ContainsFunc(r.Files, func(n string) bool { return n != p.Original.Video && !slices.Contains(named, n) })
	})
}

// tidied are lines without quotes around them, each by whom it is said: a model
// may write "男主：这里有人吗？女主：没有。" for the words of one.
func (p Plan) tidied(lines []Line) (out []Line) {
	for _, l := range lines {
		text, from := l.Text, 0
		for _, at := range speaks.FindAllStringSubmatchIndex(text, -1) {
			who := strings.TrimSpace(text[at[2]:at[3]])
			if who != strings.TrimSpace(l.Who) && !slices.ContainsFunc(p.Cast, func(r Role) bool { return r.Name == who }) {
				continue
			}
			if one := l; strings.TrimSpace(text[from:at[2]]) != "" {
				one.Text = unquote(text[from:at[2]])
				out = append(out, one)
			}
			if from = at[1]; who != l.Who {
				l = Line{Who: who}
			}
		}
		if l.Text = unquote(text[from:]); l.Text != "" {
			out = append(out, l)
		}
	}
	return out
}

// speaks is somebody's name before what they say, at the beginning of a text or
// behind a sentence in it.
var speaks = regexp.MustCompile(`(?:^|[。！？!?…\n”])\s*([^。！？!?…\n：:，,”]{1,12})[：:]`)
