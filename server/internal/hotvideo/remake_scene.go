package hotvideo

import (
	"doubo/server/internal/core"
	"doubo/server/internal/vision"
	"fmt"
	"strings"
)

// scene is an ordinary remake or a product swap in the Agent's template
// rows: the source sentence first (clients read the way the video is used
// there), then 【约束】, 【修改】, 【环境】, 【风格】 and 【声音】; the shots
// follow under 【动作】. What the user asked goes under the row it speaks
// to, in place of that row's default.
type scene struct{ source, change, rules, place, feel, voice string }

// sceneFor: without swaps the remake copies the original. With them @视频1
// lends only its movement, camera, pacing and setting: told to "复刻同款",
// or not told which subject in @视频1 each picture replaces, a model plays
// the original back and uses the pictures for an opening shot. So each swap
// names the original subject (never describes it: its look in the text
// draws it again), and the pictures are only looks.
func sceneFor(b *vision.Breakdown, seconds, images int, swaps []Swap) scene {
	shots := b != nil && len(b.Shots) > 0
	s := scene{voice: "台词和声音以@视频1为准"}
	if shots {
		s.voice = "不新增口播或对白"
		for _, shot := range b.Shots {
			if strings.TrimSpace(shot.Speech) != "" {
				s.voice = "人物台词按下面分镜里的原话，不新增其他口播或对白"
				break
			}
		}
	}
	style := ""
	if b != nil {
		style = strings.TrimRight(strings.TrimSpace(b.Style), "。.")
	}
	if style != "" {
		s.feel = style + "。"
	}
	only := "只提供长相和外观，不作为开场画面，画面里不要出现图片中的背景、姿势和构图；从第一秒起就是@视频1的场景。"
	switch {
	case len(swaps) == 0 && images == 0:
		s.source = fmt.Sprintf("参考@视频1的画面结构、镜头运动和节奏，复刻一条 %d 秒的同款视频。", seconds)
	case len(swaps) == 0:
		pictures := make([]string, images)
		for i := range pictures {
			pictures[i] = fmt.Sprintf("@图片%d", i+1)
		}
		s.source = fmt.Sprintf("参考@视频1的镜头顺序、运镜、构图与节奏，生成一条 %d 秒的视频。", seconds)
		s.change = "把@视频1中的商品或人物换成" + strings.Join(pictures, "、") + "中的商品或人物，外观以图片为准，不要沿用@视频1中原来的样子。"
		s.rules = core.FullTimeline + "图片" + only
	case !shots:
		cast := make([]string, len(swaps))
		for i, w := range swaps {
			cast[i] = "把@视频1中的" + w.Name + "整个换成" + pictureOf(b, w) + looked(w)
		}
		s.source = fmt.Sprintf("参考@视频1的镜头顺序、运镜、构图与节奏，生成一条 %d 秒的视频。", seconds)
		s.change = strings.Join(cast, "；") + "。被替换的人物和商品一律以图片为准，不要沿用@视频1中原来的长相、发型和样子；没有替换的保持@视频1的样子。"
		s.rules = core.FullTimeline + "参考图" + only
	default:
		cast := make([]string, len(swaps))
		product := false
		for i, w := range swaps {
			cast[i] = "将@视频1中的" + w.Name + "替换为" + pictureOf(b, w) + looked(w)
			product = product || kindOf(b, w.Name) == "product"
		}
		s.source = fmt.Sprintf("参考@视频1，生成一条 %d 秒的视频：保持原视频的画面比例、机位、镜头顺序、运镜、构图与节奏。", seconds)
		s.change = "仅" + strings.Join(cast, "，") + "；其他人物、商品和场景保持@视频1的样子。"
		s.rules = core.FullTimeline
		if product {
			s.rules += "商品严格匹配各自参考图的形状、颜色、材质、包装和文字图案，大小比例、摆放位置和手持方式跟随原片。"
		}
		s.rules += "参考图只提供外观，不保留图片里的背景、姿势和手势，也不作为开场画面。保留原片当时的支撑面、遮挡顺序和接触关系。按实际位置延续投影与反射。"
		s.place = "保留原视频的场景与环境" + placesOf(b) + "，背景布局、透视关系与光线方向跟随@视频1，不增加舞台或其他特效，不新增快切、环绕或推拉镜头。"
		s.feel = "画面质感与@视频1一致"
		if style != "" {
			s.feel += "（" + style + "）"
		}
		s.feel += "，动作连续自然，画面清晰。"
	}
	return s
}

func looked(s Swap) string {
	if look := strings.TrimRight(strings.TrimSpace(s.Look), "。."); look != "" {
		return "（" + look + "）"
	}
	return ""
}

// head is the rows above the shots, with the request filed in.
func (s scene) head(req core.EditInstructions) string {
	kept, sound, changes := req.SortedNotes()
	var setting, look, other []string
	for _, n := range changes {
		switch {
		case containsAny(n, "背景", "场景", "环境", "地点", "室内", "室外"):
			setting = append(setting, n)
		case containsAny(n, "色调", "风格", "滤镜", "黑白", "画风", "光线", "质感", "胶片", "复古"):
			look = append(look, n)
		default:
			other = append(other, n)
		}
	}
	rows := []string{s.source, "【约束】" + s.rules + core.SteadyFrame + listed(kept, "，") + core.RemakeCleanFrame}
	if change := s.change + listed(other, "；"); change != "" {
		rows = append(rows, "【修改】"+change)
	}
	for _, row := range [][3]string{{"【环境】", listed(setting, "；"), s.place}, {"【风格】", listed(look, "；"), s.feel}, {"【声音】", listed(sound, "；"), s.voice + "。"}} {
		if text := or(row[1], row[2]); text != "" {
			rows = append(rows, row[0]+text)
		}
	}
	return strings.Join(rows, "\n")
}

// listed joins the notes as one sentence ("" for none).
func listed(notes []string, sep string) string {
	if len(notes) == 0 {
		return ""
	}
	return strings.Join(notes, sep) + "。"
}

func or(a, b string) string {
	if a != "" {
		return a
	}
	return b
}

func containsAny(s string, words ...string) bool {
	for _, w := range words {
		if strings.Contains(s, w) {
			return true
		}
	}
	return false
}
