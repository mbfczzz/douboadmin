package core

import (
	"encoding/json"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// A plan from before is taken up again by its number ("用方案五，人物换成图片5").

// GoesBack: a message is of a plan with a number, so it begins no work of its own.
func GoesBack(message string) bool {
	back, _ := NamedPlans(message)
	return back > 0
}

// ReadMemory is a memory as it was kept.
func ReadMemory(kept []byte) (m AgentMemory, ok bool) {
	return m, json.Unmarshal(kept, &m) == nil && m.Draft.JobID != ""
}

// lastingRule is said of all that is to come ("以后所有的视频都不要字幕").
var lastingRule = regexp.MustCompile(`以后|今后|往后|所有|每次|每[一]?条|一直|永远|凡是|记住`)

// BackOn is the project as it was when the plan was given that a message goes back to,
// with what has been sent and seen since, and what was asked for good. The videos of a
// drama stay made, and a plan that is at hand anyway changes nothing.
func (m AgentMemory) BackOn(then AgentMemory, message string) AgentMemory {
	if now := m.Active(); now.JobID == then.Draft.JobID || m.Draft.JobID == "" && sharedText(now.Prompt, then.Draft.Prompt) > 0.95 {
		return m
	}
	then.Sent, then.Looks = m.Sent, m.Looks
	if then.Subtitle == 0 && m.Subtitle < 0 {
		then.Subtitle = m.Subtitle
	}
	for _, rule := range m.Rules {
		if lastingRule.MatchString(rule) && !slices.Contains(then.Rules, rule) {
			then.Rules = append(slices.Clone(then.Rules), rule)
		}
	}
	if len(m.Given.Lines) > 0 && lineNames.MatchString(message) && byTheirs.MatchString(message) { // "用方案1，台词用我刚才给的那段"
		then.Given = m.Given
	}
	if drama := m.Resumed(); then.Draft.Part > 0 && drama.Film != nil && then.Film != nil && !then.Film.another(drama.Film) {
		then.FilmState = drama.FilmState
	}
	return then
}

// ListedPlans are the numbers of the plans that a text tells of itself, two or more of
// them ("方案一：格调咖啡馆 … 方案二：海边日落"): one named after it is of these, not of a card.
func ListedPlans(text string) (list []int) {
	if !strings.Contains(text, "方案") {
		return nil
	}
	for _, at := range planNumber.FindAllStringSubmatchIndex(text, 4*plansNamed) {
		if n := spokenNumber(text[at[2]:at[3]]); listsIt.MatchString(text[at[1]:]) && !slices.Contains(list, n) {
			list = append(list, n)
		}
	}
	if len(list) < 2 {
		return nil
	}
	return list
}

var listsIt = regexp.MustCompile(`^\s*[：:、．】)）|｜—]`)

// MadeFrom: a reply has a version of this plan, and is like none of the others as much.
func MadeFrom(reply, plan string, others []string) bool {
	made := PlanPrompt(reply)
	like := sharedText(made, PlanPrompt(plan))
	return like > 0.6 && !slices.ContainsFunc(others, func(other string) bool { return sharedText(made, PlanPrompt(other)) >= like })
}

// otherKind is what a message wants made from a plan that is for the other: 视频 from one
// for a picture ("用方案2生成视频"), "" where it is of that kind.
func otherKind(message, kind string) string {
	switch still := kind == "image" || kind == "图片"; {
	case still && wantsClip.MatchString(message):
		return "视频"
	case !still && kind != "" && wantsStill.MatchString(message):
		return "图片"
	}
	return ""
}

var (
	wantsClip  = regexp.MustCompile(`视频|片子|短片`)
	wantsStill = regexp.MustCompile(`(?:出|做|生成|画)(?:一?[张个幅])?(?:图|海报|照片|封面)`)
)

// onlyPicked is all that a message has beside the number where it wants that plan as it is.
var onlyPicked = regexp.MustCompile(`^(?:按照?|照着?|根据|用|就|还是|那|选|要|想要|我|的|提示词|内容|脚本|版本?|来|做|生成|出|好|对|吧|了|嗯|啊|哦|呢|请|帮|给|直接|开始|[这那]个|这[版条]|一[下个版条遍次]|视频|图片?|片子|再|重新|可以|行|确[认定]|没问题|回到?|退回|恢复|[改换]回|到|上面|前面|之前|原来|[\s，,。.！!~、：:#＃])*$`)

// OnlyPicks: a message wants a plan by its number just as it is ("按照方案九生成"), one of
// this kind.
func OnlyPicks(message, kind string) bool {
	return GoesBack(message) && otherKind(message, kind) == "" && onlyPicked.MatchString(planNumber.ReplaceAllString(plainText(unmarked(message)), ""))
}

// PlanPrompt is what the plan of a reply has for the video model, "" for none, PlanKind
// what it is for.
func PlanPrompt(reply string) string { return planWork(Job{Result: reply}).Prompt }
func PlanKind(reply string) string   { return planWork(Job{Result: reply}).Kind }

// NumberedNote tells the model which plan a message means by a number n, and what stands on
// its card: title and card, words is its prompt where only a part of it is wanted, else it
// stands in full in the conversation, kind what it is for, and before what the message
// before this one asked of the same plan.
func NumberedNote(message string, n, card int, title, kind, words, before string) string {
	number := "「方案 #" + strconv.Itoa(card) + "」"
	named := "【方案编号】用户说的" + number + "是卡片上的编号，指《" + title + "》"
	if n != card {
		named = "【方案编号】用户说的「方案 " + strconv.Itoa(n) + "」是按出现顺序数的第 " + strconv.Itoa(n) + " 张方案卡，卡片编号 #" + strconv.Itoa(card) + "，指《" + title + "》"
	}
	switch {
	case words != "" && (asksWhich.MatchString(message) || asksOf.MatchString(message)):
		return named + "。用户在问它，先照实回答，没让改就不出新方案。它的提示词：" + words
	case words != "":
		return named + "。只取用户点名要的那部分，底本仍是最近一版。它的提示词：" + words
	case otherKind(message, kind) != "":
		return named + "，就是对话里完整给出的那一版。用户要按它做" + otherKind(message, kind) + "：内容、人物和风格照它，写成一份" + otherKind(message, kind) + "方案，不问是哪一版。"
	case OnlyPicks(message, kind) && before != "":
		return named + "，就是对话里完整给出的那一版。用户上一条要在它上面改（" + inOneRow(before) + "），没做到，这次又点了它：照它的原文写，只加上那处改动，不用后来的版本。"
	case OnlyPicks(message, kind):
		return named + "，就是对话里完整给出的那一版。用户要的就是它，没提别的改动：原样再给一次方案，一字不改，不用后来的版本，不问是哪一版。"
	}
	return named + "，就是对话里完整给出的那一版。以它为底本，只改用户这次说的，其余照它原样写，不用后来的版本，不问是哪一版。开头一句说明是在" + number + "上改的。"
}

// NoSuchPlan tells the model that a number is on no card, and which there are.
func NoSuchPlan(n int, there string) string {
	note := "【方案编号】用户说的「方案 #" + strconv.Itoa(n) + "」在这个项目里没有这张卡片。"
	if there == "" {
		return note + "这里还没有出过方案，请用户说说要哪种内容。"
	}
	return note + "现有的方案卡：" + there + "。看得出说的是哪一版就直接用它，并说明是 #几；看不出就列出这些编号问一句。"
}
