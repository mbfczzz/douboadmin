package director

import (
	"fmt"
	"maps"
	"math"
	"regexp"
	"slices"
	"strings"

	"doubo/server/internal/core"
)

// original: what is done with a video of the project can be done.
func (f Facts) original(p Plan, e *Edit) (out []Problem) {
	o := p.Original
	v, ok := f.Files[o.Video]
	switch {
	case !ok:
		return nil // told of already
	case v.Kind != "video":
		return []Problem{hard("original.video 要填视频，" + o.Video + "不是视频。")}
	case o.Use != "change" && o.Use != "reference":
		return []Problem{hard("original.use 只能是 change（在原片上改）或 reference（参考它拍新的）。")}
	case o.Use == "reference":
		if len(o.Swaps)+len(o.Changes) > 0 {
			out = append(out, hard("换人或改原片用 use=change；use=reference 是参考它拍一条新的，不填 swaps 和 changes。"))
		}
		if len(o.Lines) > 0 {
			out = append(out, hard("use=reference 是拍新的，台词写在各镜的 lines 里，不写在 original.lines。"))
		}
		if o.Mute {
			out = append(out, hard("use=reference 是拍新的，mute 不起作用，去掉它；新片要什么声音写在 sound 里，不要人声就写「全程没有人声」。"))
		}
		return append(out, astray(p)...)
	}
	out = append(out, astray(p)...)
	out = append(append(out, f.heard(p)...), f.again(p, e)...)
	idle := []string{}
	for _, one := range []struct {
		name string
		set  bool
	}{{"shots", len(p.Shots) > 0}, {"cast", len(p.Cast) > 0}, {"scene", p.Scene != ""}, {"style", p.Style != ""}, {"light", p.Light != ""}, {"color", p.Color != ""}, {"camera", p.Camera != ""}, {"sound", p.Sound != ""}} {
		if one.set {
			idle = append(idle, one.name)
		}
	}
	if len(idle) > 0 {
		out = append(out, hard("在原片上改时，画面、镜头、光线和声音都跟原片走，"+strings.Join(idle, "、")+" 不起作用，要清空（edit_plan 里设成 null）。其中用户真要改的（如「iPhone 原相机的拍摄质感」）写进 changes，只是要保持不变的写进 stays。要重新拍一条才用 use=reference。"))
	}
	if at := slices.IndexFunc(p.Rules, changesIt); at >= 0 {
		out = append(out, Problem{Kind: "rule or change", Text: "rules 里的「" + p.Rules[at] + "」是要改的东西，写进 original 的 changes（换人写进 swaps，穿什么写进 wears）；rules 只写全片都要守的，如「每只手五根手指」。"})
	}
	whose := map[string]string{}
	for _, s := range o.Swaps {
		if n := len([]rune(s.Who)); n == 0 || n > 12 && !f.picked(s.Who) {
			out = append(out, hard("swaps.who 用不超过 12 个字的称呼，写看得见的特征，如「长发女主播」「穿格子衬衫的男士」。现在写的是「"+s.Who+"」。"))
		}
		if f.Files[s.To].Kind != "image" {
			out = append(out, hard("「"+s.Who+"」要换成一张图片里的人，swaps.to 填图片编号。要换成的人只在项目的另一段视频里，就写那段视频和他正脸清楚的时刻，如「视频2第3秒」。"))
		} else if was := whose[s.To]; was != "" && was != s.Who {
			out = append(out, hard("「"+was+"」和「"+s.Who+"」都换成"+s.To+"：一张人物图只能对应一个人。弄错了就照用户说的改；图里本来就是几个人，就不要出方案，请他给每个人各发一张单人照（从合照里裁出来也行），或者先只换一个。"))
		}
		if shows := f.Files[s.To].Shows; (shows == "商品图" || shows == "场景图") && !f.picked(s.Who) {
			out = append(out, soft(s.To+" 看起来是"+shows+"，不是人。swaps 只用来换人（或动物）；换东西、换地方写进 changes（如「手里的杯子换成"+s.To+"的杯子」），并从 swaps 去掉。"))
		}
		whose[s.To] = s.Who
	}
	for who, to := range f.Picked {
		if !slices.ContainsFunc(o.Swaps, func(s Swap) bool { return s.Who == calledIn(who) && s.To == to }) {
			out = append(out, hard("用户在列表里选了把「"+who+"」换成"+to+"，swaps 里要原样写上这一项，称呼也照用。"))
		}
	}
	long := int(math.Ceil(v.Seconds - 0.05))
	if ways := f.Ways[o.Video]; len(ways) == 0 {
		out = append(out, hard(unopen(o.Video, v.Seconds)))
	} else if o.Way != "" && !slices.Contains(ways, o.Way) {
		out = append(out, soft("用户指定的方式这段视频用不了，去掉 way，在 reply 里说明。"))
	} else if !slices.Contains(ways, "ref") && (v.Seconds > 0 && p.Duration > 0 && p.Duration != long || v.Frame > 0 && p.Ratio != "" && p.Ratio != Shape(v.Frame)) {
		out = append(out, hard("这段视频现在只能直接在原片上改，时长和画幅都跟原片走，改不了。把 duration 和 ratio 设成 null，在 reply 里如实告诉用户。"))
		return out
	} else if v.Seconds > 0 && p.Duration > 0 && p.Duration != long && p.FixedTotal {
		out = append(out, f.length(p)...)
	} else if v.Seconds > 0 && p.Duration > 0 && p.Duration != long {
		out = append(append(out, soft(fmt.Sprintf("%s 长 %d 秒，方案写了 %d 秒。用户明确要求加长或缩短才这样（fixed_total 也填 true），否则把 duration 设成 null。", o.Video, long, p.Duration))), f.length(p)...)
	}
	if o.Way == core.RecastWay && slices.Contains(f.Ways[o.Video], "ref") && f.more(p) {
		out = append(out, Problem{Kind: "way", Text: "way 填了 recast（复刻模式），它只管换人，这次还要改别的。用户这次自己点名要复刻模式才这样；是前几轮留下的，就把 way 设成 null，系统会选能改这些的方式。"})
	}
	if shape := Shape(v.Frame); v.Frame > 0 && p.Ratio == "9:16" && p.Ratio != shape { // what a model writes where nobody said anything
		out = append(out, soft(o.Video+" 的画幅是 "+shape+"，方案写了 "+p.Ratio+"。用户明确要求改画幅才这样，否则把 ratio 设成 null，跟原片一样。"))
	}
	return out
}

