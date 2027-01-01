package director

import (
	"fmt"
	"slices"
	"strings"
)

// Maker is what one model makes, and from what.
type Maker struct {
	Name    string
	Seconds []int    // the lengths it makes, none: any
	Sizes   []string // 720p, 2K
	Ratios  []string // 9:16
	Takes   []string // kinds of files it goes by: image, video, audio
	Longest float64  // of a video that it goes by
	Sounds  float64  // the most of the sounds that it goes by, together
}

// series: its videos add up to what was asked, and each can be made.
func (f Facts) series(p Plan) []Problem {
	s := p.Series
	if s == nil {
		return nil
	}
	if len(s.Parts) < 2 {
		return []Problem{hard("series 至少两段；只有一条视频就把 series 设成 null。")}
	}
	sum, list := 0, []string{}
	for i, part := range s.Parts {
		sum += part.Seconds
		list = append(list, itoa(part.Seconds))
		if part.Seconds < 1 || len(f.Makers) > 0 && !slices.ContainsFunc(f.Makers, func(m Maker) bool { return len(m.Seconds) == 0 || slices.Contains(m.Seconds, part.Seconds) }) {
			return []Problem{hard(fmt.Sprintf("第 %d 段写了 %d 秒，没有模型能做这个时长。", i+1, part.Seconds))}
		}
	}
	if s.Total > 0 && sum != s.Total {
		return []Problem{hard(fmt.Sprintf("各段是 %s 秒，加起来 %d 秒，用户要的总长是 %d 秒。重新分配。", strings.Join(list, "、"), sum, s.Total))}
	}
	return nil
}

func (f Facts) takes(m Maker, p Plan, kinds map[string]bool) bool {
	for kind := range kinds {
		if kind != "" && !slices.Contains(m.Takes, kind) {
			return false
		}
	}
	sounds := 0.0
	for _, n := range p.Files() {
		if v := f.Files[n]; v.Kind == "video" && v.Seconds > m.Longest+0.05 {
			return false
		} else if v.Kind == "audio" {
			sounds += v.Seconds
		}
	}
	return m.Sounds == 0 || sounds <= m.Sounds+0.05
}

// runs is a sorted list of numbers in short: 4–30、60.
func runs(list []int) string {
	list = slices.Compact(slices.Clone(list))
	out := []string{}
	for i := 0; i < len(list); {
		k := i
		for k+1 < len(list) && list[k+1] == list[k]+1 {
			k++
		}
		if k > i {
			out = append(out, itoa(list[i])+"–"+itoa(list[k]))
		} else {
			out = append(out, itoa(list[i]))
		}
		i = k + 1
	}
	return strings.Join(out, "、")
}

// Makes tells the model what the video models make.
func (f Facts) Makes() string {
	if len(f.Makers) == 0 {
		return ""
	}
	words := map[string]string{"image": "图片", "video": "视频", "audio": "音频"}
	b := strings.Builder{}
	b.WriteString("\n现在的视频模型能做的（供你定时长和清晰度，不要向用户罗列；系统会按方案挑模型）：")
	for _, m := range f.Makers[:min(len(f.Makers), 10)] {
		parts := []string{}
		if len(m.Seconds) > 0 {
			list := slices.Clone(m.Seconds)
			slices.Sort(list)
			parts = append(parts, runs(list)+" 秒")
		}
		if len(m.Sizes) > 0 {
			parts = append(parts, strings.Join(m.Sizes, "、"))
		}
		takes := []string{}
		for _, kind := range m.Takes {
			word := words[kind]
			if kind == "video" {
				word += fmt.Sprintf("（最长 %g 秒）", m.Longest)
			} else if kind == "audio" && m.Sounds > 0 {
				word += fmt.Sprintf("（合计最长 %g 秒）", m.Sounds)
			}
			takes = append(takes, word)
		}
		if len(takes) > 0 {
			parts = append(parts, "可带"+strings.Join(takes, "、"))
		} else {
			parts = append(parts, "只能用文字")
		}
		b.WriteString("\n- " + m.Name + "：" + strings.Join(parts, "；"))
	}
	return b.String()
}
