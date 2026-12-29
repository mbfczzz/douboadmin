package core

import (
	"fmt"
	"regexp"
	"slices"
	"strings"
)

// 复刻模式 in the Agent. While 原片复刻 models can edit the turn's videos, a
// message that names 复刻模式 or one of its ways, or goes on from such a
// plan, is a turn of 编辑模式 that is never led to 参考模式, and its plan says
// the way: the card opens on 编辑模式 with such a model chosen, and the job
// goes out with that way. Asked what 复刻模式 is, the Agent answers in words.
// Without such a model the words mean what they did before.

const (
	// RecastAsk is said to a turn that names it and brings no plan to edit with.
	RecastAsk = "\n【本轮复刻模式】用户提到了复刻模式。问它是什么、怎么用、多久多少钱时直接回答；要用而还不能出方案时，说清缺什么：编辑哪段视频（长度要在模型收的范围内，太长先剪短）、用哪张参考图。不要写成参考复刻方案。"
	// RecastWait is how long such a job takes.
	RecastWait      = "复刻生成较慢，一般要等十几到四十分钟。"
	recastNoPicture = "复刻模式（原片复刻）必须带一张参考图：请发一张要换上去的人物或商品，或来做动作的角色的图片，我再出方案。不带图的修改直接说要改什么，我按普通编辑模式做。"
)

var (
	recastPlanned = regexp.MustCompile(`"recast":"([a-z_]+)"`)
	// Turned down (不用复刻模式, 别走原片复刻): not 不清楚复刻模式是什么, which asks about it.
	recastRefused = regexp.MustCompile(`(?:不(?:再|想|需要|必|用|要|使用|选|走|采用)+|(?:^|[^特区分个级类识辨])别(?:再|用|选|走|要)*|无需(?:用|使用)?|取消|关掉)\s*(?:复刻模式|原片复刻|动作迁移|创意改写|物体替换)`)
	// Left for another way (复刻模式太慢了，换编辑模式; 不是复刻模式，是编辑模式): what is said last counts.
	recastLeft = regexp.MustCompile(`(?:(?:^|[^不要别用想])(?:换|改|切)(?:成|回|为|到|用|换)*|还是用|(?:^|[，,。；;！!\s])(?:就?用|是))\s*(?:普通)?(?:的)?(?:编辑模式|视频编辑|参考模式|参考复刻)`)
	// Said of what was made before, by one who asks for 复刻模式 now.
	recastInstead = regexp.MustCompile(`参考模式|参考复刻|重新(?:拍|做|生成)|重[拍做]`)
	// What it is, how it is used, how long or how much: a question of it.
	recastAbout = regexp.MustCompile(`是什么|什么是|什么意思|什么区别|什么不同|[能可]以?[做干]什么|是啥|啥意思|干嘛的|怎么[用弄搞做操]|咋[用弄搞]|怎样用|如何用|怎么收费|怎么回事|为什么|为啥|哪个|哪种|会不会|不会(?:用|弄|搞|做|操作)|不懂|不清楚|不知道|不了解|教我|教教|` +
		`区别|介绍|讲讲|说说|多久|多长时间|多少钱|多少积分|要多少|贵吗|贵不贵|收费|价格|[？?吗]\s*$`)
)

// RecastTip leads the reply of a plan made for 复刻模式 ("" for any other
// reply): where it is confirmed, and how long it takes. own: the card has
// 复刻模式 as a way of its own and opens on it; else its model is confirmed
// under 编辑模式, by the names of those that take the plan's way.
func RecastTip(reply string, models []RecastModel, own bool) string {
	way := recastPlanned.FindStringSubmatch(reply)
	if way == nil {
		return ""
	}
	if own {
		return "已按复刻模式出方案：方案卡已选好「复刻模式」，核对模型和积分后确认生成。" + RecastWait
	}
	model := "原片复刻"
	if names := recastWith(models, way[1], true); len(names) > 0 {
		model = "「" + strings.Join(names, "」或「") + "」"
	}
	return "已按复刻模式出方案：请在方案卡的「编辑模式」里确认模型是" + model + "再生成。" + RecastWait
}

