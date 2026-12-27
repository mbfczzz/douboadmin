package core

import (
	"regexp"
	"slices"
	"strings"
)

// No sound at all is asked for in many ways ("把声音去掉", "全程无声"). They all
// become the one word that the rest of the rules, and the video models, know.
// Only that of the video ("把@视频1的声音去掉") leaves new music or lines.

const mute, noSource = "静音", "去掉原声"

var (
	noSound = regexp.MustCompile(`^(?:请|帮我|给我|麻烦|还是|那就?|再|把|将|让|就)*(?P<source>[@＠]?视频\s*[0-9]+[里中上]?的?|原(?:视频|片)[里中上]?的?)?(?:(?:全程|全片|全部|整[个段条]|[这那][个段条])*(?:视频|成片|画面)?[里中上]?的?)?(?:` +
		`(?:不要|不用|不需要|别要|去掉|去除|删掉|删除|关掉|关闭|取消|消除)(?:有|出现?|发出|带)?(?:任何|所有|全部|一切)?(?P<its>[@＠]?视频\s*[0-9]+[里中上]?|原(?:视频|片)[里中上]?)?的?声音|别[出带有]声音|` +
		`(?:任何|所有|全部)?的?声音(?:都|也|全部?|直接|给我)*(?:不要|去掉|去除|删掉|删除|关掉|关闭|取消|消掉)|无声(?:视频|版本?)?|消音)(?:了|吧|就?行|就?好|就?可以|即可|[啊呀哦])*$`)
	// wantsSound has it back, whatever it is to be like.
	wantsSound = regexp.MustCompile(`声音[^` + clauseEnd + `不别]*(?:要|留|回|加上|打开)|(?:要|留|加|想|打开)[^` + clauseEnd + `不别]*声音`)
	// thisVoice is the one a result has: without it another may be wanted.
	thisVoice = regexp.MustCompile(`(?:这|那|现在)个?的?(?:声音|配音)`)
	onlyMute  = regexp.MustCompile(`(?m)^【声音】` + mute + `。?(?:\n|$)`)
)

// muted is a request in those words. Beside a wish for one sound the others
// are meant ("不要声音，配轻快的音乐"), so that stays as it was typed.
func muted(text string) string {
	lines := clauses(text)
	if !slices.ContainsFunc(lines, silent) {
		return text
	}
	return asMute(text, !slices.ContainsFunc(lines, func(line string) bool {
		return !silent(line) && (soundNote(line) || saidLine.MatchString(line))
	}))
}

func asMute(text string, all bool) string {
	return eachClause(text, func(part, _ string) string {
		it := named(noSound, strings.TrimSpace(part))
		switch {
		case !silent(part):
		case it["source"]+it["its"] != "":
			return noSource
		case it != nil && all:
			return mute
		}
		return part
	})
}

func silent(line string) bool {
	return noSound.MatchString(strings.TrimSpace(line)) && !thisVoice.MatchString(line)
}

// hears: a request over a silent version asks for some sound again. Restoring
// that of the original is read like any other step back.
func hears(request string) bool {
	return slices.ContainsFunc(clauses(request), func(line string) bool {
		sound := soundNote(line) || saidLine.MatchString(line)
		return sound && !silent(line) && !unmet.MatchString(line) && !containsAny(line, mute, "恢复", "还原") && !refuses(line) && !removes.MatchString(line) && (!keptLine(line) || wantsSound.MatchString(line))
	})
}

// withSound takes the silence out of the notes and the copy of that version.
func (p *facePlan) withSound() {
	p.Prompt = onlyMute.ReplaceAllString(p.Prompt, "")
	p.EditNotes = withoutLeftOvers(eachClause(p.EditNotes, func(part, _ string) string {
		if strings.TrimSpace(part) == mute {
			return leftOver
		}
		return part
	}))
}
