package core

import (
	"strings"
	"testing"
)

// The loop's model is told of plans as it hands them over, and not of the
// blocks that the old way writes them in.
func TestTheLoopsGuideSpeaksOfItsOwnWay(t *testing.T) {
	for _, skill := range append([]AgentSkill{{}}, AgentSkills...) {
		guide := AgentDirectorGuide(skill, nil)
		shared, _, _ := strings.Cut(guide, "【用户选的技能：")
		if strings.Contains(shared, "方案代码块") || !strings.Contains(guide, "reply 里不写这一行") || !strings.Contains(guide, "交方案时也一样") {
			t.Error(skill.ID, "still speaks of blocks")
		}
		if !strings.Contains(guide, AgentToolPages) || !strings.Contains(guide, "复刻模式只换人物") {
			t.Error(skill.ID, "says nothing of where things are")
		}
		// An app that has them on its videos is told of those, as the old way tells it.
		if newer := AgentDirectorGuide(skill, &PostTools{}); strings.Contains(newer, AgentToolPages) || !strings.Contains(newer, PostTools{}.Guide()) {
			t.Error(skill.ID, "sends the user to the old pages")
		}
	}
}

// Which mode a video of an original was made in is read from its job. A new
// film, which has a row on its people too, was made of none.
func TestTheWayThatAVideoWasMade(t *testing.T) {
	swap := "参考@视频1的镜头顺序复刻成片。\n【主体】将@视频1中的女主播主体替换为@图片1中的人物。"
	for want, in := range map[string]JobInput{
		"ref":     {Kind: "video", Mode: "omni_ref", Prompt: swap},
		"edit":    {Kind: "video", Mode: VideoEdit, Prompt: swap},
		RecastWay: {Kind: "video", Mode: VideoEdit, RecastMode: RecastSwap, Prompt: swap},
		"":        {Kind: "video", Mode: "omni_ref", Prompt: "【主体】将军：@图片1（以图为准）。\n镜头1（00—05秒），将军上马。"},
	} {
		if got := WayMade(in); got != want {
			t.Errorf("%q: %q", want, got)
		}
	}
}
