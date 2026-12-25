package core

// What of a 后期 plan can be done as this server and 模型管理 are set up now.

const (
	lostLogo = "加 logo（没找到图片）"
	lostLook = "这种色调"
)

// postFields: which fields of a plan ask for what cannot be done.
var postFields = map[string][]string{"去字幕": {"erase"}, "自动识别字幕": {"subtitles"}, "配音效": {"effects"}, "生成配乐": {"music"},
	"旁白": {"narration"}, "翻译": {"translate"}, "分离人声": {"voice"}, "找到这段音乐": {"music"}, lostLogo: {"logo"}, lostLook: {"look"},
	"剪掉停顿": {"tight"}, "降噪": {"clean"}}

// allow takes out what cannot be done now, and names it. A sound the finished
// 后期 it changes has already (had) is there, whatever can be made now.
func (r *Reel) allow(p *postAsked, had postAsked) (missing []string) {
	t := r.Tools
	lose := func(lost bool, name string) bool {
		if lost {
			missing = append(missing, name)
		}
		return lost
	}
	if lose(p.erase && !t.Erase, "去字幕") {
		p.erase = false
	}
	if lose(p.tight && !had.tight && !t.Tight, "剪掉停顿") {
		p.tight = false
	}
	if lose(p.clean && !had.clean && !t.Clean, "降噪") {
		p.clean = false
	}
	if lose(p.effects != "" && p.effects != had.effects && !t.Dub, "配音效") {
		p.effects = had.effects
	}
	same := had.wantsMusic && had.file == "" && p.music == had.music
	if lose(p.wantsMusic && p.file == "" && !same && !t.Dub, "生成配乐") || lose(p.wantsMusic && p.file != "" && storedAs(r.Sounds, p.file) == "", "找到这段音乐") {
		p.wantsMusic, p.music, p.file, p.volume = had.wantsMusic, had.music, had.file, had.volume
	}
	if lose(p.narration != "" && (p.narration != had.narration || p.say != had.say) && !t.Reads(), "旁白") {
		p.narration, p.say = had.narration, had.say
	}
	if lose(p.translate != "" && p.translate != had.translate && !t.Translate, "翻译") {
		p.translate = had.translate
	}
	if lose((p.voice == "vocal" || p.voice == "backing") && p.voice != had.voice && !t.Separate, "分离人声") {
		p.voice = had.voice
	}
	if p.translate != "" { // it has the voices already
		p.voice = ""
	}
	if s := p.subtitles; lose(s != nil && len(s.Lines) == 0 && !t.Hear && p.narration == "", "自动识别字幕") {
		if p.subtitles = nil; had.subtitles != nil && len(had.subtitles.Lines) > 0 {
			p.subtitles, p.style = had.subtitles, had.style
		}
	}
	if lose(p.logo != nil && p.logo.Text == "" && storedAs(r.Pictures, p.logoFile) == "", lostLogo) {
		p.logo, p.logoFile = had.logo, had.logoFile
	}
	if lose(p.strange, lostLook) && len(p.look) == 0 {
		p.look = had.look
	}
	return missing
}