// picked: the user picked this one from the app's own list, which may say "画面中间
// 的女士" where a plan has "中间的女士" (calledIn).
func (f Facts) picked(who string) bool {
	return slices.ContainsFunc(slices.Collect(maps.Keys(f.Picked)), func(one string) bool { return calledIn(one) == who })
}

// otherwise: a rule that has something put in the place of something else.
var otherwise = regexp.MustCompile(`(?:换|改|变)(?:成|为)|去掉|删掉|加上`)

// changesIt: that is what the rule asks for, and not what it forbids ("脸不要变成
// 别人") or speaks of ("换成的人脸要一直清楚").
func changesIt(rule string) bool {
	return slices.ContainsFunc(parted(rule), func(one string) bool {
		at := otherwise.FindStringIndex(one)
		return at != nil && !strings.ContainsAny(one[:at[0]], "不别勿莫未") && !strings.HasPrefix(one[at[1]:], "的")
	})
}

// unopen is why a video cannot be changed, and what can be done about it.
func unopen(name string, seconds float64) string {
	switch {
	case seconds <= 0:
		return name + "的时长读不出来，现在没法改它。不要出方案，请用户重新上传一次。"
	case seconds < 4:
		return fmt.Sprintf("%s 只有 %.2g 秒，太短了，没有模型能直接改它。不要出方案，请用户换一段长一点的，或者参考它重新拍一条。", name, seconds)
	}
	return fmt.Sprintf("%s 有 %.0f 秒，现在没有模型能直接改它。不要出方案，告诉用户先把它剪短（说一句「剪到 15 秒」就能剪），或者参考它重新拍一条。", name, math.Ceil(seconds))
}