// OnRecasts is the memory of a turn whose videos those models can edit.
func (m AgentMemory) OnRecasts(models []RecastModel) AgentMemory {
	m.recasts = models
	return m
}

// leavesRecast: turned down, or left for another way named after it.
func leavesRecast(q string) bool {
	if recastRefused.MatchString(q) {
		return true
	}
	left := recastLeft.FindAllStringIndex(q, -1)
	if left == nil {
		return false
	}
	named := recastNamed.FindAllStringIndex(q, -1)
	return named == nil || named[len(named)-1][0] < left[len(left)-1][0]
}

// dropsRecast: the plan at hand is of 复刻模式, and is to be made without it.
func (m AgentMemory) dropsRecast(text string) bool {
	text = instructions(unmarked(text))
	return m.Active().Recast != "" && leavesRecast(text) && !recastAbout.MatchString(strings.TrimSpace(text))
}

// Recast is the way of 原片复刻 the turn asks for: the one named now, else
// that of the plan it goes on from, if that was asked for and not only
// recommended. "" when it asks for none, turns it down, or no model can make it.
func (m AgentMemory) Recast(text string) string {
	text = instructions(unmarked(text))
	if len(m.recasts) == 0 || leavesRecast(text) || (m.Wish.Offered || m.Wish.opens) && m.leavesOffer(text) {
		return ""
	}
	if way := recastWay(text); way != "" {
		return way
	}
	if w := m.Active(); w.Recast != "" && !m.Wish.Offered && w.Kind == "video" && m.revises(text) && !m.excludesVideoEdit(text) {
		return w.Recast
	}
	return ""
}

// RecastNamed: the message speaks of 复刻模式 (asks for it or about it) and
// such a model can be used: only then is the Agent told of it. Turned down,
// the words are left to mean what they did.
func (m AgentMemory) RecastNamed(text string) bool {
	asked := instructions(unmarked(text))
	return len(m.recasts) > 0 && !leavesRecast(asked) && AsksRecast(asked)
}

// asksRecast: this part of the message asks to make it so, the message
// being no question about it.
func (m AgentMemory) asksRecast(part, whole string) bool {
	return len(m.recasts) > 0 && AsksRecast(part) && !leavesRecast(whole) && !recastAbout.MatchString(strings.TrimSpace(whole))
}

// planRecast: only a plan of 编辑模式 is made for 复刻模式, in one of its ways.
func planRecast(way string, editMode bool) string {
	if editMode && (way == RecastSwap || way == RecastMotion || way == RecastCreative) {
		return way
	}
	return ""
}

// recastField is the plan's recast field for a turn of 编辑模式, or why the
// plan cannot be made that way: no model takes it, its video is not one such a
// model takes, or no picture goes with it.
func (m AgentMemory) recastField(question, video string, prompts ...string) (way, issue string) {
	if way = m.Recast(question); way == "" {
		return "", ""
	}
	const plain = "也可以直接说要改什么，我按普通编辑模式做。"
	if len(recastWith(m.recasts, way, false)) == 0 {
		var can []string
		for _, other := range []string{RecastSwap, RecastMotion, RecastCreative} {
			if len(recastWith(m.recasts, other, false)) > 0 {
				can = append(can, recastWords[other])
			}
		}
		return "", "复刻模式的「" + recastWords[way] + "」暂时没有可用的模型，现在能用的是" + strings.Join(can, "、") + "。要换一种方式就告诉我，" + plain
	}
	if !slices.ContainsFunc(m.recasts, func(r RecastModel) bool { return slices.Contains(r.Ways, way) && r.takes(video) }) {
		from, to := 0, 0
		for _, r := range m.recasts {
			if slices.Contains(r.Ways, way) && r.To > 0 {
				if from == 0 || r.From < from {
					from = r.From
				}
				to = max(to, r.To)
			}
		}
		length := ""
		if to > 0 {
			length = fmt.Sprintf("：原片要 %d–%d 秒", from, to)
		}
		return "", "这段视频用不了复刻模式的「" + recastWords[way] + "」" + length + "。可以先把它剪短（视频卡片的「后期」里能剪）或换一段视频，" + plain
	}
	if len(pictureRefs(strings.Join(prompts, "\n"))) == 0 {
		return "", recastNoPicture
	}
	return way, ""
}
