package provider

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"regexp"
	"runtime/debug"
	"slices"
	"strings"
	"time"

	"doubo/server/internal/billing"
	"doubo/server/internal/core"
	"doubo/server/internal/director"
	"doubo/server/internal/llm"
)

// directorRounds is how many calls one turn may take: the plan, and putting it
// right. Past that the user is told what stands in the way.
const directorRounds = 4

// leastOutput is how many tokens a further call has to have left of what the
// turn is held for.
const leastOutput = 1500

// direct answers one turn. shown is what the user sees of the call at hand
// while it is written (onText). spent is what its calls used, also where it is
// handed over.
func (p *DirectChat) direct(ctx context.Context, j core.Job, m core.Model, client *llm.Client, key string, shown *string, onText func(string) error) (answer string, spent llm.Usage, err error) {
	defer func() { // a fault of ours costs nobody the answer, and nobody pays for it
		if e := recover(); e != nil {
			slog.Error("director panic", "task", j.ID, "error", e, "stack", string(debug.Stack()))
			answer, spent, err = "", llm.Usage{}, errHandedOver
		}
	}()
	status := func(text string) { _ = p.Store.Progress(context.WithoutCancel(ctx), j, 5, text) }
	status("正在理解你的要求…")
	defer status("")
	desk, err := p.openDesk(ctx, j, m)
	if err != nil {
		return "", spent, err
	}
	stopped := func() bool { return ctx.Err() == nil && stopAsked(ctx, p.Store, j.ID) }
	if stopped() { // while a video was being watched
		return "", spent, chatNotice("已停止回复")
	}
	call, cancel := context.WithCancel(ctx)
	defer cancel()
	Turns.start(j.ID, call, cancel)
	defer Turns.finish(j.ID)
	go watchStop(call, p.Store, j.ID, cancel)

	said := map[string]bool{} // doubts the model was told of
	good := ""                // the last card with nothing against it but these
	fine := taken{}           // the one that is read over
	told := false             // that a plan is handed over by a tool
	read := !j.Input.AgentTurn.DirectorReads
	thinks := j.Input.AgentTurn.DirectorThinks
	most := m.Settings.OutputTokens() + billing.DirectorThinking(thinks) // both count towards one limit
	left := billing.DirectorOutput(m.Settings, thinks)
	for round := 1; ; round++ {
		started := time.Now()
		if *shown = ""; round > 1 { // the app puts more text behind what it has
			onText = nil
		}
		reply, err := client.Chat(call, llm.Request{Model: key, Messages: desk.messages, MaxTokens: min(most, left), Tools: desk.offer.Tools(),
			Think: thinks, OnText: onText, OnCall: func(name string) {
				if name != director.HandOver {
					status("正在写方案…")
				}
			}})
		words := strings.TrimSpace(*shown)
		if err != nil && words != "" && stopped() {
			reply.Usage.Input, reply.Usage.Output = estimateTokens(desk.messages), len([]rune(words))
		} else if err == nil && reply.Usage.Input+reply.Usage.Output == 0 { // the provider did not say: count characters instead
			reply.Usage.Input, reply.Usage.Output = estimateTokens(desk.messages), written(reply)
		}
		spent, left = spent.And(reply.Usage), left-reply.Usage.Output
		logDirectCall(j, key, "director", started, reply.Usage, err)
		switch {
		case err != nil && stopped() && words == "":
			return "", spent, chatNotice("已停止回复")
		case err != nil && stopped():
			return cutShort(words, "（已停止回复）"), spent, nil
		case err != nil && good != "" && ctx.Err() == nil: // the second thoughts failed, not the plan
			return good, spent, nil
		case err != nil:
			return "", spent, err
		}
		if one, rest := callInText(reply.Text); len(reply.Calls) == 0 && one.Name != "" {
			one.ID = fmt.Sprintf("written_%d", round) // no two in a talk may be the same
			reply.Calls, reply.Text = []llm.ToolCall{one}, rest
		}
		if desk.passed != nil && good != "" && (len(reply.Calls) == 0 || confirms(reply.Calls)) {
			return desk.retold(reply.Calls, reply.Text, fine), spent, nil // read over, and nothing found
		}
		if len(reply.Calls) == 0 {
			switch plan := hasPlan(reply.Text) || namesTool.MatchString(reply.Text) || ofPlan.MatchString(reply.Text); {
			case good != "" && (told || !claims(reply.Text, true)): // it was asked to think again, and stands by what it has
				return beside(good, reply.Text), spent, nil
			case reply.Text == "" && reply.Usage.Truncated && thinks != "" && !strings.HasPrefix(key, "ep-"): // it reasoned until there was no room to answer; an endpoint of 方舟 does as it is set there
				thinks, most = "", m.Settings.OutputTokens()
				continue
			case reply.Text == "":
				return "", spent, &llm.Error{Message: "对话模型没有返回内容，请换个说法重试", Notice: true}
			case plan && told: // it writes its plans as text, which the old way reads
				return "", spent, errHandedOver
			case plan || !told && (claims(reply.Text, len(desk.plans) > 0 || good != "") || round == 1 && unfinished(reply.Text)):
				told = true
				desk.messages = append(desk.messages, reply.Message(), map[string]string{"role": "user", "content": notByTool})
				continue
			case reply.Usage.Truncated && round == 1: // a long text is carried on
				text, more, err := continueReply(call, client, key, desk.messages, m.Settings.OutputTokens(), m.Settings.ReplyRounds(), reply.Text, llm.Usage{Truncated: true}, onText)
				if spent = spent.And(more); err != nil && !stopped() {
					return "", spent, err
				} else if err != nil { // what the user was reading when they stopped it
					if words := strings.TrimSpace(*shown); len([]rune(words)) > len([]rune(text)) {
						spent, text = spent.And(llm.Usage{Input: estimateTokens(desk.messages), Output: len([]rune(words)) - len([]rune(text))}), words
					}
					return cutShort(text, "（已停止回复）"), spent, nil
				}
				spent.Truncated = more.Truncated
				return text, spent, nil
			}
			spent.Truncated = reply.Usage.Truncated
			return reply.Text, spent, nil
		}
		if slices.ContainsFunc(reply.Calls, func(c llm.ToolCall) bool { return c.Name == director.HandOver }) {
			return "", spent, errHandedOver
		}
		status("正在核对方案…")
		got := desk.take(reply.Calls, reply.Text, said, round >= directorRounds)
		if reply.Usage.Truncated {
			got = refused("写得太长，没写完就被截断了。画面和说明写短一些。")
		}
		desk.lost = desk.lost || got.lost && reply.Calls[0].Name == director.MakePlan
		if len(got.open) == 0 {
			if read || round >= directorRounds || left < 2*leastOutput || desk.sent.slight() {
				return got.card, spent, nil
			}
			status("正在通读一遍…")
			read, good, fine, desk.passed, desk.sent.edit = true, got.card, got, got.plan, nil
			desk.messages = append(append(desk.messages, reply.Message()), answered(reply.Calls, readOver+got.plan.Shown())...)
			continue
		}
		if got.card != "" {
			good = got.card
		}
		slog.Info("director plan sent back", "task", j.ID, "round", round, "problems", strings.Join(got.open, " / "))
		if good != "" && (round >= directorRounds || left < leastOutput) {
			return good, spent, nil
		} else if round > directorRounds || left < leastOutput {
			return notMade(got.user), spent, nil
		}
		desk.messages = append(append(desk.messages, reply.Message()), sentBack(reply.Calls, got, round == directorRounds)...)
	}
}

