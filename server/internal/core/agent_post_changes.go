package core

import (
	"fmt"
	"maps"
	"strings"
)

// What a change of a finished 后期 does, as the user reads it: 改配乐、加 logo、
// 其余照旧. It is told from both plans as they are read, so 0.3 and "30%" are
// the same.

const restAsBefore = "其余照旧"

// postParts are what a 后期 is made of. What is laid on is added, taken off or
// changed; the rest is always there.
var postParts = []struct {
	name string
	laid bool
}{{"剪辑", false}, {"转场", true}, {"速度", false}, {"画面比例", false}, {"原字幕", false}, {"原声", false}, {"翻译", true}, {"音效", true},
	{"配乐", true}, {"旁白", true}, {"音量", false}, {"字幕", true}, {"片名", true}, {"色调", false}, {" logo", true},
	{"停顿", false}, {"倒放", true}, {"镜像", true}, {"旋转", true}, {"淡入淡出", true}, {"降噪", true}, {"画面文字", true}}

// postToggles are the parts that are only done or not: how doing one, and
// taking it back, is said.
var postToggles = map[string][2]string{"停顿": {"剪掉停顿", "保留停顿"}, "倒放": {"倒放", "不再倒放"}, "镜像": {"镜像", "不再镜像"}, "降噪": {"降噪", "不再降噪"}}

// parts is what it asks of each of postParts, "" for nothing.
func (p postAsked) parts() []string {
	said := func(yes bool, how ...any) string {
		if !yes {
			return ""
		}
		return fmt.Sprintln(how...)
	}
	words, logo := PostSubtitles{}, PostLogo{}
	if p.subtitles != nil {
		words = *p.subtitles
	}
	if p.logo != nil {
		logo = *p.logo
	}
	return []string{
		said(true, p.clips), p.joint, said(p.speed != 0 && p.speed != 1, p.speed), said(p.ratio != "" || p.whole, p.ratio, p.whole),
		said(p.erase, p.erase), p.voice, p.translate, p.effects, said(p.wantsMusic, p.music, p.file, p.volume), said(p.narration != "", p.narration, p.say),
		said(p.levels != PostLevels{}, p.levels), said(p.subtitles != nil, words, p.style), p.title, strings.Join(p.look, " "),
		said(p.logo != nil, logo.Text, p.logoFile, logo.Position, logo.Size),
		said(p.tight, true), said(p.reverse, true), said(p.flip, true), said(p.turn != 0, p.turn), p.fades, said(p.clean, true), said(len(p.texts) > 0, p.texts),
	}
}

// changes names what it does otherwise than the 后期 it changes.
func (p postAsked) changes(had postAsked) (list []string) {
	was, is := had.parts(), p.parts()
	for i, part := range postParts {
		switch {
		case was[i] == is[i]:
		case part.name == "原字幕":
			list = append(list, map[bool]string{true: "去字幕", false: "保留原字幕"}[p.erase])
		case postToggles[part.name] != [2]string{}: // done, or no longer
			list = append(list, postToggles[part.name][map[bool]int{true: 0, false: 1}[is[i] != ""]])
		case part.laid && was[i] == "":
			list = append(list, "加"+part.name)
		case part.laid && is[i] == "":
			list = append(list, "去掉"+part.name)
		default:
			list = append(list, "改"+part.name)
		}
	}
	return list
}

// anew is for a change that changes nothing and names one sound in words:
// another one is wanted (换一首), so the one there was is not used again.
func (in *JobInput) anew(said postAsked) []string {
	p, named := in.Post(), 0
	for _, how := range said.parts()[1:] { // beside its clips
		if how != "" {
			named++
		}
	}
	again := func(name, step string) []string {
		maps.DeleteFunc(p.Made, func(part, _ string) bool { return strings.HasPrefix(part, name) })
		return []string{step}
	}
	switch {
	case named != 1:
	case in.Mix.AIMusic && said.music != "":
		return again("music", "换一首配乐")
	case p.Effects != "" && said.effects != "":
		return again("effects", "重配音效")
	}
	return nil
}
