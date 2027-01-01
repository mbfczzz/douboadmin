package director

import (
	"regexp"
	"slices"
	"strings"
)

// files: those the plan takes are there, are of use where it puts them, and
// none that the user has just sent is forgotten.
func (f Facts) files(p, before Plan, e *Edit) (out []Problem) {
	used := p.Files()
	for _, n := range used {
		if v, ok := f.Files[n]; !ok {
			out = append(out, hard("项目里没有「"+n+"」。现有素材："+f.list()+"。"))
		} else if p.Kind == "image" && v.Kind == "audio" {
			out = append(out, hard("图片用不了"+n+"，把它从方案里去掉。"))
		}
	}
	for _, r := range p.Cast {
		for _, n := range r.Files {
			if v, ok := f.Files[n]; !ok || v.Kind != "video" || p.Original != nil {
				continue
			} else if p.Kind == "image" {
				out = append(out, hard(notFromVideo(n)))
			} else {
				out = append(out, hard("「"+r.Name+"」用的是"+n+"：视频要写在 original 里，不放进 cast。"))
			}
		}
	}
	unused := []string{}
	for _, n := range f.Attached {
		if !slices.Contains(used, n) && !slices.Contains(f.Brought, n) {
			unused = append(unused, n)
		}
	}
	// Two may be in one photo; but where another picture is left over, or they
	// had one each before, they have likely been mixed up.
	left := slices.ContainsFunc(unused, func(n string) bool { return f.Files[n].Kind == "image" })
	owner := map[string]string{}
	owns := func(who, n string) {
		one := f.Files[n]
		if one.Kind != "image" {
			return
		}
		if one.Key != "" { // one file sent twice has two numbers
			n = one.Key
		}
		if was := owner[n]; was != "" && was != who && (left && e == nil || before.shownApart(was, who)) {
			out = append(out, soft("「"+was+"」和「"+who+"」用了同一张图，核对一下用户说的对应关系。"))
		}
		owner[n] = who
	}
	for _, r := range p.Cast {
		for _, n := range r.Files {
			owns(r.Name, n)
		}
	}
	noted := f.noted(p, used)
	if e != nil { // what the edit took away was there; its note is an old one
		noted = slices.DeleteFunc(noted, func(n string) bool { return slices.Contains(before.Files(), n) })
	}
	for _, n := range noted {
		out = append(out, soft("asks 里写到了"+n+"，方案里却没有用上，生成时不会带上它，只写样子做不到一模一样。要用它，就在写它的地方写上编号（如 changes 写「手里的杯子换成@"+n+"的杯子」，cast 写进 files）；用户不要它了，就保持这样。"))
	}
	if e == nil || len(e.Set)+len(e.Shots) > 0 {
		told := append(names([]string{f.Told}), noted...)
		for _, n := range unused {
			if slices.Contains(told, n) { // the user reads of it
				continue
			}
			out = append(out, soft("用户这条消息发的"+n+"没有用上。他说了要用而漏了，就补上；他没说怎么用，就不要硬加，在 reply 里问一句要不要用；他要几条、这张是下一条用的，就保持这样，在 reply 里说下一条用它。"))
		}
	}
	return out
}

// noted are the pictures and sounds that the model has written down to be used,
// and then used nowhere, whatever it tells the user: "塑料杯换成图片1的马克杯" became
// "换成墨绿色马克杯", and the picture of that mug is not sent along. A video is as
// often noted for what is not to be done with it.
func (f Facts) noted(p Plan, used []string) (out []string) {
	asks := slices.DeleteFunc(parted(tagged(eachNamed(sizeOrShape.ReplaceAllString(strings.Join(p.Asks, "。"), "$1")))), notNow.MatchString)
	for _, n := range mentions(strings.Join(asks, "\n")) {
		if kind := f.Files[n].Kind; (kind == "image" || kind == "audio" && p.Kind == "video") && !slices.Contains(used, n) && !slices.Contains(out, n) {
			out = append(out, n)
		}
	}
	return out
}

// notNow: a note that a picture is not for this work, or for another one to come;
// sizeOrShape is no number of one ("图片4K", "出一张图片1:1").
var (
	notNow      = regexp.MustCompile(`(?:不[用要参看]|别用|没用|无关)[^@]{0,3}@|(?:做完|拍完|下次|以后再|之后再|下一?[条张]|另外?[一再]?[做出]?一?[张条]).*@|@(?:图片|音频)[0-9]+(?:先|暂时|都)?(?:不用|别用|没用|无关|不要(?:$|用|了))`)
	sizeOrShape = regexp.MustCompile(`图片?\s*(?:[1-8]\s*[kK]|(?:9\s*[:：]\s*16|16\s*[:：]\s*9|3\s*[:：]\s*4|4\s*[:：]\s*3|1\s*[:：]\s*1|21\s*[:：]\s*9))($|[^0-9岁个张只位名])`)
)