// sentBack is what the model is told of a plan that is not made yet, one
// answer to each of its calls.
func sentBack(calls []llm.ToolCall, got taken, last bool) (out []any) {
	list := "\n- " + strings.Join(got.open, "\n- ")
	back := "还没有出方案，先看下面几处：" + list + "\n刚才交的内容已经记下。要改就用 edit_plan 只补要改的地方，不填 base（没变的不用重复，镜头编号照你刚才用的）；要撤掉刚才写的，就设成 null 或写回原来的。改动大才用 make_plan 重新交完整的一份。"
	if got.lost {
		back = "还没有出方案：" + list + "\n这次交的没有记下。改好后，把这一次要交的完整地重新交一遍。"
	}
	if got.card != "" {
		back += "看过觉得本来就对，就再调用一次 edit_plan，只写 reply。只用文字回答，方案就保持原样。"
	} else {
		back += "这几处改好了才能出方案。"
	}
	back += "用户没有看到刚才那份：reply 要写完整（他问的、要的标题文案都在里面），直接说方案是什么样、按他的话改了什么，不提这次补正。"
	if last {
		back = "还是没有通过：" + list + "\n这次不要再调用工具。用一两句大白话告诉用户卡在哪里、需要他做什么或有什么别的选择。"
	}
	return answered(calls, back)
}

// answered is what the model is told, once for all of its calls.
func answered(calls []llm.ToolCall, text string) (out []any) {
	for i, call := range calls {
		if i > 0 {
			text = "见上一条。"
		}
		out = append(out, call.Result(text))
	}
	return out
}

