package director

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"doubo/server/internal/core"
)

// DraftField keeps the plan as it was handed over inside the card's JSON, for
// the next edit to start from. The app reads the fields it knows and passes
// over this one.
const DraftField = "draft"

// MarkField is beside it: which card it is the plan of. One that was changed
// since by another hand says something else.
const MarkField = "draftOf"

// Mark tells cards apart by what they say.
func Mark(prompt, duration, ratio, resolution any) string {
	return fmt.Sprintf("%x", sha256.Sum256([]byte(fmt.Sprint(prompt, "|", duration, "|", ratio, "|", resolution))))[:12]
}

// Card is the plan as the app and the video models take it: the JSON of its
// ```plan block, and what the user has to be told that only sums can tell.
func (f Facts) Card(p Plan) (string, []string, error) {
	fields := map[string]any{"kind": p.Kind, "title": p.Title, "ratio": p.Ratio, "resolution": p.Resolution, DraftField: p}
	if p.Title == "" {
		fields["title"] = "创作方案"
	}
	if p.Ratio == "" {
		fields["ratio"] = "9:16"
	}
	notes, err := []string{}, error(nil)
	switch {
	case p.Kind == "image":
		fields["prompt"] = p.still()
	case p.Original != nil && p.Original.Use == "change":
		if err = f.changed(p, fields); p.WhoIsWho() != "" {
			notes = append(notes, p.WhoIsWho())
		}
		if p.Original.silent() && len(p.Original.Swaps) > 0 {
			notes = append(append(notes, core.RevoiceNote), f.pace(p.runs(f))...)
		}
	default:
		notes = f.filmed(p, fields)
	}
	if n := len([]rune(fmt.Sprint(fields["prompt"]))); err == nil && n > core.MaxPlanPromptChars {
		err = fmt.Errorf("方案写成提示词有 %d 个字，最多 %d 个。各镜的 picture、camera 和 cast 写短一些，台词不动。", n, core.MaxPlanPromptChars)
	}
	if err != nil {
		return "", nil, err
	}
	fields[MarkField] = Mark(fields["prompt"], fields["duration"], fields["ratio"], fields["resolution"])
	var out bytes.Buffer
	enc := json.NewEncoder(&out)
	enc.SetEscapeHTML(false)
	err = enc.Encode(fields)
	return strings.TrimSpace(out.String()), notes, err
}

// Outline tells the user what the videos of a series are to have in them, as
// much of it as there is room for: the card shows the first alone.
func (s *Series) Outline() string {
	rows, room := []string{}, max(90, 1000/max(1, len(s.Parts)))
	for i, p := range s.Parts {
		row := fmt.Sprintf("第 %d 段", i+1)
		if p.Title != "" {
			row += "《" + strings.Trim(p.Title, "《》") + "》"
		}
		story := strings.Join(strings.Fields(p.Story), " ")
		if short := clip(story, room); short != story {
			story = short + "…"
		}
		rows = append(rows, fmt.Sprintf("%s，%d 秒：%s", row, p.Seconds, story))
	}
	return fmt.Sprintf("一共 %d 段，这张卡是第 1 段，做好后说「接着拍」再出下一段：\n", len(s.Parts)) + strings.Join(rows, "\n")
}

// row is one labelled row of a prompt, nothing where there is nothing to say.
func row(tag, text string) string {
	if text = ended(text); text == "" {
		return ""
	}
	return "【" + tag + "】" + text
}

// ended is a text with a full stop behind it. One inside the quotes at its end
// will do ("他说：“走。”"), the quotes alone will not ("写着“自带板凳”").
func ended(s string) string {
	s = strings.TrimRight(strings.TrimSpace(marked(s)), "，、, ")
	if last := strings.TrimRight(s, "”」』\"’"); s != "" && !strings.HasSuffix(last, "…") && !strings.ContainsAny(lastOf(last), ".!?。！？；") {
		s += "。"
	}
	return s
}

func joined(rows ...string) string { return joinedBy("\n", rows...) }

func joinedBy(sign string, parts ...string) string {
	return strings.Join(slices.DeleteFunc(parts, func(s string) bool { return strings.TrimSpace(s) == "" }), sign)
}

func (p Plan) rules() string {
	list := []string{}
	for _, r := range p.Rules {
		if r = strings.TrimRight(strings.TrimSpace(r), "。；;，,"); r != "" {
			list = append(list, r)
		}
	}
	return strings.Join(list, "；")
}

// cast tells who is who by which files: the one place that does.
func (p Plan) cast() string {
	list := []string{}
	for _, r := range p.Cast {
		files := []string{}
		for _, n := range r.Files {
			files = append(files, "@"+n)
		}
		s := strings.TrimSpace(r.Name)
		if len(files) > 0 {
			use := r.Use
			if use == "" {
				use = "以图为准"
			}
			s += "：" + strings.Join(files, "、") + "（" + use + "）"
			if r.Look != "" {
				s += "，" + r.Look
			}
		} else if about := joinedBy("，", r.Look, r.Use); about != "" {
			s += "：" + about
		}
		list = append(list, strings.TrimRight(s, "。；"))
	}
	return strings.Join(list, "；")
}

func (p Plan) still() string {
	words, look := written.MatchString(p.Picture) || unquoted.MatchString(p.Picture), strings.Trim(p.Letters, "。；，, ")
	p.Rules = slices.Clone(p.Rules)
	switch {
	case words && p.Captions != "" || p.Captions == "only": // a sign with a name on it, and nothing else; not somebody who shows a “耶”
		p.Rules = append(p.Rules, "画面里只有写明的那几个字，一字不差，没有其他文字")
	case p.Captions == "none":
		p.Rules, look = append(p.Rules, "画面里不出现任何文字"), ""
	}
	if look != "" {
		p.Rules = append(p.Rules, "图上的字："+look)
	}
	return joined(ended(p.Picture), row("主体", p.cast()), row("场景", p.Scene), row("光线", p.Light), row("色彩", p.Color), row("风格", p.Style), row("约束", p.rules()))
}
