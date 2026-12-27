package core

import (
	"regexp"
	"slices"
	"strings"
)

// What was to come off stays after all, or is to go once more: "水印留着" over
// a plan that has "去掉水印", "把字幕加回来".

var (
	// staysOn has something stay after all, or come back ("水印留着", "不用去水印
	// 了", "把水印加回来"); putOff took it away.
	staysOn    = regexp.MustCompile(`^(?:保留|留着?|留下|恢复|还原|加回|` + leaveIt + `再?(?:` + offWord + `|去))(?P<a>.+)$|^(?P<b>.+?)(?:还是|就|都|也|要|先)*(?:保留|留着|留下|恢复|加回来|` + leaveIt + `再?(?:` + offWord + `|去))$`)
	putOff     = regexp.MustCompile(`^(?:` + offWord + `|[去删])(?P<a>.+)$|^(?P<b>.+?)` + midWay + `(?:` + offWord + `|[去删])$`)
	ofItsVideo = regexp.MustCompile(`^` + ofWhich)
	// maySay asks for it to stay, neverSaid that it was to go.
	maySay    = regexp.MustCompile(`^(.+?)(?:能不能|可不可以|能|可以)((?:都|也|先)*(?:保留|留着|留下|加回来|恢复))吗?$`)
	neverSaid = regexp.MustCompile(`^我?(?:又|可|并)?没有?(?:让|叫|说|要求)你?(?:要|再)?(?:` + offWord + `|去)([^` + clauseEnd + `的]+?)[啊呀呢]?$`)
	// theCaptions is them alone, capsOn puts some on ("把字幕加上", "要有字幕").
	theCaptions = regexp.MustCompile(`^` + ofWhich + `?` + whereOn + `?` + allThese + captions + `$`)
	capsOn      = regexp.MustCompile(`^(?:要?(?:带|配|打|补)上?|要有|打开)(?P<a>` + captions + `)$|^(?P<b>` + captions + `)(?:还是要的?|要的|(?:还是|也|都|要)*(?:[加带配打补]上去?|要有|打开|开启))$`)
)

// toStay is a line on what stays in plain words ("水印能留着吗" is "水印留着",
// "我没让你去水印" "不要去掉水印"), any other as it is.
func toStay(line string) string {
	return neverSaid.ReplaceAllString(maySay.ReplaceAllString(line, "$1$2"), "不要去掉$1")
}

// captionsOn is a clause that has the captions stay or come back ("字幕留着",
// "不用去字幕了"), or some put on, in the words that the rules for them know;
// "" for one that they read as it stands, and for any other.
func captionsOn(part string) string {
	if !strings.Contains(part, "字幕") || subtitlePreference(part) > 0 {
		return ""
	} else if part = toStay(strings.TrimSpace(part)); resultTold(part) {
		return ""
	}
	if on := named(capsOn, wishAlone(part)); on != nil {
		if told := "加上" + on["a"] + on["b"]; subtitlePreference(told) > 0 { // "带上中文字幕"
			return told
		}
		return "加上字幕"
	}
	things, stays := offThings(staysOn, part), []string{}
	for _, thing := range things { // "字幕和水印都留着"
		switch {
		case theCaptions.MatchString(thing):
		case ofSound(thing), named(staysOn, wishAlone(part))["a"] != "":
			stays = append(stays, "保留"+thing)
		default:
			stays = append(stays, thing+"留着")
		}
	}
	if len(stays) == len(things) {
		return ""
	}
	return strings.Join(append(stays, "保留字幕不变"), "，")
}

// withCaptions: a line has captions in the video.
func withCaptions(line string) bool { return subtitlePreference(line) > 0 || captionsOn(line) != "" }

// resultTold: how the result came out is told, not what is to be ("水印留着
// 了", "字幕还在").
func resultTold(line string) bool {
	return complains(line) || stated.MatchString(line) && !containsAny(line, "不", "别")
}

// offThings is what one of these is on, thing by thing.
func offThings(way *regexp.Regexp, line string) (things []string) {
	m := named(way, wishAlone(line))
	for _, thing := range itsJoint.Split(m["a"]+m["b"], -1) {
		if thing = ofItsVideo.ReplaceAllString(thing, ""); thing != "" {
			things = append(things, thing)
		}
	}
	return things
}

// namedBy: a thing goes by this name as well, which says less of where it is
// ("水印" for "右下角的水印"); one of a single character is that thing alone.
func namedBy(thing, name string) bool {
	return thing == name || len([]rune(name)) > 1 && strings.HasSuffix(thing, name)
}

// offAll: these notes take off every one of some things, each by the same name
// or, told: false, by one that says where it is ("右下角的水印" for "水印").
func offAll(notes, things []string, told bool) bool {
	return len(things) > 0 && !slices.ContainsFunc(things, func(thing string) bool {
		return !slices.ContainsFunc(notes, func(note string) bool {
			return slices.ContainsFunc(offThings(putOff, note), func(off string) bool { return namedBy(thing, off) || !told && namedBy(off, thing) })
		})
	})
}

// leftOn: a line has what an earlier one took off stay after all, and that one
// ends; or has it go once more, which changes nothing ("水印去掉" after "去掉水
// 印"). All of the sound has rules of its own.
func (t *turnReading) leftOn(line string) (found bool) {
	if offAll(t.old, offThings(putOff, line), true) {
		return true
	}
	if line = toStay(line); resultTold(line) {
		return false
	}
	things := offThings(staysOn, line)
	if startsWithAny(line, "保留字幕", "不要去掉字幕") {
		things = []string{"字幕"}
	}
	for _, thing := range things {
		for _, note := range t.old {
			now, cut := t.left[note]
			if !cut {
				now = note
			}
			if soundOff(now) || !offAll([]string{now}, []string{thing}, false) {
				continue
			}
			rest := slices.DeleteFunc(offThings(putOff, now), func(off string) bool { return namedBy(off, thing) || namedBy(thing, off) })
			if t.cut(note, line, thing); t.left[note] == "" && len(rest) > 0 { // "去掉水印和logo", then "logo留着"
				t.left[note] = "去掉" + strings.Join(rest, "和")
			}
			found = true
		}
	}
	return found
}
