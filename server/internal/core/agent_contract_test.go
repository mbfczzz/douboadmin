package core

import (
	"strings"
	"testing"
)

// A requirement added after a plan is a revision: it goes into a new plan,
// never into a promise ("好的，我会确保…") that something else would act on.
func TestAddedRequirementsAreWrittenIntoANewPlan(t *testing.T) {
	prompt := AgentSystemPrompt(AgentSkills[0], nil, nil)
	for _, want := range []string{"用户补充的要求", "也算修改", "输出完整的新方案", "不要只回复「好的，我会确保……」", "带 @ 的引用", "不是这条消息里的第几张", "方案都要引用它们", "不要猜"} {
		if !strings.Contains(prompt, want) {
			t.Fatal("missing:", want)
		}
	}
}
