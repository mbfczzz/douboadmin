package core

import (
	"encoding/json"
	"regexp"
	"slices"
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

// NewBrief keeps new uploads separate unless they modify an existing work.
func (m AgentMemory) NewBrief(in JobInput, names map[string]string) bool {
	q := strings.TrimSpace(in.Prompt)
	if freshBrief(instructions(q)) {
		return true
	}
	if len(in.Assets) == 0 || m.Film != nil || in.filmTurn() && GoesOn(q, false) {
		return false // a picture for the next part of a drama
	}
	if in.AgentTurn != nil && in.AgentTurn.Made != "" && len(TurnFiles(in, names, "视频")) == 0 {
		return false // a picture made here: what was said of it still holds
	}
	if !containsAny(q, "原片", "原视频", "刚才", "上一", "之前", "替换", "换成", "换脸", "换掉", "加到", "沿用", "接着", "继续", "一起用", "原来的", "刚上传的那", "视频里", "视频中") {
		for _, label := range AgentReferencedNames(q, "") {
			for id, name := range names {
				if label == name && !slices.Contains(in.Assets, id) {
					return false
				}
			}
		}
		return !m.goesOn(in, names)
	}
	for _, id := range in.Assets {
		if strings.HasPrefix(names[id], "视频") {
			return true
		}
	}
	return false
}

// Answered is the memory with the reply at hand. One that puts someone of the
// last draft into the same video is another version of it, however little the
// message says ("戴墨镜"); without such a draft it may be the first to replace
// someone ("换成这个人").
func (m AgentMemory) Answered(reply string) AgentMemory {
	var plan facePlan
	var ref faceReplacement
	blocks, cast := planFence.FindAllStringSubmatch(reply, -1), m.lastCast()
	if len(blocks) == 0 || json.Unmarshal([]byte(blocks[len(blocks)-1][2]), &plan) != nil || json.Unmarshal(plan.FaceReplacement, &ref) != nil {
		return m
	}
	if len(cast) == 0 {
		m.replaces = ref.VideoMode == "motion" && len(ref.Faces) > 0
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

// otherWork asks for a piece of its own ("用这张图做一条视频"), or for the
// picture itself to be changed ("把这张图变成动漫风格").
var otherWork = regexp.MustCompile(`(?:做|拍|剪|出|制作|设计|创作|生成)(?:一?[个条张段份套组部支幅]|[几两三0-9])|[写画来]一?[条张段份首篇幅部支]|` +
	`文案|脚本|分镜|海报|写真|主图|套图|封面|详情页|广告|宣传|提示词|复刻|分析|头像|壁纸|表情包|证件照|模特图|试穿|短片|短剧|动画|(?:` + photoWord + `|[这那]张)[的\p{Zs}]*(?:[变改修抠转]|放大|高清|动起来)`)

// goesOn: the pictures or sounds of a message are for the last swap ("给女主
// 穿这件衣服", "用这张更清楚的"), though it speaks of no change to it.
func (m AgentMemory) goesOn(in JobInput, names map[string]string) bool {
	q := instructions(in.Prompt)
	return len(m.lastCast()) > 0 && !otherWork.MatchString(q) && outputFormat(q) == "" && !AgentTextOnly(q) && !sideRequest(q) && !complains(q) &&
		len(TurnFiles(in, names, "视频")) == 0
}

// TurnPicture is the only picture a plan may use, "" for one that goes on
// with a swap: that needs its photo too.
func (m AgentMemory) TurnPicture(in JobInput, names map[string]string) string {
	if len(m.lastCast()) > 0 || in.filmStep() != nil {
		return "" // so does a part of a drama: its cast and the last part's end
	}
	return SingleTurnPicture(in, names)
}
