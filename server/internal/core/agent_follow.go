package core

import (
	"encoding/json"
	"maps"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// What goes on with the last work of a project, and what starts another.

var memoryFollow = regexp.MustCompile(`继续|接着|上一[条轮版次个张段]|上次|刚才|之前|上面|原片|原视频|这[条张段版个]|同一个|保持|沿用|保留|调整|修改|改为|改成|只改|换成|换掉|替换|换脸|优化|再做|再生成|再来|再拍|按.{0,14}(?:方案|改|生成|做|拍)|确认生成|按此|在此基础|就这样|出方案|直接生成|开始生成|(?:^|帮我|可以|就)(?:生成|出片|做一条|出图)(?:吧|了|一下|就行)?[。！! ]*$`)

func freshBrief(q string) bool {
	return changesSubject(q) || containsAny(q, "重新创作", "新作品", "新任务", "另做", "另拍", "清空记忆", "忘掉之前", "不用之前", "不要沿用", "从头开始", "换一个主题", "重新开始", "只用本次", "只用新图")
}

func (m AgentMemory) follows(q string) bool {
	if m.revised || m.Active().Kind == "video" && (q == "不移除字幕" || q == "保留字幕") {
		return true
	}
	return !freshBrief(instructions(q)) && (memoryFollow.MatchString(q) || directionRevision.MatchString(q) || wantsNewConcept(q) ||
		startsWithAny(q, "不要", "禁止", "必须", "只要", "只用", "只使用", "仅用", "只保留", "恢复", "不带", "不用", "不引用", "不使用", "移除", "删除", "取消", "其他不变", "改一下", "缩短", "加长", "更", "加上", "去掉", "按", "再", "还是", "短点", "短一点", "长一点", "长点", "横屏", "竖屏", "选第", "就第", "用第", "清晰度", "就用", "用刚", "上版", "换个", "出一版", "改", "时长", "比例", "分辨率", "把它", "用它", "好的", "可以了", "确定", "照着"))
}

// ForTurn is the memory as a message finds it.
func (m AgentMemory) ForTurn(in JobInput, names map[string]string) AgentMemory {
	in.Prompt = AsGiven(in.Prompt)
	sent := m.Sent.After(in, names)
	in.Prompt = sent.Named(in.Prompt, names)
	m = m.turned(in, names).forTurn(in, names)
	m.Sent, m.noSounds = sent, soundless(maps.Values(names))
	return m
}

// FirstMemory is that of a project with no message before this one. It may have
// pictures all the same, so that the first one sent is not 图片1.
func FirstMemory(in JobInput, names map[string]string) AgentMemory {
	in.Prompt = AsGiven(in.Prompt)
	return AgentMemory{Sent: SentPictures{}.After(in, names), noSounds: soundless(maps.Values(names))}
}

func (m AgentMemory) forTurn(in JobInput, names map[string]string) AgentMemory {
	q := strings.TrimSpace(in.Prompt)
	if fresh := m.NewBrief(in, names); fresh || m.begins(in, names) {
		next := AgentMemory{Subtitle: m.lastingCaptions(in, names), Since: m.Since, FilmState: m.FilmState, fresh: fresh, Wish: m.Wish.next(freshBrief(instructions(q)))}
		if !freshBrief(instructions(q)) {
			next.Rules = m.spokenAll()
		}
		return next
	}
	for name, id := range m.Files {
		if names[id] != name {
			return AgentMemory{FilmState: m.FilmState}
		}
	}
	if containsAny(q, "按已确认", "上次生成的", "已生成的", "上次确认") && m.Confirmed.JobID != "" {
		m.Draft = MemoryWork{}
		m.Files = map[string]string{}
		m.bindText(m.Confirmed.Prompt, names)
		m.Rules = append([]string(nil), m.ConfirmedRules...)
		m.Subtitle = m.ConfirmedSubtitle
		m.MaterialUse = m.ConfirmedUse
		m.Settings = MemorySpec{m.Confirmed.Duration, m.Confirmed.Ratio, m.Confirmed.Resolution}
		m.Direction = ""
	}
	for _, id := range in.Assets {
		m.allow(names[id])
	}
	if video := m.otherOriginalOf(in, names); video != "" {
		m.rebase(video, names)
	}
	if s := in.filmStep(); s != nil && s.Frame != "" {
		m.WithoutImage = withoutPictures(q) // said of an earlier part, it does not cut this one off
	}
	return m
}

func (m *AgentMemory) bindText(text string, names map[string]string) {
	if m.Files == nil {
		m.Files = map[string]string{}
	}
	for _, ref := range mention.FindAllStringSubmatch(canonicalFiles(text), -1) {
		if ref[1] == "" && strings.TrimSpace(ref[4]) != "" {
			continue
		}
		label := ref[2] + strconv.Itoa(materialNumber(ref[3], ref[5]))
		for id, name := range names {
			if name == label {
				m.Files[name] = id
				break
			}
		}
	}
}

// Answered is the memory with the reply at hand. One that puts someone of the
// last draft into the same video is another version of it, however little the
// message says ("戴墨镜"); without such a draft it may be the first to replace
// someone ("换成这个人").
func (m AgentMemory) Answered(reply string) AgentMemory {
	var plan facePlan
	var ref faceReplacement
	blocks, cast := planFence.FindAllStringSubmatch(reply, -1), m.lastCast()
	if len(blocks) == 0 || json.Unmarshal([]byte(blocks[len(blocks)-1][2]), &plan) != nil {
		return m
	}
	bound := json.Unmarshal(plan.FaceReplacement, &ref) == nil
	if m.moved && bound {
		m.nameAnew(cast, ref.Faces)
		cast = m.lastCast()
	}
	if len(cast) == 0 {
		m.replaces = bound && ref.VideoMode == "motion" && len(ref.Faces) > 0 || !bound && plan.swapsSomeone()
	}
	if len(cast) == 0 || !bound {
		return m
	}
	m.revised = len(m.lastCastIn(plan)) > 0 && slices.ContainsFunc(ref.Faces, func(p faceReference) bool {
		return slices.ContainsFunc(cast, func(last faceReference) bool { return leadRole.Replace(p.knownAs(cast)) == leadRole.Replace(last.Role) })
	})
	return m
}

// lastCast is the people the last draft puts into a video.
func (m AgentMemory) lastCast() []faceReference {
	if m.Active().Kind != "video" {
		return nil
	}
	return renderedPortraits(m.Active().Prompt)
}

// lastCastIn is those people when a plan is on the same video.
func (m AgentMemory) lastCastIn(plan facePlan) []faceReference {
	video := videoMentions(plan.Prompt + "\n" + plan.EditVideo)
	if len(video) > 0 && !slices.Equal(video, videoMentions(m.Active().Prompt)) {
		return nil
	}
	return m.lastCast()
}

// TurnPicture is the only picture a plan may use, "" for one that goes on
// with a work that has others: a swap needs its photo too, an advertisement
// its product.
func (m AgentMemory) TurnPicture(in JobInput, names map[string]string) string {
	if len(m.lastCast()) > 0 || in.filmStep() != nil {
		return "" // so does a part of a drama: its cast and the last part's end
	}
	only := SingleTurnPicture(in, names)
	if slices.ContainsFunc(m.ofKind("图片"), func(name string) bool { return name != only }) {
		return ""
	}
	return only
}
