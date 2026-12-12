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
		for _, label := range []string{"模板、优秀、创作", "按分类直接点选技能名", "用法看输入框提示", "生成同款", "去编辑页精调", "我的 → 生成记录", "任务队列", "修改后再试",
			"生成失败自动退回", "积分将在平台核实后退回", "点「可用积分」", "联系微信客服", "不要提充值、购买或付款", "不能替用户点按钮"} {
			if !strings.Contains(prompt, label) {
				t.Errorf("%s: missing %q", skill.ID, label)
			}
		}
		if strings.Index(prompt, "【豆播使用说明") > strings.Index(prompt, skill.Instruction) {
			t.Error("the guide goes with the fixed part, before the skill")
		}
	}
	if !strings.Contains(agentGuide, "AI混剪（上传 1–10 个图片和视频") || !strings.Contains(agentGuide, "暂未开放时就是还不能用") { // open while the server can render it
		t.Error("AI混剪 not told as it is")
	}
	for _, never := range []string{"中转", "上游", "购买积分", "去充值"} {
		if strings.Contains(agentGuide, never) {
			t.Errorf("the guide says %q", never)
		}
	}
}
