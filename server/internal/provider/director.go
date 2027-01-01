package provider

import (
	"context"
	"errors"
	"log/slog"
	"regexp"
	"slices"
	"strings"

	"doubo/server/internal/billing"
	"doubo/server/internal/core"
	"doubo/server/internal/director"
	"doubo/server/internal/llm"
	"doubo/server/internal/store"
)

// The Agent as a loop (package director): the chat model says what it
// understood by calling a tool, the server checks the facts of it and says
// what is wrong, the model puts that right. It runs for the turns that the API
// marked for it (core.AgentTurn.Director); all others go the way they did.

// directs: a turn goes through the loop. A long drama stays with its own way,
// which knows where it stands, once that has written a part of it; and so does
// what the user tapped on a finished work (接着拍, 剪短, 做成视频).
func directs(ctx context.Context, s store.Store, j core.Job) bool {
	t := j.Input.AgentTurn
	if t == nil || !t.Director || !t.Card || t.Plain || j.Input.SessionID == "" || j.Input.Purpose != "agent" || j.Input.About != "" {
		return false
	}
	turns, err := directorTurns(ctx, s, j)
	return err == nil && !ofDrama(turns)
}

// ofDrama: the old way has written a part of a drama here; a portrait or a cover
// in between ends none. A video that was only made some seconds longer is its
// second part of two as well: that way keeps it while it is the newest plan, and
// what comes after another one is for the loop.
func ofDrama(turns []core.Job) bool {
	began, old, newest := false, false, false
	for _, t := range turns {
		if !hasPlan(t.Result) {
			continue
		}
		part := partPlan.FindStringSubmatch(t.Result)
		if newest = part != nil && !strings.Contains(t.Result, `"`+director.DraftField+`":`); newest {
			old = true
		}
		began = began || part != nil && part[1] == "1" // twice as much longer, it has a third
	}
	return old && began || newest
}

// partPlan is the mark of a part of a drama in the JSON of its card.
var partPlan = regexp.MustCompile(`"part"\s*:\s*"?([1-9][0-9]*)`)

// directed runs a turn through the loop and saves it. done is false where it
// goes on the way it always did: it is not for the loop, the model handed it
// over, or the provider does not take a call with tools. spent is then part of
// that turn's usage.
func (p *DirectChat) directed(ctx context.Context, j core.Job, m core.Model, client *llm.Client, key string, row *core.Record, e *Execution, spent *llm.Usage) (answer string, done bool, err error) {
	if !directs(ctx, p.Store, j) {
		return "", false, nil
	}
	e.Phase = "submitting"
	if err = p.checkpoint(ctx, row, *e); err != nil {
		return "", false, err
	}
	shown := ""
	answer, usage, err := p.direct(ctx, j, m, client, key, &shown, p.partial(ctx, j.ID, false, row, e, &shown))
	switch {
	case errors.Is(err, errHandedOver):
		*spent = usage
		return "", false, nil
	case errors.Is(err, errTurnTaken):
		return "", false, ErrPending
	case toolsRefused(err):
		slog.Warn("director refused, answered the old way", "task", j.ID, "error", err)
		*spent = usage
		return "", false, nil
	case err != nil:
		return "", false, err
	}
	if usage.Truncated {
		answer = cutShort(answer, truncatedNote(answer))
	}
	e.Partial, e.InputTokens, e.OutputTokens, e.CachedTokens = "", usage.Input, usage.Output, usage.Cached
	e.Phase, e.Result = "succeeded", answer
	if err = p.checkpoint(ctx, row, *e); err != nil {
		return "", false, ErrPending
	}
	if m.Settings.TokenPriced() {
		if err = p.recordUsage(ctx, j.ID, m.Settings, usage, billing.Peak(e.StartedAt)); err != nil {
			return "", false, ErrPending // retried from the "succeeded" checkpoint
		}
	}
	return answer, true, nil
}

// errHandedOver: the turn is for one of the other ways of the Agent (a long
// drama, work on a finished video), which have tools of their own.
var errHandedOver = errors.New("handed over")

// toolsRefused: the provider did not take the call as it is made here. The old
// way makes it without tools and with less of the talk. What would be refused
// there too (the key, the balance, what is said) is not tried twice.
func toolsRefused(err error) bool {
	var refused *llm.Error
	if !errors.As(err, &refused) || refused.Retry || refused.User && !strings.Contains(refused.Message, "太长") {
		return refused != nil && refused.Status == 501
	}
	switch refused.Status {
	case 401, 402, 403, 408, 429:
		return false
	}
	return refused.Status >= 400 && refused.Status < 500
}