// strangers: who speaks in place of the original's words is somebody that is
// seen in it or put into it. A name that only the story has ("张总") tells a video
// model nothing, nor who of two it is.
func (f Facts) strangers(p, before Plan) []Problem {
	o := p.Original
	seen, names := f.Files[o.Video].Note, []string{}
	if seen == "" { // nobody looked
		return nil
	}
	for _, s := range o.Swaps {
		seen += s.Who + f.Files[s.To].Note
	}
	for _, l := range o.Lines {
		who := strings.TrimSpace(l.Who)
		if !l.aloud() || slices.Contains(names, who) || slices.ContainsFunc(before.Lines(), func(b Line) bool { return b.Who == l.Who }) ||
			strings.ContainsAny(who, "众都齐两") || !strings.ContainsFunc(bare(who), func(r rune) bool { return !strings.ContainsRune(seen, r) }) {
			continue
		}
		names = append(names, who)
	}
	if len(names) == 0 {
		return nil
	}
	return []Problem{{Kind: "speaker", Text: "lines 里的「" + strings.Join(names, "」「") + "」在原片和 swaps 里都找不到，视频模型不知道是谁在说。是被换的人，就用 swaps.who 里的称呼；是原片里别的人，就用看得见的特征称呼他。"}}
}

// dropped: an edit of an original, which is handed over whole, leaves out what
// was to be otherwise in the version before.
func (f Facts) dropped(p, before Plan) []Problem {
	was, now := before.Original, p.Original
	if was == nil || was.Use != now.Use || was.Video != now.Video {
		return nil
	}
	gone, out := []string{}, exchanged(was.Swaps, now.Swaps)
	for _, s := range was.Swaps {
		at := slices.IndexFunc(now.Swaps, func(now Swap) bool { return now.Who == s.Who || now.To == s.To })
		if at < 0 {
			gone = append(gone, s.Who+"换成"+s.To)
			continue
		}
		if s.Wears != "" && now.Swaps[at].Wears == "" && !slices.Contains(now.Swaps[at].Keep, "outfit") {
			gone = append(gone, s.Who+"穿"+s.Wears)
		}
		for _, k := range s.Keep {
			if !slices.Contains(now.Swaps[at].Keep, k) && (k != "outfit" || now.Swaps[at].Wears == "") {
				gone = append(gone, s.Who+"的 keep "+k)
			}
		}
	}
	kept := strings.Join(append(slices.Clone(now.Changes), now.Stays...), "；")
	for _, c := range was.Changes { // unless the same thing is to be something else now
		if words := []rune(bare(c)); common(words, []rune(bare(kept)))*2 < len(words) && !slices.ContainsFunc(now.Changes, func(n string) bool { return about(n) != "" && about(n) == about(c) }) {
			gone = append(gone, c)
		}
	}
	if was.silent() && !now.silent() && !f.itsOwnWords(was) {
		gone = append(gone, map[bool]string{true: "新台词（lines）", false: "去掉原声（mute）"}[len(was.Lines) > 0])
	}
	if len(gone) == 0 {
		return out
	}
	return append(out, Problem{Kind: "dropped", Text: "上一版有「" + strings.Join(gone, "」「") + "」，这次的 original 里没有了。用户不要了才这样（比如他说了台词用回原片的）；只是漏写了，就把 original 写完整再交。"})
}

// exchanged: two who were to be replaced have each other's picture now. "他要穿西装，
// 小李穿格子衫，人的位置不变" is about their clothes.
func exchanged(was, now []Swap) []Problem {
	to := func(list []Swap, who string) string {
		if at := slices.IndexFunc(list, func(s Swap) bool { return s.Who == who }); at >= 0 {
			return list[at].To
		}
		return ""
	}
	for i, a := range was {
		for _, b := range was[i+1:] {
			if a.To != b.To && to(now, a.Who) == b.To && to(now, b.Who) == a.To {
				return []Problem{{Kind: "exchanged", Text: "上一版「" + a.Who + "」换成" + a.To + "、「" + b.Who + "」换成" + b.To + "，这次两个人对调了。用户说人弄反了才这样；他只是换衣服、换台词，人就照上一版对应，各自穿什么写在 wears。"}}
			}
		}
	}
	return nil
}

// about is what a change is on: 背景 of "背景换成海边".
func about(change string) string {
	i := strings.IndexAny(change, "换改变去删加调")
	if i < 0 {
		return ""
	}
	return strings.TrimLeft(bare(change[:i]), "把将")
}