// faceless: somebody who speaks is shown by pictures that were seen to have
// nobody in them: a shop front for its owner. A video model looks for them there.
func (f Facts) faceless(p Plan) []Problem {
	for _, r := range p.Cast {
		if len(r.Files) == 0 || slices.ContainsFunc(r.Files, func(n string) bool { s := f.Files[n].Shows; return s != "商品图" && s != "场景图" }) ||
			!slices.ContainsFunc(p.Lines(), func(l Line) bool { return l.aloud() && strings.TrimSpace(l.Who) == r.Name }) {
			continue
		}
		return []Problem{soft("「" + r.Name + "」在片里说话，用的却是" + strings.Join(r.Files, "、") + "（" + f.Files[r.Files[0]].Shows + "，里面没有人）。这张图单独写成场景或商品一项；「" + r.Name + "」没有照片就不写 files，在 look 里写清长相。商品或小物件自己开口说话的才保持这样。")}
	}
	return nil
}

// himself: somebody is called 我, who is nobody to a video model.
func himself(p Plan) []Problem {
	self := func(name string) bool {
		return slices.Contains([]string{"我", "本人", "自己", "用户"}, strings.TrimSpace(name))
	}
	if slices.ContainsFunc(p.Cast, func(r Role) bool { return self(r.Name) }) || slices.ContainsFunc(p.Lines(), func(l Line) bool { return self(l.Who) }) {
		return []Problem{soft("方案里有人叫「我」，视频模型不知道是谁。写成他在片里的身份，cast 和 lines 里用同一个称呼，如「妈妈」「店主」「女主」。")}
	}
	return nil
}

func notFromVideo(name string) string {
	return "图片只能参考图片，用不了" + name + "。要的就是视频里的一个画面，用 hand_over 交给 finished_video 截图；否则在 picture 里用文字写清，把它从 cast 和 original 去掉。"
}

// astray: a video that is named in the plan's words alone is sent along with
// it, whatever they say of it.
func astray(p Plan) (out []Problem) {
	taken := []string{}
	for _, r := range p.Cast {
		taken = append(taken, r.Files...)
	}
	if p.Original != nil {
		taken = append(taken, sentAlong(tagged(strings.Join(p.Original.Changes, "\n")))...)
		for _, s := range p.Original.Swaps {
			taken = append(append(taken, s.To), sentAlong(tagged(s.Wears))...)
		}
	}
	for _, n := range sentAlong(strings.Join(p.Rules, "\n")) {
		if strings.HasPrefix(n, "图片") && !slices.Contains(taken, n) {
			out = append(out, soft("rules 里写了「"+n+"」，别处却没有用它。用户要用它就写进 cast（在原片上改的写进 changes）；只是说不要它，就用文字说，别写编号，不然生成时会把它一起带上。"))
		}
	}
	if words := p.words(); p.Original == nil && p.Kind == "video" && afterIt.MatchString(words) {
		out = append(out, soft("方案里写着「"+afterIt.FindString(words)+"」，original 却是空的，生成时看不到那段视频。真要参考它的动作、节奏或场景，就填 original（use=reference，for 写参考什么）；不参考，就把这些话改成看得见的具体写法。"))
	}
	for _, n := range sentAlong(p.words()) {
		if strings.HasPrefix(n, "视频") && (p.Original == nil || p.Original.Video != n) {
			out = append(out, soft("方案的文字里写了「"+n+"」，original 里却没有它。用户要用它（哪怕只借风格、场景、节奏），就写进 original；用户说了不用它，就别写编号，不然生成时会把它一起带上。"))
		}
	}
	return out
}

// afterIt is a plan's own talk of a video that it is made after.
var afterIt = regexp.MustCompile(`(?:参[考照]|照着?|按照?|[与跟和]|沿用|模仿)[^，。；\n]{0,4}(?:原视频|原片|那[段条个]视频|这[段条个]视频)`)

// shownApart: these two had pictures of their own, and none together.
func (p Plan) shownApart(a, b string) bool {
	files := func(name string) []string {
		for _, r := range p.Cast {
			if r.Name == name {
				return r.Files
			}
		}
		return nil
	}
	one, other := files(a), files(b)
	return len(one) > 0 && len(other) > 0 && !slices.ContainsFunc(one, func(n string) bool { return slices.Contains(other, n) })
}

func (f Facts) list() string {
	list := []string{}
	for _, kind := range []string{"图片", "视频", "音频"} {
		for i := 1; ; i++ {
			if _, ok := f.Files[kind+itoa(i)]; !ok {
				break
			}
			list = append(list, kind+itoa(i))
		}
	}
	if len(list) == 0 {
		return "无"
	}
	return strings.Join(list, "、")
}
