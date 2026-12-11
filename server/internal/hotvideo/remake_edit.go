package hotvideo

import (
	"doubo/server/internal/vision"
	"fmt"
	"math"
	"strconv"
	"strings"
)

// A remake that replaces someone or something edits @视频1 (the original's
// opening, sent without its sound) instead of shooting it again from a
// retold storyboard: the text says what changes, the video keeps the rest.
// So no shot is described again; only where the replaced ones appear and
// the lines said (the clip carries no voice) are listed, at the original's
// own times within the seconds made.

// editSource is "编辑@视频1" and how its length meets the one made: shorter
// (the clip is the original's opening: that part), or longer (an original
// shorter than any length the model makes: it runs on naturally). A length
// not recorded is the shots' own span.
func editSource(b *vision.Breakdown, o Original, seconds int) string {
	length := o.Duration
	if length <= 0 && b != nil && len(b.Shots) > 0 {
		length = b.Shots[len(b.Shots)-1].End
	}
	switch {
	case length > float64(seconds)+0.5:
		return fmt.Sprintf("编辑@视频1（原片前 %d 秒）", seconds)
	case length > 0 && float64(seconds) > length+0.5:
		return fmt.Sprintf("编辑@视频1（原片约 %s 秒，成片 %d 秒：原片结束后在同一场景里自然延续动作，不新增情节）", strconv.FormatFloat(math.Round(length*10)/10, 'f', -1, 64), seconds)
	}
	return "编辑@视频1"
}

// said: some line of dialogue is listed; voiceLine is what is voiced then.
func said(lines []string) bool {
	for _, l := range lines {
		if strings.Contains(l, "台词“") {
			return true
		}
	}
	return false
}

func voiceLine(lines []string) string {
	if said(lines) {
		return "人物台词按下面列出的原话，不新增其他口播、对白或字幕。"
	}
	return "不新增口播、对白或字幕。"
}

// editKeep is everything the edit leaves as the original has it.
const editKeep = "其余人物、商品、动作与动作顺序、机位与运镜、构图、画面比例、节奏、场景和光线都保持原片不变，不增加舞台或其他特效，不新增快切、环绕或推拉镜头。"

// faceBinding pins each replaced person's face to their picture in every
// appearance, as the Agent's remake plans do.
func faceBinding(b *vision.Breakdown, swaps []Swap) string {
	lines := []string{}
	for _, s := range swaps {
		if kindOf(b, s.Name) == "person" {
			lines = append(lines, fmt.Sprintf("%s在每次出镜时的脸型、五官和面部轮廓均以@图片%d为准，侧脸、转头和表情变化时保持一致。", pictureOf(b, s), s.Picture))
		}
	}
	if len(lines) == 0 {
		return ""
	}
	return "【人脸参考】" + strings.Join(lines, "")
}

// editLines: within the seconds made, when each replaced one is on screen
// and what is said (as said), "0–3秒：出镜 @图片1中的人物；台词“…”".
func editLines(b *vision.Breakdown, seconds int, swaps []Swap) []string {
	if b == nil {
		return nil
	}
	// Who is on screen, as the names are replaced elsewhere (marks only in
	// v3 shots; a kept 男主角 never counts for a swapped 主角).
	put := swapper(b, swaps)
	out := []string{}
	for _, s := range b.Shots {
		if s.Start >= float64(seconds) {
			break
		}
		from := int(math.Floor(s.Start))
		to := max(from+1, min(seconds, int(math.Ceil(s.End))))
		seen := []string{}
		text := put(s.Scene + "，" + s.Action)
		for _, w := range swaps {
			if p := pictureOf(b, w); strings.Contains(text, p) && !strings.Contains(strings.Join(seen, "、"), p) {
				seen = append(seen, p)
			}
		}
		parts := []string{}
		if len(seen) > 0 {
			parts = append(parts, "出镜 "+strings.Join(seen, "、"))
		}
		if said := strings.TrimSpace(s.Speech); said != "" {
			parts = append(parts, "台词“"+said+"”")
		}
		if len(parts) > 0 {
			out = append(out, fmt.Sprintf("%d–%d秒：%s", from, to, strings.Join(parts, "；")))
		}
	}
	return out
}

// editPrompt puts the lines under the head (dropped from the end when over
// the limit: the head and the closing requirement stay whole).
func editPrompt(head, title string, lines []string, tail string, limit int) string {
	build := func(n int) string {
		text := head
		if n > 0 {
			text += "\n" + title + "\n" + strings.Join(lines[:n], "\n")
		}
		if tail != "" {
			text += "\n" + tail
		}
		return text
	}
	for n := len(lines); n > 0; n-- {
		if text := build(n); limit <= 0 || runes(text) <= limit {
			return text
		}
	}
	return cut(build(0), limit)
}
