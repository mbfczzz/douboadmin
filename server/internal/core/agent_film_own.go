package core

import (
	"encoding/json"
	"regexp"
	"slices"
	"strings"
)

// A project in which a drama was once made is used for other things too. A
// new picture sent with "根据这张图片生成视频" is a video of that picture, "做一条
// 咖啡广告" one of coffee, and
// what has "nothing to do with the videos before" is none of their next part:
// both are works of their own beside the drama (agent_aside.go), and nothing
// of it, neither its people nor its last picture, is in them.

const (
	aVideoOf = `(?:视频|短片|片子|广告|口播|(?i:vlog)|动画)`
	itMakes  = `(?:生成|制作|创作|做|拍|出|搞|弄|整|来|写|变成?|转成?)`
)

var (
	// makesOne asks for a video; oneOfDrama has the picture for something in
	// the part at hand ("女主用这张", "背景换成这张图，重新生成视频").
	makesOne   = regexp.MustCompile(itMakes + filmRest + `{0,14}?` + aVideoOf + `|(?:我?想?要)` + filmRest + `{0,10}` + aVideoOf + `|图生视频|动起来|` + aVideoOf + `(?:生成|制作)`)
	oneOfDrama = regexp.MustCompile(`[男女]主|主角|角色|这[段集部]|首帧|开头|开场|重[新拍做]|再(?:来|拍|做|出|生成)|换|改|版本`)
	// justMake is all that may be said with a picture, where no part waits.
	justMake = regexp.MustCompile(`^(?:请|直接|帮我|给我|就|来)*(?:(?:按|照|用|根据)[着照]?这[张个](?:图片?|照片)?)?(?:来|做|生成|出|制作)(?:一?[个下条])?(?:吧|方案)?$`)
	// noTie: it has nothing to do with what was made before.
	noTie = regexp.MustCompile(`(?:[跟和与同]` + filmRest + `{0,8}(?:之前|以前|前面|上面|上一|刚才|刚刚|那[个条部段]|短剧|剧情|故事)` + filmRest + `{0,8}(?:没有?|无|毫无|不相?)(?:任何|什么|半点)?(?:关系|关联|相关|关))|` +
		`(?:不是|别当成?|不要当成?)` + filmRest + `{0,4}(?:续集|下一[段集]|短剧|连续剧)`)
)

// OwnWork: a message asks for a video that is no part of the project's drama.
func (m AgentMemory) OwnWork(in JobInput, names map[string]string) bool {
	q := filmText(in.Prompt)
	if m.Film == nil {
		return false
	}
	if noTie.MatchString(q) || m.keptApart(q) || m.made() > 0 && m.newScript(in, names) {
		return true
	}
	_, about := asksOwn(q)
	about = about && !filmStuff.MatchString(strings.NewReplacer("帮我", "", "给我", "", "我想", "", "我要", "").Replace(q)) && outputFormat(q) != "image" // "做一条咖啡广告", not "拍她在雨里跑的视频"
	pictured := len(TurnFiles(in, names, "图片")) > 0 && (makesOne.MatchString(q) || m.Draft.Part == 0 && justMake.MatchString(Compact(q)))
	if !about && !pictured || oneOfDrama.MatchString(q) ||
		GoesOn(q, false) || filmNamed.MatchString(q) || filmBack.MatchString(q) || filmUses.MatchString(q) || filmAsked(in.Prompt) || m.made() == 0 { // none made yet: it may be the portrait that was asked for
		return false
	}
	return !m.namesStory(q)
}

// namesStory: a message calls the drama, or one of its people, by name.
func (m AgentMemory) namesStory(q string) bool {
	if m.Film == nil {
		return false
	}
	named := func(name string, least int) bool {
		return len([]rune(name)) >= least && strings.Contains(q, strings.ToLower(name))
	}
	return named(m.Film.Title, 3) || slices.ContainsFunc(m.Film.Cast, func(r FilmRole) bool { return named(r.Name, 2) })
}

// asksOfCast: something is asked for one of its people by a name that is only
// theirs ("把图里的衣服给林晚穿上"), whatever the plan forgets to say of its part.
func (m AgentMemory) asksOfCast(q string) bool {
	return m.Film != nil && slices.ContainsFunc(m.Film.Cast, func(r FilmRole) bool {
		return len([]rune(r.Name)) > 1 && !plainRole.MatchString(r.Name) && strings.Contains(q, r.Name)
	})
}

// OffDrama is a reply whose plan is of no drama: own, also where the model
// wrote it as the next part. A 【衔接】 before its first line is the drama's
// way to begin: what it says of the picture stays, unless the user wrote it.
func OffDrama(reply, prompt string, own bool) string {
	p, said, at := lastFilmPlan(reply)
	if at == nil || !own && readPart(said.Part) > 0 || p.Prompt == "" {
		return reply
	}
	fields := map[string]json.RawMessage{}
	if json.Unmarshal([]byte(reply[at[4]:at[5]]), &fields) != nil {
		return reply
	}
	changed := false
	if own {
		for _, key := range []string{"part", "film", "from", "fromAt", "startAt"} {
			if _, ok := fields[key]; ok {
				delete(fields, key)
				changed = true
			}
		}
	}
	if strings.Contains(p.Prompt, filmJoinRow) && !strings.Contains(prompt, filmJoinRow) {
		fields["prompt"], changed = Data(strings.ReplaceAll(p.Prompt, filmJoinRow, "")), true
	}
	if !changed {
		return reply
	}
	return reply[:at[4]] + planText(fields) + reply[at[5]:]
}
