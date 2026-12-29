package provider

import (
	"context"
	"doubo/server/internal/core"
	"regexp"
	"slices"
	"strings"
)

// Which way of generating a plan is recommended, said beside its card.

// advise adds that to a checked reply. drafted: it came with a plan. One
// whose original goes without its sound says first which way does that
// (only 参考模式), in place of the plan's own note of it.
func (c *planCheck) advise(ctx context.Context, reply string, drafted bool) string {
	prompt, files := c.j.Input.Prompt, len(c.files.seconds)
	if drafted && core.PlanRevoices(reply) && strings.Contains(reply, `"editMode":true`) && !core.SkipModeAdvice(prompt) && !strings.Contains(reply, core.RevoiceTip) && !strings.Contains(reply, core.RevoiceAgain) {
		tip := core.RevoiceAgain // told in full on the turn that asked for it
		if strings.Contains(reply, core.RevoiceNote) {
			tip = core.RevoiceTip
		}
		reply = tip + "\n\n" + cleanModeIntro(strings.Replace(reply, core.RevoiceNote+"\n\n", "", 1)) // not what the model says of the mode
	}
	editors, editable := turnEdit(c.j)
	retry := c.memory.FaceRetryTip(prompt, editors, editable, videosIn(c.have))
	advice := c.memory.EditAdvice(prompt, editors, editable, videosIn(c.have))
	if drafted {
		advice = core.AgentEditing(c.question) && strings.Contains(reply, `"editMode":true`)
		if planBlock.MatchString(reply) && (!advice || core.SkipModeAdvice(prompt)) {
			reply = cleanModeIntro(reply)
		}
	}
	if core.SkipModeAdvice(prompt) || retry == "" && !advice {
		return reply
	}
	if _, card := turnShows(c.j); card && strings.Contains(reply, `"editMode":true`) {
		return c.preselect(ctx, reply, retry)
	}
	source := c.memory.AdviceOriginal(prompt, reply, files)
	if source == "" || !slices.Contains(editable, source) {
		return reply
	}
	if recastOpen(c.j, c.memory, source) { // its card will open on 复刻模式
		if retry = recastRetry(c.memory, c.files.original(source), retry); retry == "" && core.SwapsSomebody(prompt) {
			return recommendRecast(reply)
		}
	}
	prefer := c.memory.PreferReferenceFor(prompt, reply) && !c.narrowed
	if retry == core.RetryReference || retry == "" && prefer {
		if !canReferencePerson(videoModels(ctx, c.store), c.files.seconds, source) {
			if retry != "" {
				if cleaned := cleanModeIntro(reply); cleaned != "" {
					return cleaned
				}
				return "当前未确认有匹配的参考模型。可以先核对人物与参考图的对应关系，或补充清晰的正脸照。"
			}
			return recommendMode(reply, editors, false, recastTip(c.j, reply))
		}
	}
	if plain, _ := turnShows(c.j); retry != "" && !plain && !planBlock.MatchString(reply) {
		return core.WithNext(faceRetryTip(reply, retry), map[string]string{core.RetryEdit: "用编辑模式重试", core.RetryReference: "用参考模式重试", core.RetryRecast: "用复刻模式重试"}[retry])
	}
	if retry != "" {
		return faceRetryTip(reply, retry)
	}
	return recommendMode(reply, editors, prefer, recastTip(c.j, reply))
}

// preselect has the card open on the way that is best, for a client that does:
// which it is need not be said, only why it is another one this time. Where the
// plan only puts somebody else into the original that is 复刻模式, always.
func (c *planCheck) preselect(ctx context.Context, reply, retry string) string {
	way, said, source := "edit", "编辑模式", c.memory.AdviceOriginal("", reply, 0)
	whole := retry == core.RetryReference || retry == "" && c.memory.PreferReferenceFor(c.j.Input.Prompt, reply) && !c.narrowed
	switch {
	case recastTip(c.j, reply) != "": // asked for: the plan has it
		return core.RecastWait + "\n\n" + core.WithPrefer(cleanModeIntro(reply), way)
	case !(retry != "" && c.memory.RecastMissed()) && recastOpen(c.j, c.memory, source) && c.memory.RecastBest(c.j.Input.Prompt, reply, c.files.original(source)):
		way, said = core.RecastWay, "复刻模式"
	case whole && canReferencePerson(videoModels(ctx, c.store), c.files.seconds, source):
		way, said = "ref", "参考模式"
	}
	reply = core.WithPrefer(onlyWay(cleanModeIntro(reply), said), way)
	if retry != "" {
		return "这次换成" + said + "再试一次，方案卡已经选好。\n\n" + reply
	}
	return reply
}

