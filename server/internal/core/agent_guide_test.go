package core

import (
	"strings"
	"testing"
)

// Every Agent project knows how 豆播 is used, in the labels on screen, and
// is told not to speak of payment or the platform's insides.
func TestTheAgentKnowsHowDouboIsUsed(t *testing.T) {
	for _, skill := range AgentSkills {
		prompt := AgentSystemPrompt(skill, nil, nil)
		for _, label := range []string{"模板、优秀、创作", "生成同款", "去编辑页精调", "我的 → 生成记录", "任务队列", "修改后再试",
			"生成失败自动退回", "积分将在平台核实后退回", "点「可用积分」", "联系微信客服", "不要提充值、购买或付款", "不能替用户点按钮"} {
			if !strings.Contains(prompt, label) {
				t.Errorf("%s: missing %q", skill.ID, label)
			}
		}
		if strings.Index(prompt, "【豆播使用说明") > strings.Index(prompt, skill.Instruction) {
			t.Error("the guide goes with the fixed part, before the skill")
		}
	}
	if !strings.Contains(agentGuide, "AI混剪、数字人") { // AI混剪's page opens, but it does not generate yet
		t.Error("AI混剪 told as available")
	}
	for _, never := range []string{"中转", "上游", "购买积分", "去充值"} {
		if strings.Contains(agentGuide, never) {
			t.Errorf("the guide says %q", never)
		}
	}
}
