package core

import (
	"encoding/json"
	"regexp"
	"slices"
)

// A fresh short film may be made from two portraits in a project that
// happens to contain older videos. Do not turn the cast list into a
// request to edit one of those videos.
var (
	freshCastVideo = regexp.MustCompile(`(?:创作|制作|做|生成|拍摄?|出)(?:一?[条个段部支]|新|[0-9]+秒|的|竖屏|横屏|剧情|小)*?(?:短视频|视频|短片|短剧|广告片|宣传片)`)
	sceneActor     = regexp.MustCompile(`[男女]主角?|[男女][生士孩]|男店员|女店员|店员|老板娘|老板|顾客|客户|妈妈|爸爸|姐姐|妹妹|弟弟|哥哥|奶奶|爷爷|小猫|橘猫|白猫|小狗|小鸟`)
)

func castVideo(q string) bool {
	if !freshCastVideo.MatchString(q) || !containsAny(q, "图", "张") {
		return false
	}
	text := scopeDirections(q)
	if !freshCastVideo.MatchString(text) || usesOriginalVideo(text) {
		return false
	}
	f := castOfScene(text)
	if len(f.Cast) < 2 {
		return false
	}
	changes, conflict := f.directPhotos(text)
	return !conflict && len(changes) > 1
}

func usesOriginalVideo(q string) bool {
	return len(videoMentions(q)) != 0 || anOriginal.MatchString(q) || containsAny(q, "原声", "复拍", "编辑模式", "替换人物", "换脸", "换人", "上一条", "上个视频", "这条片子", "接着拍", "续拍", "沿用原", "原镜头", "按原", "拍同款")
}

func castOfScene(prompt string) *Film {
	f := &Film{}
	seen := map[string]bool{}
	for _, name := range sceneActor.FindAllString(unquoted(prompt), -1) {
		if !seen[name] {
			seen[name] = true
			f.Cast = append(f.Cast, FilmRole{Name: name})
		}
	}
	return f
}

// Rebind named identities only on an ordinary new video. No original,
// face replacement, new assets, guessed identities or changes to props.
// The usual source/appearance checks still apply to the result.
func (m AgentMemory) AlignSceneCast(reply string, in JobInput, have map[string]bool) (string, string) {
	q := in.Prompt
	if in.filmStep() != nil || in.About != "" || in.Revises != "" || len(m.Videos) > 0 || !containsAny(q, "图", "张") || AgentTextOnly(q) ||
		usesOriginalVideo(scopeDirections(q)) || m.WithoutImage {
		return reply, ""
	}
	p, part, at := lastFilmPlan(reply)
	if at == nil || readPart(part.Part) > 0 || len(p.Film) > 0 || len(videoMentions(p.Prompt+shotText(p))) != 0 {
		return reply, ""
	}
	var card timedPlan
	data := []byte(reply[at[4]:at[5]])
	if json.Unmarshal(data, &card) != nil || !card.plain() {
		return reply, ""
	}
	f := castOfScene(p.Prompt)
	if len(f.Cast) < 2 {
		return reply, ""
	}
	if active := m.Active(); active.JobID != "" && !m.NewScene(q) && (active.Edit != "" || active.Recast != "" || len(videoMentions(active.Prompt)) != 0) {
		return reply, ""
	}
	q, missing := numberedTurnPhotos(q, m.Pictures)
	if missing != "" {
		return reply, "这次没有找到" + missing + "，请核对本次上传顺序或项目图片编号。"
	}
	changes, ambiguous := f.directPhotos(q)
	if ambiguous {
		return reply, "角色和图片的对应有冲突，请按角色写清各自使用的图片编号。"
	}
	if len(changes) < 2 {
		return reply, ""
	}
	// Leave an existing audit failure to its normal validation path.
	// In particular, inconsistent instructions about the same actor
	// must not be made to look unanimous by rewriting every occurrence.
	if checkBindings(q, p, "") != "" {
		return reply, ""
	}
	if name := changes.unavailable(&FilmStep{}, have); name != "" {
		return reply, name + " 不能用于这次角色参考，请核对图片编号。"
	}
	used := pictureRefs(unquoted(p.Prompt))
	assigned := map[string]bool{}
	for _, r := range f.Cast {
		for _, pic := range changes[r.Name] {
			if !slices.Contains(used, pic) || m.RefusesPicture(q, pic) || assigned[pic] {
				return reply, ""
			}
			assigned[pic] = true
		}
	}
	var fields map[string]json.RawMessage
	if json.Unmarshal(data, &fields) != nil {
		return reply, ""
	}
	prompt, shots := changes.apply(f, p.Prompt, string(fields["shots"]))
	if prompt == p.Prompt && shots == string(fields["shots"]) {
		return reply, ""
	}
	fields["prompt"] = Data(prompt)
	if shots != "" {
		fields["shots"] = json.RawMessage(shots)
	}
	return reply[:at[4]] + planText(fields) + reply[at[5]:], ""
}