// opensRecast: the card of this client can open on 复刻模式, for some video of
// the project.
func opensRecast(j core.Job) bool {
	t := j.Input.AgentTurn
	return t != nil && t.Card && t.RecastOwn && slices.ContainsFunc(t.Recasts, func(r core.RecastModel) bool {
		return slices.Contains(r.Ways, core.RecastSwap) && len(r.Videos) > 0
	})
}

// recastOpen: so it does, as a model of it takes the original and the user has
// named no other way.
func recastOpen(j core.Job, m core.AgentMemory, source string) bool {
	return opensRecast(j) && m.RecastTakes(j.Input.Prompt, source)
}

// recastRetry is the way to try next where recastOpen: 复刻模式, unless it is
// what the user is not content with, or more than a person was changed.
func recastRetry(m core.AgentMemory, of core.Original, retry string) string {
	if retry != "" && !m.RecastMissed() && m.OnlySwapped(of) {
		return core.RetryRecast
	}
	return retry
}

// wayToRetry is what the model is told that the system will recommend.
func wayToRetry(j core.Job, m core.AgentMemory, of core.Original, retry string) string {
	if recastOpen(j, m, of.Name) {
		return recastRetry(m, of, retry)
	}
	return retry
}

func faceRetryTip(reply, tip string) string {
	original := reply
	reply = cleanModeIntro(reply)
	mode := "编辑模式"
	switch tip {
	case core.RetryReference:
		mode = "参考模式"
	case core.RetryRecast:
		mode = "复刻模式"
	}
	if strings.TrimSpace(original) == "" {
		return original
	}
	if strings.Contains(planBlock.ReplaceAllString(reply, ""), mode) {
		return reply
	}
	if planBlock.MatchString(reply) {
		return tip + "\n\n" + reply
	}
	said, next := core.CutNext(reply)
	return strings.TrimSpace(said) + "\n\n" + tip + next
}

// recastTip leads a reply whose plan was made for 复刻模式 (core.RecastTip).
func recastTip(j core.Job, reply string) string {
	if models := turnRecasts(j); len(models) > 0 {
		return core.RecastTip(reply, models, j.Input.AgentTurn.RecastOwn)
	}
	return ""
}

// Replace only a leading mode recommendation, never quoted dialogue or JSON.
var modeIntro = regexp.MustCompile(`^\s*(?:这次|本次|本轮|这版|我)?(?:建议|推荐|优先|采用|使用|选择)(?:优先)?(?:使用|用|选择|采用)?[「“]?(?:编辑|参考)模式[」”]?(?:，可选模型有[^。\n]*)?[。！\n]`)

func cleanModeIntro(reply string) string {
	return strings.TrimSpace(modeIntro.ReplaceAllString(reply, ""))
}

// recommendRecast says so beside an answer to whether somebody can be replaced.
func recommendRecast(reply string) string {
	reply = cleanModeIntro(reply)
	if reply == "" || strings.Contains(planBlock.ReplaceAllString(reply, ""), "复刻模式") {
		return reply
	}
	return core.RecastAdvice + "\n\n" + reply
}

// The model may return a plan alone. Keep the recommendation outside its
// JSON so it never becomes part of the generation prompt.
func recommendMode(reply string, editors []string, preferRef bool, recast string) string {
	if len(editors) == 0 || strings.TrimSpace(reply) == "" {
		return reply
	}
	reply = cleanModeIntro(reply)
	prose := planBlock.ReplaceAllString(reply, "")
	if preferRef {
		if strings.Contains(prose, "参考模式") {
			return reply
		}
		return core.ReferenceTip + "\n\n" + reply
	}
	tip, said := core.EditTip, "编辑模式"
	if recast != "" { // made for 复刻模式: where to confirm it, and how long it takes
		tip, said = recast, "已按复刻模式出方案"
	}
	if strings.Contains(prose, said) {
		return reply
	}
	return tip + "\n\n" + reply
}
