package core

import (
	"encoding/json"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"
)

// What 复刻模式 is best for. Its models put somebody else into an original and
// leave the rest as it is. A plan that asks for just that recommends them every
// time, however it was worded: its card opens on 复刻模式, marked 推荐. With
// anything else to change (the place, the clothes, lines, the sound, captions,
// another length or frame) the choice is between 参考模式 and 编辑模式, as it is
// where no such model takes the original or the user names another way.

const (
	// RecastWay is 复刻模式 as a plan names the way that is best (prefer).
	RecastWay = "recast"
	// RecastAdvice and RetryRecast are for a reply that has no plan to say it.
	RecastAdvice = "只换人、其他都照原片的话，建议使用复刻模式，" + RecastWait + "还要改别的，可以用编辑模式。可用模型以方案卡为准。"
	RetryRecast  = "可以选择「复刻模式」重试，它照着原片只换人。" + RecastWait + "先核对原视频、角色和参考图的对应关系，再决定是否生成。"
)

// Original is a video that a plan changes: its name in the project, its length
// in seconds and its width by its height, 0 where they are not known.
type Original struct {
	Name           string
	Seconds, Frame float64
}

// RecastTakes: a model that replaces a subject takes this video of the project,
// and the user has asked for no other way.
func (m AgentMemory) RecastTakes(text, video string) bool {
	return !m.leavesOffer(text) && slices.ContainsFunc(m.recasts, func(r RecastModel) bool {
		return slices.Contains(r.Ways, RecastSwap) && slices.Contains(r.Videos, video)
	})
}

// leavesOffer: 复刻模式 is not to be recommended, by this message or one before.
func (m AgentMemory) leavesOffer(text string) bool {
	wish := m.Wish
	wish.hearWay(text, m.Active().Recast != "")
	return wish.Other
}

// RecastMissed: what the user is not content with was made in 复刻模式, or ended
// in an error there.
func (m AgentMemory) RecastMissed() bool { return m.Confirmed.Recast != "" || m.Wish.Broke }

// RecastBest: the plan of a reply does nothing but put somebody else into its
// original, which 复刻模式 takes, as long as it is and in its own frame.
func (m AgentMemory) RecastBest(text, reply string, of Original) bool {
	blocks := planFence.FindAllStringSubmatch(reply, -1)
	if len(blocks) == 0 {
		return false
	}
	var plan struct {
		EditPrompt      string
		FaceReplacement faceReplacement
	}
	w := planWork(Job{ID: "plan", Result: reply})
	if json.Unmarshal([]byte(blocks[len(blocks)-1][2]), &plan) != nil || !w.EditMode || w.Recast != "" || of.Name == "" || w.Edit != of.Name {
		return false
	}
	wish := m.Wish
	wish.hear(text, m.Active().Recast != "")
	return m.RecastTakes(text, of.Name) && !wish.beyond(of, w.Duration, w.Ratio) && utf8.RuneCountInString(plan.EditPrompt) <= RecastPromptChars &&
		swapsAlone(plan.EditPrompt, plan.FaceReplacement.Faces, m.Brief+"\n"+wish.Said+"\n"+unmarked(text))
}

// OnlySwapped: the last work put somebody else into this original, and nothing
// more was asked of it.
func (m AgentMemory) OnlySwapped(of Original) bool {
	w := m.Confirmed
	if w.JobID == "" {
		w = m.Active()
	}
	return !m.Wish.beyond(of, w.Duration, w.Ratio) && swapsAlone(w.Prompt, renderedPortraits(w.Prompt), m.Brief+"\n"+m.Wish.Said)
}

var (
	newPerson = regexp.MustCompile(`换(?:一?个|掉|成别的)?(?:人|脸)`)
	whether   = regexp.MustCompile(`能不能|可不可以|是不是|可以|是否|适合|[能会也都替]|全部|一起`)
)

// SwapsSomebody: a message asks for another person in the original, or whether
// that can be done, and not for another thing.
func SwapsSomebody(message string) bool {
	q := instructions(unmarked(message))
	return AgentFaceIntent(q, true) || requestsIdentityChange(q) || slices.ContainsFunc(clauses(q), func(line string) bool {
		who, _, swaps := strings.Cut(line, "换")
		who = whether.ReplaceAllString(who, "")
		return newPerson.MatchString(line) || swaps && (strings.HasSuffix(who, "人") || endsWithAny(who, "人物", "主角", "主体") || isSomebody(who))
	})
}

// isSomebody: this is a name for a person, and not for a thing of theirs.
func isSomebody(who string) bool {
	return someone.MatchString(who) && !styleWords.MatchString(nameless(who)) && !thingWords.MatchString(who) && !notShown.MatchString(who)
}
