package provider

import (
	"doubo/server/internal/core"
	"encoding/json"
	"strings"
	"testing"
)

const walkClock = "拍一段13秒的小短剧。\n【0～3 秒】\n男生说：“明早去海边吗？”\n【3～13 秒】\n女生说：“我们先去买早饭，然后从河边的小路走过去。”"
const walkTalk = "镜头1：男生轻轻抬头说：“明早去海边吗？”\n镜头2：女生笑着说：“我们先去买早饭，然后从河边的小路走过去。”"

func TestClockStaysThroughSceneChanges(t *testing.T) {
	s := filmProjectOf(t).projectStory
	reply := func(times ...string) string {
		var shots []map[string]any
		for _, stamp := range times {
			shots = append(shots, map[string]any{"time": stamp, "scene": "两人聊天"})
		}
		return filmPlan(map[string]any{"prompt": walkTalk, "shots": shots, "duration": 13})
	}
	check := func(q, answer string) {
		t.Helper()
		j := s.turn(q)
		got := markedPlan(t.Context(), s, j, answer)
		if !strings.Contains(got, "0-3秒") || !strings.Contains(got, "3-13秒") || strings.Contains(got, "6-13秒") || !strings.Contains(got, "00—03秒") || !strings.Contains(got, "03—13秒") {
			t.Fatal(q, got)
		}
		for _, line := range []string{"明早去海边吗", "我们先去买早饭"} {
			if strings.Count(core.PlanPrompt(got), line) != 1 {
				t.Error(q, got)
			}
		}
		s.save(j, got)
	}
	check(walkClock, reply()+"\n\n```plain\n手写的拍摄说明\n```")
	s.save(s.turn("逐秒写出表情"), "前几秒抬头，接着微笑。")
	check("就这样生成", reply("0-2秒", "2-6秒", "6-10秒", "10-13秒"))
	check("都要现场说话", reply("0-6秒", "6-13秒"))
	check("改成坐在河边", reply("0-5秒", "5-13秒"))
	check("镜头1改成穿白衬衫", reply("0-6秒", "6-13秒"))
	check("0-3秒改成微笑", reply("0-6秒", "6-13秒"))
	got := markedPlan(t.Context(), s, s.turn("重新分配时间，0-5秒男生说话，5-13秒女生说话"), reply("0-5秒", "5-13秒"))
	if !strings.Contains(got, "5-13秒") {
		t.Fatal(got)
	}
}

func TestClockKeepsActorFieldsAndYieldsToNewLength(t *testing.T) {
	s := story(t)
	j := s.turn(walkClock)
	raw := filmPlan(map[string]any{"duration": 13, "prompt": walkTalk, "shots": []map[string]any{
		{"time": "0-6秒", "scene": "他抬头", "onCamera": "男生"}, {"time": "6-13秒", "scene": "她笑了", "onCamera": "女生"},
	}})
	got := markedPlan(t.Context(), s, j, raw)
	if !strings.Contains(got, `"onCamera":"女生"`) || !strings.Contains(got, "3-13秒") {
		t.Fatal(got)
	}
	s.save(j, got)
	got = markedPlan(t.Context(), s, s.turn("整体改成26秒"), raw)
	b := planBlock.FindStringSubmatch(got)
	var p struct{ Duration int }
	if b == nil || json.Unmarshal([]byte(b[2]), &p) != nil || p.Duration != 26 || !strings.Contains(got, "6-26秒") {
		t.Fatal(got)
	}
}
