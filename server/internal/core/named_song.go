package core

import "regexp"

// A film cannot sing or play a certain song: the melody comes out as another.
// Users who are not told so pay for it twice ("我让你吹的铁血丹心呀").

var namedSong = regexp.MustCompile(`(?:唱|歌|曲|吹|弹|奏|旋律|音乐|配乐|原声|(?i:bgm))[^` + clauseEnd + `]{0,12}《[^》\n]{1,20}》|《[^》\n]{1,20}》[^` + clauseEnd + `]{0,8}(?:歌|曲|旋律|原唱|伴奏|音乐)|` +
	`(?:曲子|歌曲|歌名)(?:就?是|叫|选|用|[：:])\s*[\p{Han}A-Za-z]{2,}|首歌(?:就?是|叫)?[：:，、 ]?[^` + clauseEnd + `歌送男女这那要能我你他她它做当作用来的]\p{Han}{2,}|` +
	`(?:[唱吹弹奏]的(?:就?是|叫)|让你[唱吹弹奏]的)[^` + clauseEnd + `那这一几什我你他她它]\p{Han}{2,12}|(?:想|要|来|会)唱(?:的是)?[^` + clauseEnd + `歌得出完起着一的到这那几首给成]\p{Han}{2,12}`)

// SongNote has the user told, on a turn that names one. sounds: the project has
// audio, which may be that song.
func SongNote(message string, sounds bool) string {
	if sounds || !namedSong.MatchString(unspoken(message)) {
		return ""
	}
	return "【指定歌曲】用户点了某一首歌或曲子时：生成的视频唱不出、奏不出它的原旋律和原唱，只能做出相近的气氛。先用一句话向用户说清这一点，不说能按原曲来；要用原曲，请他上传这首歌的音频做参考，或成片后再把歌配上去。"
}