// A reply without a call leaves the user without a card. Where its own words
// say that something was made or changed, the model is asked about that once:
//
// claimsPlan: that there is a plan, and claimsChange, that the one at hand is
// another now ("我先把第三镜改成…").
var (
	claimsPlan   = regexp.MustCompile(`^(?:好的?|可以|行|没问题|ok)?[，,！!~\s]*(?:(?:新版?的?|这版|这个|第?[一二三四五六七八九两几0-9]+版)?的?方案(?:卡片?)?(?:已经?|都)?(?:更新(?:了|好|$|：)|(?:出好|写好|做好|准备好|生成好|改好|出来)了?)|(?:已经?|这就)?(?:按[^，。\n]{0,16})?(?:出好|出|更新|生成|写好|做好|改好)了[^，。\n]{0,8}方案)|方案如下`)
	claimsChange = regexp.MustCompile(`(?:我(?:先|就|这就|已经?)?把|已经?把|先把|这版把|已经?|这版|现在)[^，,]{0,24}?` + doneTo + `|[^，,]{0,16}` + doneTo + `(?:[^，,]{1,12})?了$|(?:改|换|加|删|调|写|做|出|弄)好了|(?:改|换|加|删|调)了$`)
	// notYet is said of a plan to come, or of plans in general, could of a change
	// that is only thought of, and before of what there was already.
	notYet = regexp.MustCompile(`之后|以后|的话|时候?|后再|^(?:等|如果|要是|若)|[一二三四五六七八九两几0-9]+个方案|？|\?`)
	could  = regexp.MustCompile(`可以|能不能|要不要|会|如果|要是|想|建议|需要|应该|再|之后|以后|等[你您]|时候?|的话|吗|呢|？|\?`)
	before = regexp.MustCompile(`没|不用|还是|上一版|之前|原来|原片|本来|已经是|就行`)
	// ofFilm is talk of a film's making. An answer on that asks something, has a
	// text to copy or ends with what the user may say next (core.AgentNext); one
	// with none of these tells of a plan that it believes to have handed over.
	ofFilm = regexp.MustCompile(`[0-9一二三四五六七八九十]+\s*秒|镜头|第\s*[0-9一二三四五六七八九十]+\s*镜|口播|台词|[竖横][版屏]`)
)

const doneTo = `(?:改成|换成|改为|换为|改到|调成|调到|写成|写进|加上|加进|加到|加入|放进|放到|去掉|删掉|删除|拿掉|缩短|缩到|延长|拉长|压到|补上|补进)`

// claims: a reply says in one of its clauses that a plan is there, or that the
// one at hand was changed.
func claims(reply string, planned bool) bool {
	reply, _, _ = strings.Cut(reply, "接下来：") // what follows is for the user to say
	reply = lineOf.ReplaceAllString(copied.ReplaceAllString(reply, ""), "「」")
	for _, clause := range strings.FieldsFunc(reply, func(r rune) bool { return strings.ContainsRune("。！!；;\n", r) }) {
		clause = strings.TrimSpace(clause)
		if claimsPlan.MatchString(clause) && !notYet.MatchString(clause) || planned && !could.MatchString(clause) && slices.ContainsFunc(strings.FieldsFunc(clause, func(r rune) bool { return r == '，' || r == ',' }), func(part string) bool {
			return claimsChange.MatchString(part) && !before.MatchString(part)
		}) {
			return true
		}
	}
	return false
}

// copied is a text for the user to take along, and lineOf what is said in the
// film: neither tells of the plan.
var (
	copied = regexp.MustCompile("(?s)```.*?```")
	lineOf = regexp.MustCompile(`「[^」]*」|“[^”]*”`)
)

// unfinished: a reply that tells of a film and leaves nothing for the user to
// answer, to take or to tap.
func unfinished(reply string) bool {
	return ofFilm.MatchString(reply) && !strings.Contains(reply, "接下来") && !strings.ContainsAny(reply, "？?") && !strings.Contains(reply, "```")
}

const notByTool = "（系统提示）你没有调用工具，所以用户看不到方案卡。这轮要出方案或改方案，就调用 make_plan 或 edit_plan 交，不要把方案写在回复里；本来就不用出方案，就重新回答一次，不要说方案已经出了。"
