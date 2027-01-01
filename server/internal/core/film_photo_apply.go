package core

import (
	"encoding/json"
	"regexp"
	"slices"
	"strings"
)

type castPictureEdit struct {
	pics             []string
	pattern, reverse *regexp.Regexp
	longer           []string
}

// Match just the reference following a role name. In particular an
// exchange of pictures cannot be made by globally replacing 1→2 then 2→1.
func actorPicture(name string) *regexp.Regexp {
	return regexp.MustCompile(regexp.QuoteMeta(name) + `\s*(?:[（(]\s*|(?:的?(?:长相和发型|脸部|外貌|人脸|形象|长相|样子|样式|造型|外观))?(?:只|仅|统一)?(?:为|以|用|使用|采用|照|参考|是|来自|按|[:：])\s*)(` + castFiles + `)`)
}

func (e castPictureEdit) bind(s string) string {
	return outsideQuotes(s, func(text string) string {
		var changes []edit
		for _, direction := range []*regexp.Regexp{e.pattern, e.reverse} {
			for _, a := range direction.FindAllStringSubmatchIndex(text, -1) {
				if direction == e.pattern && endsWithAny(text[:a[0]], e.longer...) {
					continue // 店员 is not the end of 女店员
				}
				if borrowObject.MatchString(text[a[1]:]) || endsWithAny(text[:a[0]], "取消", "禁止", "不要", "不是", "不用") {
					continue
				}
				if direction == e.reverse && !roleEnd.MatchString(text[a[1]:]) {
					continue
				}
				if !slices.Equal(pictureRefs(text[a[2]:a[3]]), e.pics) {
					changes = append(changes, edit{a[2], a[3], "@" + strings.Join(e.pics, "、@")})
				}
			}
		}
		return withEdits(text, changes)
	})
}

var roleEnd = regexp.MustCompile(`^(?:$|[\s，。；！？、,;！(（【】）)]|的?(?:长相|脸部|面部|参考图?|样子|外貌|形象|造型|外观))`)

func (set rolePhotos) apply(f *Film, prompt, shots string) (string, string) {
	var rules []castPictureEdit
	for i, r := range f.Cast {
		photos := set[r.Name]
		if r.Name == "" || len(photos) == 0 {
			continue
		}
		f.Cast[i].Image = photos[0]
		before := regexp.MustCompile(`(` + castFiles + `)\s*(?:是|为|作为|对应|用作|用来做|[:：])\s*` + regexp.QuoteMeta(r.Name))
		rule := castPictureEdit{pics: photos, pattern: actorPicture(r.Name), reverse: before}
		for _, other := range f.Cast {
			if prefix, ok := strings.CutSuffix(other.Name, r.Name); ok && prefix != "" {
				rule.longer = append(rule.longer, prefix)
			}
		}
		rules = append(rules, rule)
		prompt = rule.bind(prompt)
		for j, p := range f.Parts {
			f.Parts[j].Story = rule.bind(p.Story)
		}
	}
	if len(rules) == 0 || shots == "" {
		return prompt, shots
	}
	var rows []map[string]json.RawMessage
	if json.Unmarshal([]byte(shots), &rows) != nil {
		return prompt, shots
	}
	for _, row := range rows {
		scene, _ := readRaw(row["scene"]).(string)
		before := scene
		for _, rule := range rules {
			scene = rule.bind(scene)
		}
		if scene != before {
			row["scene"] = Data(scene)
		}
		asset, _ := readRaw(row["asset"]).(string)
		if len(pictureRefs(canonicalFiles(asset))) == 0 || containsAny(asset, "视频", "音频") {
			continue
		}
		var actor string
		for _, r := range f.Cast {
			if r.Name != "" && strings.Contains(unspoken(scene), r.Name) {
				if actor != "" {
					actor = ""
					break
				}
				actor = r.Name
			}
		}
		if wanted := set[actor]; len(wanted) > 0 && len(pictureRefs(asset)) == 1 && !slices.Contains(wanted, pictureRefs(asset)[0]) {
			if refs := actorPicture(actor).FindStringSubmatch(scene); refs != nil {
				row["asset"] = Data("@" + wanted[0])
			}
		}
	}
	return prompt, string(Data(rows))
}

// Replay an explicit correction even if an older server stored a stale
// subject row. Keep multiple angles in memory without changing the
// client's single-image cast field.
func (m *AgentMemory) rememberCast(f *Film, q string) {
	if f == nil {
		return
	}
	pics := f.photoChange(q)
	out := rolePhotos{}
	for i, r := range f.Cast {
		images := pics[r.Name]
		if len(images) == 0 {
			images = m.CastPictures[r.Name]
			if r.Image != "" && len(images) > 0 && r.Image != images[0] && !slices.Contains(images, r.Image) && containsAny(q, "换", "改用", "用这张", "新图") {
				continue
			}
		}
		if len(images) == 0 || slices.ContainsFunc(images, func(name string) bool { return m.Files[name] == "" || m.RefusesPicture(q, name) }) {
			continue
		}
		out[r.Name] = images
		f.Cast[i].Image = images[0]
	}
	m.CastPictures = out
	if len(out) > 0 && m.Draft.Part > 0 {
		m.Draft.Prompt, _ = out.apply(f, m.Draft.Prompt, "")
	}
}
