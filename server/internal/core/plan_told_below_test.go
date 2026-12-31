package core

import (
	"encoding/json"
	"strings"
	"testing"
)

// The narration stood below the shots of the prompt and in no shot of the card:
// "怎么没有旁白了？".
func TestANarrationBelowTheShotsIsOnTheCard(t *testing.T) {
	const told = "我做纸箱印刷三十五年，帮企业对接好货。年关将至，我建了一个甄选群，每天分享精品。一手货源，一件也是批发价。想开线上超市，可以免费加盟，随时联系我。"
	card := func(row, line string) (string, facePlan) {
		reply := SayRest("好的。\n```plan\n" + string(Data(map[string]any{"kind": "video", "duration": 30,
			"prompt": "镜头1（00—07秒）：她站在门店入口，对镜头微笑。\n镜头2（07—15秒）：镜头沿货架平移。\n镜头3（15—30秒）：她回到镜头前点头。\n" + row + "\n【光线】柔光。",
			"shots":  []map[string]string{{"time": "0-7秒", "scene": "门店入口", "line": line}, {"time": "7-15秒", "scene": "货架"}, {"time": "15-30秒", "scene": "收尾"}}})) + "\n```")
		var plan facePlan
		if err := json.Unmarshal([]byte(planFence.FindStringSubmatch(reply)[2]), &plan); err != nil {
			t.Fatal(err)
		}
		return reply, plan
	}
	for _, row := range []string{"旁白：" + told, "【旁白】" + told, "全片旁白（画外）：" + told, "口播文案：" + told} {
		_, plan := card(row, "")
		all := ""
		for i, shot := range plan.Shots {
			if all += shot.Line; shot.Line == "" || !strings.Contains(plan.Prompt, shot.Line) {
				t.Errorf("%.12s: shot %d shows %q", row, i+1, shot.Line)
			}
		}
		if all != told {
			t.Errorf("%.12s: %s", row, all)
		}
	}
	// What a voice is like is not what it says, and a card with its lines stays.
	for _, c := range [][2]string{{"旁白：温柔的女声，语速舒缓，像跟老朋友说话一样自然。", ""}, {"声音：门店里的脚步声，纸盒轻碰的声音，远处的人声。", ""}, {"旁白：" + told, "欢迎来到我的店。"}} {
		if _, plan := card(c[0], c[1]); plan.Shots[0].Line != c[1] || plan.Shots[1].Line != "" {
			t.Errorf("%s: %+v", c[0], plan.Shots)
		}
	}
}
