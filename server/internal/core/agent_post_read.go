package core

import (
	"encoding/json"
	"regexp"
	"strconv"
	"strings"
)

// A 后期 plan as models write it: numbers as "12.5秒", a wish as true or as
// words, 英文 for 英语. Read here into what BindPost checks.

type postAsked struct {
	clips              []postCut
	joint, voice, say  string // say: the voice a 旁白 is read in
	speed, volume      float64
	ratio              string
	whole, erase       bool // whole: a new ratio keeps all of the picture
	effects, narration string
	music, file        string // what music to make; 音频N
	wantsMusic         bool
	translate, title   string
	subtitles          *PostSubtitles
	style              string // of the subtitles
	levels             PostLevels
	look               []string
	strange            bool // a colour there is none of
	logo               *PostLogo
	logoFile           string // 图片N
	postMoves                 // agent_post_moves.go
}

type postCut struct {
	video    string
	from, to float64
}

// lastPostPlan finds a reply's last 后期 plan: its place, and what it says.
func lastPostPlan(reply string) (at []int, fields map[string]any) {
	blocks := planFence.FindAllStringSubmatchIndex(reply, -1)
	for i := len(blocks) - 1; i >= 0; i-- {
		var v map[string]any
		if json.Unmarshal([]byte(reply[blocks[i][4]:blocks[i][5]]), &v) != nil {
			continue
		}
		if PostPlan(v["kind"]) {
			return blocks[i], v
		}
		if _, generation := v["prompt"]; generation {
			return nil, nil // a generation is planned after it: that is the card the user is shown
		}
	}
	return nil, nil
}

// brokenPost is a 后期 plan that cannot be read.
var brokenPost = regexp.MustCompile(`"kind"\s*:\s*"(?:post|后期)"`)

// restOfBroken is what is left of such a plan behind its fence.
var restOfBroken = regexp.MustCompile("^[^\n]*\"(?:scene|asset|line|onCamera|time)\"\\s*:[^\n]*(?:\n```)?")

// OnePlan leaves a reply its last plan. A 后期 plan before it, or one that
// cannot be read, would be shown as code, and the same one twice as two cards.
func OnePlan(reply string) string {
	blocks, last := planFence.FindAllStringSubmatchIndex(reply, -1), -1
	post, broken, prompts := make([]bool, len(blocks)), make([]bool, len(blocks)), make([]string, len(blocks))
	for i, b := range blocks {
		body := reply[b[4]:b[5]]
		var v map[string]any
		if json.Unmarshal([]byte(body), &v) != nil {
			broken[i] = strings.Contains(body, `"prompt"`)
			post[i] = brokenPost.MatchString(body)
			continue
		}
		_, generation := v["prompt"]
		prompts[i] = strings.TrimSpace(readText(v["prompt"], MaxPlanPromptChars))
		post[i] = PostPlan(v["kind"])
		if generation && prompts[i] == "" && last >= 0 { // nothing in it: the one before is the plan
			prompts[i] = prompts[last]
			continue
		}
		if post[i] || generation {
			last = i
		}
	}
	for i := len(blocks) - 1; i >= 0 && last >= 0; i-- {
		if i != last && (post[i] || broken[i] || prompts[i] != "" && prompts[i] == prompts[last]) {
			behind := strings.TrimLeft(reply[blocks[i][1]:], " \t\n")
			if broken[i] {
				behind = restOfBroken.ReplaceAllString(behind, "")
			}
			reply = strings.TrimSpace(strings.TrimRight(reply[:blocks[i][0]], " \t\n") + "\n\n" + behind)
		}
	}
	return reply
}

// PostPlan reports the kind of a 后期 plan.
func PostPlan(kind any) bool { return kind == "post" || kind == "后期" }

// HasPostPlan: a reply plans 后期, not a generation.
func HasPostPlan(reply string) bool {
	at, _ := lastPostPlan(reply)
	return at != nil
}

func readSeconds(raw any) float64 {
	switch v := raw.(type) {
	case float64:
		return max(v, 0)
	case string:
		if min, sec, ok := strings.Cut(strings.ReplaceAll(v, "：", ":"), ":"); ok { // 1:05
			m, _ := strconv.ParseFloat(strings.TrimSpace(min), 64)
			return m*60 + readSeconds(sec)
		}
		n, _ := strconv.ParseFloat(strings.TrimRight(strings.TrimSpace(v), "秒sS倍xX% "), 64)
		return max(n, 0)
	}
	return 0
}

func readYes(raw any) bool {
	s, _ := raw.(string)
	return raw == true || containsAny(s, "true", "是", "auto", "自动")
}

// wordFor is the choice a plan means, by its name or as people say it. Words
// that fit two are the first one's: 黑底白字 is the box, 底部居中 the bottom.
func wordFor(raw any, table [][]string) string {
	text := strings.ToLower(readText(raw, 40))
	for _, row := range table {
		if text == row[0] || text != "" && containsAny(text, row[1:]...) {
			return row[0]
		}
	}
	return ""
}

// saidAs is how people say one of a table's choices.
func saidAs(word string, table [][]string) string {
	for _, row := range table {
		if row[0] == word {
			return row[1]
		}
	}
	return ""
}

