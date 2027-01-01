package director

import (
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"
)

// stale: somebody has another picture now, and what the plan says of their
// looks elsewhere is from before.
func stale(p, before Plan) (out []Problem) {
	was := map[string]Role{}
	for _, r := range before.Cast {
		was[r.Name] = r
	}
	for _, r := range p.Cast {
		old, ok := was[r.Name]
		if !ok || slices.Equal(old.Files, r.Files) || r.Name == "" {
			continue
		}
		left := []string{}
		for _, one := range []struct{ name, now, then string }{{"light", p.Light, before.Light}, {"color", p.Color, before.Color}, {"scene", p.Scene, before.Scene}, {"style", p.Style, before.Style}, {"cast.look", r.Look, old.Look}} {
			if one.now != "" && one.now == one.then && (one.name == "cast.look" || strings.Contains(one.now, r.Name) && worn.MatchString(one.now)) {
				left = append(left, one.name)
			}
		}
		if len(left) > 0 { // what the picture shows now is for the model to see, not for us
			out = append(out, soft("「"+r.Name+"」换了图，但 "+strings.Join(left, "、")+" 里关于「"+r.Name+"」的描述还是旧的（衣服、发型、颜色），照新图改掉。"))
		}
	}
	for _, r := range before.Cast {
		if left := p.named(r.Name); len(left) > 0 {
			out = append(out, soft("cast 里没有「"+r.Name+"」了，"+strings.Join(left, "、")+" 里却还写着。漏写了就补回 cast（要写完整的列表），真的换掉或去掉了，就把这几处一起改。"))
		}
	}
	if alike([]rune(p.Scene), []rune(before.Scene)) < 0.6 && before.Scene != "" { // another place, not the same with a plant in it
		left := []string{}
		for i, s := range p.Shots {
			if was := onlyIn(before.Scene, p.Scene, s.Picture); len(was) > 0 && slices.ContainsFunc(before.Shots, func(b Shot) bool { return b.Picture == s.Picture }) {
				left = append(left, p.shot(i)+"的「"+strings.Join(was, "」「")+"」")
			}
		}
		if len(left) > 0 {
			out = append(out, Problem{Kind: "scene", Text: "场景换了，这些镜头的画面里还有旧场景的东西：" + strings.Join(left, "、") + "。核对一下：新地方没有的就一起改，光和站坐的位置也看一眼；本来就该有的保持不变。"})
		}
	}
	return out
}

// worn is what another picture of somebody makes wrong in a text on them.
var worn = regexp.MustCompile(`衣|裙|裤|衫|袄|褂|服|帽|头发|[长短直卷]发|发[丝梢尾色型]|马尾|辫|鞋|巾|外套|西装|妆|胡|项链`)

// onlyIn are the things of a place, two signs each, that another has not and a
// picture still tells of.
func onlyIn(was, now, picture string) (out []string) {
	signs := []rune(was)
	for i := 0; i+1 < len(signs); i++ {
		if two := string(signs[i : i+2]); !strings.Contains(now, two) && strings.Contains(picture, two) && !strings.ContainsFunc(two, func(r rune) bool {
			return !unicode.Is(unicode.Han, r) || strings.ContainsRune("的了着在上下里中内外左右边旁间一二两三几个张把条是有和与被从到对向处面身前后正很都也就还", r)
		}) {
			out = append(out, two)
			i++
		}
	}
	return out
}

// named is where the plan speaks of somebody who is in its cast no longer, by
// the name they had or a shorter one ("橘猫": 猫).
func (p Plan) named(was string) (left []string) {
	r := []rune(strings.TrimSpace(was))
	for from := range r {
		name := string(r[from:])
		if len(r)-from < 2 && !strings.ContainsAny(name, "猫狗犬鸡鸭鹅鱼鸟兔猪牛羊马虎狮熊猴鼠龙蛇") { // one sign alone is in many a word
			break
		}
		if slices.ContainsFunc(p.Cast, func(now Role) bool {
			return now.Name != "" && (strings.Contains(now.Name, name) || strings.Contains(was, now.Name))
		}) {
			break
		}
		for i, s := range p.Shots {
			if strings.Contains(s.Picture+s.Camera, name) || slices.ContainsFunc(s.Lines, func(l Line) bool { return strings.Contains(l.Who, name) }) {
				left = append(left, p.shot(i))
			}
		}
		for _, row := range []struct{ name, text string }{{"scene", p.Scene}, {"style", p.Style}, {"light", p.Light}, {"color", p.Color}, {"camera", p.Camera}, {"sound", p.Sound}, {"rules", strings.Join(p.Rules, "；")}} {
			if strings.Contains(row.text, name) {
				left = append(left, row.name)
			}
		}
		if len(left) > 0 {
			return left
		}
	}
	return nil
}

// shotNamed is a shot told by its number, in the plan's own words.
var shotNamed = regexp.MustCompile(`(?:^|[^0-9一二三四五六七八九十])(镜头?\s*([0-9]+|[一二三四五六七八九十]+))(?:$|[^直侧气路起同开边动种样旦些般定个点次步段处共0-9])|(第\s*([0-9]+|[一二三四五六七八九十]+)\s*镜)`)

// outdated: a row on the whole film tells of a shot by its number, which is
// another now or has another number, and was left as it is.
func outdated(p, before Plan, e *Edit) (out []Problem) {
	moved, changed := false, map[int]bool{}
	for _, s := range e.Shots {
		moved = moved || s.Do == "remove" || s.Do == "insert_after"
		changed[s.No] = changed[s.No] || s.Picture != nil || s.Camera != nil
	}
	for _, row := range []struct{ name, now, then string }{{"camera", p.Camera, before.Camera}, {"light", p.Light, before.Light}, {"color", p.Color, before.Color}, {"sound", p.Sound, before.Sound}} {
		if row.now == "" || row.now != row.then {
			continue
		}
		for _, m := range shotNamed.FindAllStringSubmatch(row.now, -1) {
			if moved || changed[numeral(m[2]+m[4])] {
				out = append(out, Problem{Kind: "outdated " + row.name, Text: row.name + " 里还写着「" + m[1] + m[3] + "」，那是改之前的镜头。核对一下这一项，跟现在的镜头对不上的就改掉；最好只写全片的思路，不写第几镜。"})
				break
			}
		}
	}
	return out
}

// numeral is a number up to 99 in either writing.
func numeral(s string) int {
	if n, err := strconv.Atoi(s); err == nil {
		return n
	}
	n := 0
	for _, r := range s {
		if d := strings.IndexRune("一二三四五六七八九", r); d >= 0 {
			n += d/len("一") + 1
		} else if n == 0 {
			n = 10
		} else {
			n *= 10
		}
	}
	return n
}
