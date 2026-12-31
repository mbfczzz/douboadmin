package provider

import (
	"cmp"
	"context"
	"doubo/server/internal/core"
	"doubo/server/internal/store"
	"encoding/json"
	"slices"
	"strconv"
	"strings"
	"sync"
)

// The number on the card of a plan is the place of its turn among all the jobs of the
// project, the first being 1: the app counts them so, whatever became of them.

const (
	numberedWords = 900 // of a plan that only a part is taken from
	numberedCards = 8   // told of where a number is on none
)

// numberedPlan is the turn with the plan of such a number, as the project stood before j,
// and the number on its card: where that of n shows no plan, the user has counted the cards.
func numberedPlan(ctx context.Context, s store.Store, j core.Job, n int) (turn core.Job, card int) {
	if n < 1 || j.Input.SessionID == "" || j.CreatedAt.IsZero() {
		return turn, 0
	}
	q := core.JobQuery{User: j.UserID, Session: j.Input.SessionID, CreatedBefore: j.CreatedAt, Page: 1, Size: 100}
	page, err := s.JobPage(ctx, q)
	if err != nil || n > page.Total {
		return turn, 0
	}
	all := page.Total
	if q.Page = (all-n)/q.Size + 1; q.Page > 1 { // the newest come first
		if page, err = s.JobPage(ctx, q); err != nil {
			return turn, 0
		}
	}
	if at := (all - n) % q.Size; at < len(page.Items) && plansHere(page.Items[at]) {
		return page.Items[at], n
	}
	if all > q.Size {
		return turn, 0
	}
	for at := len(page.Items) - 1; at >= 0; at-- {
		if plansHere(page.Items[at]) {
			if n--; n == 0 {
				return page.Items[at], all - at
			}
		}
	}
	return turn, 0
}

func plansHere(j core.Job) bool {
	return j.Input.Kind == "chat" && j.Status == "succeeded" && hasPlan(j.Result) && planTitle.MatchString(j.Result)
}

// optionTurns is how long options that were told in words may still be named by number.
const optionTurns = 6

// namedPlans are the cards that a message names by number, but for the options of a text
// told a few turns before: "方案一：咖啡馆 … 方案二：海边", then "用方案二".
func namedPlans(ctx context.Context, s store.Store, j core.Job) (back int, from []int) {
	if back, from = core.NamedPlans(j.Input.Prompt); back == 0 && len(from) == 0 {
		return 0, nil
	}
	turns, err := recentTurns(ctx, s, j)
	if err != nil {
		return back, from
	}
	for _, turn := range turns[max(0, len(turns)-optionTurns):] {
		told := append(core.ListedPlans(turn.Input.Prompt), core.ListedPlans(planBlock.ReplaceAllString(turn.Result, ""))...)
		if slices.Contains(told, back) {
			back = 0
		}
		from = slices.DeleteFunc(from, func(n int) bool { return slices.Contains(told, n) })
	}
	return back, from
}

// planBack is the turn whose plan a message goes back to.
func planBack(ctx context.Context, s store.Store, j core.Job) (core.Job, bool) {
	back, _ := namedPlans(ctx, s, j)
	turn, card := numberedPlan(ctx, s, j, back)
	return turn, card > 0
}

// numberedNote is what the model is told of the numbers that a message names.
func numberedNote(ctx context.Context, s store.Store, j core.Job) string {
	back, from := namedPlans(ctx, s, j)
	if back > 0 {
		from = append([]int{back}, from...)
	}
	notes := []string{}
	for _, n := range from[:min(len(from), 3)] {
		turn, card := numberedPlan(ctx, s, j, n)
		if card == 0 {
			if core.AsksForPlan(j.Input.Prompt) {
				notes = append(notes, core.NoSuchPlan(n, cardsOf(ctx, s, j)))
			}
			continue
		}
		words := ""
		if n != back {
			words = clipRunes(core.PlanPrompt(turn.Result), numberedWords)
		}
		notes = append(notes, core.NumberedNote(j.Input.Prompt, n, card, planTitle.FindStringSubmatch(turn.Result)[1], core.PlanKind(turn.Result), words, clipRunes(askedOf(ctx, s, j, n, turn), 120)))
	}
	if back == 0 && core.WantsLinesBack(j.Input.Prompt) {
		notes = append(notes, core.LinesBackNote(lastPlans(ctx, s, j)))
	}
	return strings.Join(notes, "\n")
}

// lastPlans are the last reply with a plan and the one before it, "" for none.
func lastPlans(ctx context.Context, s store.Store, j core.Job) (before, last string) {
	turns, err := recentTurns(ctx, s, j)
	at := newestPlan(turns)
	if err != nil || at < 0 {
		return "", ""
	}
	last = turns[at].Result
	if at = newestPlan(turns[:at]); at >= 0 {
		before = turns[at].Result
	}
	return before, last
}