// Each row is a choice's name, then how it is said.
var postWords = struct{ voice, ratio, language, place, corner, size, style [][]string }{
	voice: [][]string{{"vocal", "只留人声", "保留人声"}, {"backing", "去人声", "去掉人声", "伴奏"}, {"mute", "静音", "去掉原声", "去原声", "去音频", "去掉音频", "去掉声音", "无声", "消音", "none"}},
	ratio: [][]string{{"3:4", "3:4", "3：4"}, {"4:3", "4:3", "4：3"}, {"9:16", "9:16", "9：16", "竖"}, {"16:9", "16:9", "16：9", "横"}, {"1:1", "1:1", "1：1", "方"}},
	language: [][]string{{"英语", "英语", "英文", "english"}, {"日语", "日语", "日文", "japanese"}, {"韩语", "韩语", "韩文", "korean"}, {"法语", "法语", "法文"},
		{"德语", "德语", "德文"}, {"俄语", "俄语", "俄文"}, {"泰语", "泰语", "泰文"}, {"西班牙语", "西班牙", "西语"}, {"葡萄牙语", "葡萄牙", "葡语"},
		{"阿拉伯语", "阿拉伯", "阿语"}, {"印尼语", "印尼", "印度尼西亚"}, {"越南语", "越南"}, {"普通话", "普通话", "中文", "国语", "chinese"}},
	place:  [][]string{{"top", "上方", "顶部"}, {"bottom", "下方", "底部"}, {"middle", "中间", "居中"}},
	corner: [][]string{{"top-left", "左上"}, {"top-right", "右上"}, {"bottom-left", "左下"}, {"bottom-right", "右下"}},
	size:   [][]string{{"normal", "正常", "适中", "中等", "中号"}, {"large", "大"}, {"small", "小"}},
	style:  [][]string{{"box", "黑底"}, {"bold", "黄"}, {"classic", "白字", "白色"}, {"bold", "大字"}},
}

func readPost(v map[string]any) (p postAsked) {
	object := func(raw any) map[string]any { m, _ := raw.(map[string]any); return m }
	clips, _ := v["clips"].([]any)
	if len(clips) == 0 && (v["video"] != nil || v["from"] != nil || v["to"] != nil) {
		clips = []any{v}
	}
	for _, raw := range clips {
		if name, ok := raw.(string); ok {
			raw = map[string]any{"video": name}
		}
		if c := object(raw); c != nil && len(p.clips) < MaxPostClips+1 {
			p.clips = append(p.clips, postCut{readText(c["video"], 40), readSeconds(c["from"]), readSeconds(c["to"])})
		}
	}
	p.readMoves(v)
	p.speed, p.ratio = readSeconds(v["speed"]), wordFor(v["ratio"], postWords.ratio)
	if fit := readText(v["fit"], 20); !containsAny(fit, "不完整", "铺满", "crop") {
		p.whole = containsAny(fit, "whole", "完整", "不裁", "虚化", "留边", "contain")
	}
	p.erase, p.voice = readYes(v["erase"]), wordFor(v["voice"], postWords.voice)
	if p.effects = readText(v["effects"], MaxPostNote); p.effects == "" && v["effects"] == true {
		p.effects = "按画面配上动作声和环境声"
	}
	p.volume = 30
	switch music := v["music"].(type) {
	case bool:
		p.wantsMusic = music
	case string:
		p.wantsMusic, p.music = music != "", readText(music, MaxMusicNote)
	case map[string]any:
		p.wantsMusic, p.music, p.file = len(music) > 0, readText(music["note"], MaxMusicNote), strings.TrimLeft(readText(music["file"], 60), "@＠")
		if music["volume"] != nil {
			p.volume = readVolume(music["volume"])
		}
	}
	p.wantsMusic = p.wantsMusic && p.volume > 0
	if p.volume > 0 && p.volume <= 1 { // told as 0.3
		p.volume *= 100
	}
	p.narration = readText(v["narration"], MixScriptLimit)
	if n := object(v["narration"]); n != nil {
		p.narration, p.say = readText(n["text"], MixScriptLimit), strings.NewReplacer("\n", " ", "“", "", "”", "", `"`, "").Replace(readText(n["voice"], 40))
	}
	if to := readText(v["translate"], 20); to != "" {
		if p.translate = wordFor(to, postWords.language); p.translate == "" {
			p.translate = to
		}
	}
	p.title = readText(v["titleText"], MaxPostTitle)
	p.readSubtitles(v["subtitles"])
	p.readLayers(v)
	return p
}

// saidSubtitles reads 黑底, 黄色大字 or 顶部: how they look, said in a word.
func saidSubtitles(text string) map[string]any {
	words := map[string]any{}
	for name, table := range map[string][][]string{"position": postWords.place, "size": postWords.size, "style": postWords.style} {
		if word := wordFor(text, table); word != "" {
			words[name] = word
		}
	}
	return words
}

func (p *postAsked) readSubtitles(raw any) {
	s, _ := raw.(map[string]any)
	if text, _ := raw.(string); len(saidSubtitles(text)) > 0 {
		s = saidSubtitles(text)
	}
	if s == nil && !readYes(raw) {
		return
	}
	p.subtitles = &PostSubtitles{Position: wordFor(s["position"], postWords.place), Size: wordFor(s["size"], postWords.size)}
	p.style = wordFor(s["style"], postWords.style)
	lines, _ := s["lines"].([]any)
	last := 0.0
	for _, raw := range lines {
		l, _ := raw.(map[string]any)
		line := PostLine{Text: strings.Join(strings.Fields(readText(l["text"], 100)), " "), At: max(readSeconds(l["at"]), last), To: readSeconds(l["to"])}
		if line.Text != "" && line.To-line.At >= 0.1 && len(p.subtitles.Lines) < MaxPostLines {
			p.subtitles.Lines, last = append(p.subtitles.Lines, line), line.To
		}
	}
	if len(lines) > 0 && len(p.subtitles.Lines) == 0 && !readYes(s["auto"]) {
		p.subtitles = nil // told no time to show them at
	}
}
