package director

import (
	"regexp"
	"slices"
	"strings"

	"doubo/server/internal/core"
)

// heard: what becomes of the original's sound. A model that is given the video
// with its sound puts that into the film as it is (core/source_sound.go): all
// of it stays or all of it goes. What is for the ear or the captions alone is
// done to the video itself, without making it anew.
func (f Facts) heard(p Plan) []Problem {
	const byItself = "画面里的人和东西都不改，只改横竖屏、长短、快慢、声音或字幕的，不用重新生成：调用 hand_over，to 填 finished_video（能改画幅、剪短、变速、换台词重新配音、配乐、去原声、加字幕去字幕）。"
	o := p.Original
	if len(o.Swaps)+len(o.Changes) == 0 {
		return []Problem{hard("original 里没有写换谁（swaps），也没有写改什么（changes）。要换人、换东西、改画面，就写清楚。" + byItself)}
	}
	if len(o.Swaps) == 0 && (o.silent() || o.Sound != "") {
		return []Problem{hard("没有换人时，原片的声音会整个保留，去原声、换台词、改音乐在这一步做不到。选一条路：一、把 mute、lines 和 sound 去掉，先只改画面，在 reply 里说清楚不是漏了也不是先不改：改画面这一步动不了原片的声音，成片出来后说一声，就能去原声、配乐、重新配音（嘴型不会跟着变）；二、他要的是说新的话、嘴也对得上，又有这个人的照片：改成 use=reference 重新拍一条，cast 用那张照片，台词写在各镜里，并告诉他动作和细节不会和原片逐帧一样。")}
	}
	if o.silent() && f.Loud {
		return []Problem{hard("现在去不掉原片的声音，新台词和去原声都做不到。这次先只换人，把 lines 和 mute 去掉，在 reply 里如实告诉用户。")}
	} else if o.silent() && len(f.Ways[o.Video]) > 0 && !slices.Contains(f.Ways[o.Video], "ref") {
		return []Problem{hard("这段视频的时长去不掉原声，新台词和去原声都做不到。这次先只换人，把 lines 和 mute 去掉，在 reply 里如实告诉用户：想换声音，要先把视频剪短。")}
	}
	if o.silent() && o.Way != "" && o.Way != "ref" {
		return []Problem{hard("去原声、换台词只有参考模式能做，" + Ways[o.Way] + "会把原片的声音留下。way 去掉或改成 ref，用户点名要" + Ways[o.Way] + "的话，在 reply 里说明为什么没用它。")}
	}
	if f.itsOwnWords(o) {
		return []Problem{{Kind: "its own words", Text: "lines 写的就是原片里本来说的话。他要的是保留原来的台词，就把 lines 设成 null（mute 也是）：原声会整个留下，不用重新配音。要用别人的声音来说同样的话，才保持这样。"}}
	}
	if o.Sound != "" && !o.silent() {
		return []Problem{soft("换人时原片的声音只能整个保留，或者整个去掉，单改「" + o.Sound + "」不会起作用。要换说的话或换人声：mute 填 true，把全片要说的话逐句写进 lines，由模型重新配音（背景音乐也会一起去掉）；只是想配乐、去杂音：先只换人，把 sound 去掉，在 reply 里告诉用户，成片出来后说一声就能改声音。")}
	}
	if note := f.Files[o.Video].Note; len(o.Lines) > 0 && p.Captions == "" && captionsSeen.MatchString(note) && !noCaptions.MatchString(note) && !strings.Contains(strings.Join(append(slices.Clone(o.Changes), o.Stays...), ""), "字幕") {
		return []Problem{{Kind: "old captions", Text: "原片画面上有字幕，台词换了以后旧字幕就对不上。用户要字幕，或者说了字幕跟着改，就把 captions 填 speech，换成新台词的字幕；他没提字幕，就填 none 去掉旧的，并在 reply 里说一句：想要新字幕，成片后说一声就能加上。"}}
	}
	if at := slices.IndexFunc(p.Rules, soundRule); at >= 0 && !o.silent() {
		text := "rules 里的「" + p.Rules[at] + "」说的是声音，写在这里不起作用：原片的声音只能整个保留，或者整个去掉。把它从 rules 拿掉。"
		if len(o.Swaps) > 0 {
			text += "要换说的话或整段去掉：mute 填 true，要说的话逐句写进 lines（背景音乐也会一起去掉）；"
		}
		return []Problem{{Kind: "sound rule", Text: text + "只是不要音乐、想配乐或去杂音：在 reply 里说清楚这一步做不到，成片出来后说一声就能改声音，不要说已经照做了。"}}
	}
	if sound := o.heardOnly(); len(sound) > 0 {
		doubt := "changes 里的「" + strings.Join(sound, "」「") + "」说的是声音吗？是声音就写进 original.sound；是画面里看得见的（旁边加一个唱歌的人），就保持这样。"
		if len(o.Swaps) == 0 && len(sound) == len(o.Changes) {
			doubt += byItself
		}
		return []Problem{{Kind: "sound", Text: doubt}}
	}
	return nil
}

// What was seen of a video: that it has captions, or none.
var (
	captionsSeen = regexp.MustCompile(`字幕`)
	noCaptions   = regexp.MustCompile(`(?:没有?|无|未见|不带)[^，。；\n]{0,6}字幕|字幕[:：]?(?:没有|无)`)
)

// heardOnly are the changes that name a sound, have no part that core files under
// what is seen and no picture to show it.
func (o Original) heardOnly() (out []string) {
	for _, c := range o.Changes {
		if _, _, seen := (core.EditInstructions{Notes: parted(c)}).SortedNotes(); core.NamesSound(c) && !onLips.MatchString(c) && len(seen)+len(sentAlong(tagged(c))) == 0 {
			out = append(out, c)
		}
	}
	return out
}

// silent: the original is sent without its sound. What is to be said in its
// place would not be heard over it.
func (o Original) silent() bool { return o.Mute || len(o.Lines) > 0 }

// itsOwnWords: what is to be said in place of the original's words is what was
// heard in it ("算了，台词还是用原来的").
func (f Facts) itsOwnWords(o *Original) bool {
	said, all := bare(f.Files[o.Video].Note), ""
	for _, l := range o.Lines {
		words := bare(l.Text)
		if !strings.Contains(said, words) || bare(l.How) != "" { // the same, and another voice for it
			return false
		}
		all += words
	}
	return len([]rune(all)) > 3
}

// soundRule: one of its clauses wants another sound than there is ("不要背景音乐，
// 别的不要动").
func soundRule(rule string) bool {
	return slices.ContainsFunc(parted(rule), func(one string) bool {
		return core.NamesSound(one) && !asItWas.MatchString(one) && !onLips.MatchString(one)
	})
}

// onLips: what it says of somebody's words is seen.
var onLips = regexp.MustCompile(`嘴|口型|唇`)

// asItWas: a rule that only keeps what there is.
var asItWas = regexp.MustCompile(`不变|不动|不要?[换改变动]|保留|保持|照旧|原样|沿用`)