// readOver is asked of a plan that has nothing against it that can be counted.
const readOver = `编号、时长和原话都核对过了。交给用户之前，你自己对着他的话通读一遍下面这份完整的方案：
1. 他这句话里的每个要求都做到了吗？他问的、另外要的，reply 里都答了吗？
2. 他没让动的台词、时长、人物和以前定下的要求，有没有被动到？
3. 有没有互相打架的地方：各镜画面、rules、light、color、sound、camera 里，还留着跟这次改动相反的旧话，或者同一个人、同一件东西前后两个样？
4. reply 说到的每一处，方案里真的是这样吗？
只改真有问题的地方，别的一个字不动，也不要为了更好看去重写：有问题就用 edit_plan 补正（镜头编号照下面的 no，不填 base）；没有问题，就再调用一次 edit_plan，只写 reply。
两种情况 reply 都要重新写完整，用户只看得到这一次写的：他问的、要的标题文案都在里面；说到改了什么、多少秒、哪样没做，以下面这份方案为准，没变的不用报一遍；不提核对和补正。
`

// confirms: the calls change nothing.
func confirms(calls []llm.ToolCall) bool {
	return !slices.ContainsFunc(calls, func(c llm.ToolCall) bool {
		var one director.Changed
		missed, err := director.Read(c.Name, c.Arguments, &one)
		return c.Name != director.EditPlan || err != nil || len(missed)+len(one.Shots)+len(one.Set) > 0
	})
}

// namesTool: a call that came as markup in the text, half of it or wrongly
// written, which nobody is to read.
var namesTool = regexp.MustCompile(`\b(?:` + director.MakePlan + `|` + director.EditPlan + `|` + director.HandOver + `)\b`)

// ofPlan is a plan's JSON that is not whole.
var ofPlan = regexp.MustCompile("```(?:json|plan)?\\s*\\{[^`]*\"(?:shots|swaps|original)\"\\s*:")

// callInText is a call that the model wrote out as text, the fields of a tool in
// it, and the words around that.
func callInText(text string) (call llm.ToolCall, rest string) {
	if strings.Count(text, "```")%2 > 0 { // never closed
		text += "\n```"
	}
	blocks := planBlock.FindAllStringSubmatchIndex(text, -1)
	if at := strings.Index(text, "{"); len(blocks) == 0 && at >= 0 && strings.HasSuffix(strings.TrimRight(text, " \n)"), "}") {
		if lead := strings.TrimSpace(strings.TrimRight(strings.TrimSpace(text[:at]), "(")); lead == "" || namesTool.MatchString(lead) && len(lead) < 20 { // edit_plan({…})
			blocks = [][]int{{0, len(text), 0, 0, at, strings.LastIndex(text, "}") + 1}}
		}
	}
	for _, at := range blocks {
		body := text[at[4]:at[5]]
		var fields map[string]json.RawMessage
		if json.Unmarshal([]byte(body), &fields) != nil && json.Unmarshal(core.LooseJSON(body), &fields) != nil || fields["prompt"] != nil {
			continue
		}
		name := ""
		if _ = json.Unmarshal(fields["name"], &name); namesTool.MatchString(name) && fields["arguments"] != nil {
			if body = string(fields["arguments"]); strings.HasPrefix(body, `"`) { // as a text in the JSON
				_ = json.Unmarshal(fields["arguments"], &body)
			}
		} else if name = ""; fields["to"] != nil && len(fields) == 1 {
			name = director.HandOver
		} else if fields["kind"] != nil && (fields["shots"] != nil || fields["original"] != nil || fields["picture"] != nil) {
			name = director.MakePlan
		} else if fields["set"] != nil || fields["reply"] != nil || fields["shots"] != nil && strings.Contains(body, `"no"`) {
			name = director.EditPlan
		}
		if name != "" {
			rest = namesTool.ReplaceAllString(text[:at[0]]+text[at[1]:], "")
			return llm.ToolCall{Name: name, Arguments: body}, strings.Trim(rest, "()：: \n")
		}
	}
	return call, text
}

// notMade is what the user hears in the end, if the model has found no words
// for it: what is told to that is not for them.
func notMade(why []string) string {
	if len(why) == 0 {
		return "抱歉，这一版没能做成。换个说法再说一次，或者先告诉我最要紧的是哪一点，我重新出一版。"
	}
	return "抱歉，这一版没能做成：" + strings.Join(why, "") + "\n\n你看怎么调整，说一声我就重新出一版。"
}

// beside is a card with what the model said when it was asked about it.
func beside(card, words string) string {
	if words = withoutPlan(words); words == "" || len([]rune(words)) > 200 || claims(words, true) {
		return card
	}
	return strings.Replace(card, "\n\n```plan\n", "\n\n"+words+"\n\n```plan\n", 1)
}

// written is how much of a reply the model wrote, in characters.
func written(r llm.Reply) int {
	n := len([]rune(r.Text))
	for _, c := range r.Calls {
		n += len([]rune(c.Arguments))
	}
	return n
}