// askedOf is what the message right before j asked of the plan of a number, "" for nothing.
// It was done where a new plan came of it, made from that one.
func askedOf(ctx context.Context, s store.Store, j core.Job, n int, plan core.Job) string {
	page, err := s.JobPage(ctx, core.JobQuery{User: j.UserID, Session: j.Input.SessionID, Kind: "chat", Status: "succeeded", CreatedBefore: j.CreatedAt, Page: 1, Size: 30})
	if err != nil || len(page.Items) == 0 {
		return ""
	}
	others := []string{}
	for _, turn := range page.Items[1:] {
		if turn.ID != plan.ID && hasPlan(turn.Result) {
			others = append(others, turn.Result)
		}
	}
	if core.MadeFrom(page.Items[0].Result, plan.Result, others) {
		return ""
	}
	asked := page.Items[0].Input.Prompt
	if back, _ := core.NamedPlans(asked); back != n || core.OnlyPicks(asked, core.PlanKind(plan.Result)) {
		return ""
	}
	return asked
}

// cardsOf names the last plans of a project by the numbers on their cards.
func cardsOf(ctx context.Context, s store.Store, j core.Job) string {
	page, err := s.JobPage(ctx, core.JobQuery{User: j.UserID, Session: j.Input.SessionID, CreatedBefore: j.CreatedAt, Page: 1, Size: 100})
	if err != nil {
		return ""
	}
	cards := []string{}
	for i, turn := range page.Items {
		if plansHere(turn) && len(cards) < numberedCards {
			cards = append(cards, "#"+strconv.Itoa(page.Total-i)+"《"+planTitle.FindStringSubmatch(turn.Result)[1]+"》")
		}
	}
	slices.Reverse(cards)
	return strings.Join(cards, "、")
}

// planLast has the turn of such a plan as the last one, where a plan goes to the model
// whole; the one it takes the place of is told of by its title.
func planLast(turns []core.Job, plan core.Job) []core.Job {
	if at := newestPlan(turns); at >= 0 && turns[at].ID == plan.ID {
		return turns
	}
	turns = slices.DeleteFunc(slices.Clone(turns), func(t core.Job) bool { return t.ID == plan.ID })
	plan.Result = asWritten(plan.Result)
	return append(turns, plan)
}

// pickedPlan is a reply with the very plan that a message wants by its number, where the
// model wrote it anew or asked which.
func pickedPlan(ctx context.Context, s store.Store, j core.Job, reply string) string {
	n, _ := namedPlans(ctx, s, j)
	turn, card := numberedPlan(ctx, s, j, n)
	if card == 0 || filmStep(j) != nil || !core.OnlyPicks(j.Input.Prompt, core.PlanKind(turn.Result)) || askedOf(ctx, s, j, n, turn) != "" {
		return reply
	}
	if !hasPlan(reply) {
		reply = "这是方案 #" + strconv.Itoa(card) + "《" + planTitle.FindStringSubmatch(turn.Result)[1] + "》，原样给你。\n\n```plan\n{}\n```"
	}
	return cmp.Or(core.WithPlan(reply, asWritten(turn.Result)), reply)
}

// planBacks are the turns of a project that go back to a plan by its number, and the
// project as it was at each such plan.
type planBacks struct {
	to  map[string]string // such a turn -> the one with the plan
	was map[string][]byte
}

func backsIn(ctx context.Context, s store.Store, jobs ...core.Job) planBacks {
	b := planBacks{map[string]string{}, map[string][]byte{}}
	for _, j := range jobs {
		if turn, ok := planBack(ctx, s, j); ok && (j.Input.Kind == "chat" || j.Input.Kind == "") {
			b.to[j.ID], b.was[turn.ID] = turn.ID, nil
		}
	}
	return b
}

// before is the memory that a turn goes on from.
func (b planBacks) before(m core.AgentMemory, j core.Job) core.AgentMemory {
	if then, ok := core.ReadMemory(b.was[b.to[j.ID]]); ok {
		return m.BackOn(then, j.Input.Prompt)
	}
	return m
}

// after keeps the project as it is once a turn is known, if one goes back to it.
func (b planBacks) after(m core.AgentMemory, j core.Job) {
	if _, ok := b.was[j.ID]; ok {
		b.was[j.ID] = core.Data(m)
	}
}

// wentBack keeps the projects as the last messages found them that go back to a plan: such
// a one is read from its beginning, seconds of work for a long one, and is asked for
// several times a turn.
var wentBack = projectsKept{kept: map[string][]byte{}}

type projectsKept struct {
	sync.Mutex
	kept map[string][]byte
}

func (p *projectsKept) of(turn string) (m core.AgentMemory, ok bool) {
	p.Lock()
	data := p.kept[turn]
	p.Unlock()
	return m, data != nil && json.Unmarshal(data, &m) == nil
}

func (p *projectsKept) keep(turn string, m core.AgentMemory) {
	p.Lock()
	defer p.Unlock()
	if len(p.kept) >= 32 {
		clear(p.kept)
	}
	p.kept[turn] = core.Data(m)
}
