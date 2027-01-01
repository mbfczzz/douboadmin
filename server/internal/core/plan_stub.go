package core

import (
	"encoding/json"
	"regexp"
	"strings"
)

var (
	// planStub stood for an earlier plan in what the model was shown of a
	// conversation. It wrote the same itself where its new plan belonged, or one of
	// its own making ("（已输出含完整方案代码块的回复）"): the user read that all was
	// changed, and there was no card to press.
	planStub = regexp.MustCompile(`\s*（这里给出过方案《[^》\n]*》[^）\n]*）\s*|(?m:^[ \t]*（已经?(?:输出|给出|附上|写出|生成)[^）\n]{0,12}(?:方案|代码块)[^）\n]*）[ \t]*$)`)
	// barePlan is where a plan begins that has no fence around it.
	barePlan = regexp.MustCompile(`(?m)^\s*(\{\s*"(?:kind|title|duration|ratio|resolution|prompt|part|film)"\s*:)`)
)

func WithoutStub(reply string) string {
	if !containsAny(reply, "（这里给出过方案", "（已") {
		return reply
	}
	return strings.TrimSpace(planStub.ReplaceAllString(reply, "\n\n"))
}

// A copyable plain-text appendix is not a second card. Don't look
// past a broken plan block to an earlier, superseded plan.
func lastPlanBlock(reply string) []int {
	blocks := planFence.FindAllStringSubmatchIndex(reply, -1)
	for i := len(blocks) - 1; i >= 0; i-- {
		last := blocks[i]
		body := reply[last[4]:last[5]]
		if last[2] >= 0 || !startsWithAny(body, "plain\n", "plain\r\n") {
			return last
		}
	}
	return nil
}

// MissesPlan has a reply with such a stub and no plan say so, and how to get it.
func MissesPlan(reply string) string {
	bare := WithoutStub(reply)
	if bare == reply || planFence.MatchString(bare) {
		return bare
	}
	said, next := CutNext(bare)
	return WithNext(strings.TrimSpace(said)+"\n\n这次的方案卡没有带出来，点「"+planAnew+"」我马上补上。"+next, planAnew)
}

// FencedPlan is a reply whose plan stands in it without a fence, in one: it was
// shown as a page of code, with nothing to press.
func FencedPlan(reply string) string {
	at := barePlan.FindStringSubmatchIndex(reply)
	to := strings.LastIndex(reply, "}")
	if at == nil || strings.Contains(reply, "```") || to < at[2] || !strings.Contains(reply[at[2]:to], `"prompt"`) {
		return reply
	}
	fenced := reply[:at[2]] + "```plan\n" + reply[at[2]:to+1] + "\n```" + reply[to+1:]
	var plan struct{ Prompt string }
	if g := planFence.FindStringSubmatch(RepairPlan(fenced)); g == nil || json.Unmarshal([]byte(g[2]), &plan) != nil || strings.TrimSpace(plan.Prompt) == "" {
		return reply
	}
	return fenced
}
