package core

import (
	"regexp"
	"slices"
	"strings"
)

// The same set of pictures can be assigned to entirely different roles.
// Read only explicit, affirmative identity assignments, not a cast
// member's costume, a background, or anything in a spoken line.
type rolePhotos map[string][]string

const (
	castFiles    = `@图片[0-9]+(?:\s*(?:[、和与及+]|以及)\s*@图片[0-9]+)*`
	photoRole    = `[\p{Han}A-Za-z0-9]{1,12}?`
	identityLook = `(?:[里中上]?的?(?:样式|外形|外观|形象|长相|样子|容貌|造型|脸部|人脸|脸|模样))?`
	photoUse     = `(?:都|仅|只|一起|共同|又)?(?:参考|用作|作为|用来做|对应|给|作为参考|是|为|做|当|换成|改成|改为|用|使用|改用|换用|照|按|：|:)`
)

var (
	picturesForRole  = regexp.MustCompile(`^(?:请|把|用|拿|改成|这次用|这次|将)*(` + castFiles + `)` + photoUse + `(` + photoRole + `)` + identityLook + `(?:的?参考图?|为准|吧)?$`)
	roleUsesPictures = regexp.MustCompile(`^(?:请把|请|把|将|这次)*(` + photoRole + `)` + identityLook + photoUse + `(` + castFiles + `)` + identityLook + `(?:为准|吧)?$`)
	photoAnimal      = regexp.MustCompile(`鸟|鹦鹉|喜鹊|麻雀|乌鸦|猫头鹰|白鹭|孔雀|燕子|老鹰|鸽子|鸭|天鹅|大鹅|公鸡|母鸡|小鸡|羽毛|鸟喙|尖喙`)
	photoHuman       = regexp.MustCompile(`人[物像]|角色|男[主生人孩士性]|女[主生人孩士性]|姑娘|小伙|老人|阿姨|爷爷|奶奶|妈妈|爸爸|店员|模特|少年|儿童`)
)

func actorClass(s string) string {
	switch {
	case photoAnimal.MatchString(s):
		return "鸟"
	case containsAny(s, "猫咪", "小猫", "橘猫", "白猫", "狸花猫", "布偶猫", "猫爪") || s == "猫":
		return "猫"
	case containsAny(s, "小狗", "狗狗", "金毛", "柴犬", "幼犬", "小犬") || s == "狗":
		return "狗"
	case photoHuman.MatchString(s) || s == "人":
		return "人物"
	}
	return ""
}

// Use a category like “人物” only if exactly one cast member fits it.
func (f *Film) actorFor(label string) string {
	if label == "" {
		return ""
	}
	for _, r := range f.Cast {
		if r.Name == label {
			return label
		}
	}
	category := actorClass(label)
	var match string
	for _, r := range f.Cast {
		n := r.Name
		if n == "" {
			continue
		}
		byName := len([]rune(label)) >= 2 && strings.Contains(n, label)
		switch label {
		case "人", "人物", "人物形象", "鸟", "小鸟", "鸟儿", "猫", "小猫", "狗", "小狗":
			byName = category != "" && firstText(actorClass(n), actorClass(r.Look)) == category
		case "男士", "男性", "男生", "男人":
			byName = isHim(n) || isHim(r.Look) && !isHer(r.Look)
		case "女士", "女性", "女生", "女人":
			byName = isHer(n) || isHer(r.Look) && !isHim(r.Look)
		case "男主", "男主角", "女主", "女主角":
			byName = roleAlias.Replace(n) == roleAlias.Replace(label)
		}
		if byName {
			if match != "" {
				return ""
			}
			match = n
		}
	}
	return match
}

func (f *Film) photoChange(q string) rolePhotos {
	changes, _ := f.directPhotos(q)
	return changes
}

// Only already resolved, available project files can enter a bound plan.
func (m AgentMemory) castPhotos(f *Film, s *FilmStep, q string, have map[string]bool) rolePhotos {
	if m.WithoutImage {
		return nil
	}
	explicit := f.photoChange(q)
	out := rolePhotos{}
	for _, r := range f.Cast {
		pics := explicit[r.Name]
		if len(pics) == 0 && len(m.Pictures) == 0 && m.Film != nil && !f.another(m.Film) && !containsAny(q, "换图", "换照片", "换成图", "使用新图") {
			pics = m.CastPictures[r.Name]
			if slices.ContainsFunc(pics, func(name string) bool {
				id := m.Files[name]
				return id == "" || len(s.Files) > 0 && s.Files[id] != name
			}) {
				continue // the same number might now label a different file
			}
		}
		if len(pics) == 0 || slices.ContainsFunc(pics, func(p string) bool {
			return !have[p] || slices.Contains(s.Tails, p) || s.Frame == p || m.RefusesPicture(q, p)
		}) {
			continue
		}
		out[r.Name] = pics
	}
	return out
}
