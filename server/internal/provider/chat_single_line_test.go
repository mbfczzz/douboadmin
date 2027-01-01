package provider

import (
	"encoding/json"
	"strings"
	"testing"
)

const (
	gust      = "风停了吗？"
	oldAnswer = "还没停呢。"
	newAnswer = "风已经小了。"
	closing   = "我再等一会儿。"
)

func kiteCard(answer string) string {
	return filmPlan(map[string]any{
		"duration": 15,
		"prompt":   "【约束】主角是放风筝的顾客和店员。\n镜头1：顾客握住风筝线，转头开口问：“" + gust + "”店员回答：“" + answer + "”\n镜头2：店员把线轴放回手中，望着远处的风筝。\n镜头3：顾客点头说：“" + closing + "”",
		"shots": []map[string]string{
			{"time": "0-6秒", "scene": "顾客握住风筝线，两人一问一答。", "line": "顾客：“" + gust + "”店员：“" + answer + "”"},
			{"time": "6-9秒", "scene": "店员拿起线轴。"},
			{"time": "9-15秒", "scene": "顾客点头。", "line": closing},
		},
	})
}

func checkKiteDialogue(t *testing.T, got string, seconds int) {
	t.Helper()
	n, parts, prompt := storyCard(t, got)
	var v struct{ Shots []struct{ Line string } }
	block := planBlock.FindStringSubmatch(got)
	if len(parts) > 0 || n != seconds || !strings.Contains(prompt, "店员把线轴放回手中") || !strings.Contains(prompt, "店员回答：“风已经小了") ||
		strings.Count(prompt, "风已经小了") != 1 || strings.Count(prompt, closing) != 1 || strings.Count(prompt, gust) != 1 || strings.Contains(got, "还没停呢") {
		t.Fatal(got)
	}
	if json.Unmarshal([]byte(block[2]), &v) != nil || len(v.Shots) != 3 || !strings.Contains(v.Shots[0].Line, "风已经小了") ||
		!strings.Contains(prompt, v.Shots[0].Line) || v.Shots[1].Line != "" || !strings.Contains(v.Shots[2].Line, closing) {
		t.Fatal("preview would repeat or move a line", v.Shots, prompt)
	}
}

func TestChangingOneReplySurvivesTimingAndVisualChanges(t *testing.T) {
	const brief = "做一个15秒的视频，顾客问：“" + gust + "”店员回答：“" + oldAnswer + "”最后顾客说：“" + closing + "”"
	partial := filmPlan(map[string]any{"duration": 5, "prompt": "镜头1：顾客问：“" + gust + "”店员回答：“" + newAnswer + "”", "part": 1,
		"film": map[string]any{"title": "风筝", "parts": []map[string]any{{"seconds": 5, "title": "提问"}, {"seconds": 10, "title": "收线"}}}})
	for _, ask := range []string{
		"第一段顾客问完，店员回答：“风已经小了。”", "第一段客户问完后店员说风已经小了", "只改第二句台词为“风已经小了。”",
		"第一段店员的台词改成“风已经小了。”，别的都不变", "把店员的“还没停呢。”改成“风已经小了。”", "把第2句“还没停呢”改成“风已经小了”",
	} {
		t.Run(ask, func(t *testing.T) {
			for _, proposal := range []string{kiteCard(oldAnswer), partial, kiteCard(newAnswer)} {
				d := filmProjectOf(t)
				first := d.ask(brief)
				first.Input.AgentTurn.Card = true
				d.save(first, kiteCard(oldAnswer))
				for _, turn := range []struct {
					q       string
					seconds int
					expect  string
				}{
					{ask, 15, ""}, {"只把总时长从15秒改成10秒，其他不变", 10, "10秒"}, {"只把运镜改成固定机位，其他内容都不变", 10, "固定机位"},
					{"只调整光线，改成清晨的侧光，其他都按原来", 10, "清晨"},
				} {
					j := d.ask(turn.q)
					j.Input.AgentTurn.Card = true
					got := markedPlan(t.Context(), d, filmTurn(t.Context(), d, j, false), proposal)
					checkKiteDialogue(t, got, turn.seconds)
					if !strings.Contains(got, turn.expect) {
						t.Fatal(turn.q, got)
					}
					d.save(j, got)
					proposal = kiteCard(oldAnswer)
				}
			}
		})
	}
}

func TestOneVisualChangeDoesNotDropTheRestOfTheAd(t *testing.T) {
	d := filmProjectOf(t)
	d.save(d.ask("拍一个15秒的放风筝短片"), kiteCard(oldAnswer))
	partial := filmPlan(map[string]any{"duration": 5, "part": 1, "prompt": "镜头1：女孩把风筝放在草地上。",
		"film": map[string]any{"title": "起风", "parts": []map[string]any{{"seconds": 5, "title": "草地"}, {"seconds": 10, "title": "收线"}}}})
	for _, tc := range []struct{ q, word string }{
		{"只调整光线，改成清晨的侧光，其他都按原来", "清晨"},
		{"只把运镜改成固定机位，其他内容都不变", "固定机位"},
		{"只改色调，换成黑白画面", "灰阶"},
	} {
		got := checkedExample(t, d, tc.q, partial)
		n, parts, p := storyCard(t, got)
		if n != 15 || len(parts) != 0 || !strings.Contains(p, tc.word) || !strings.Contains(p, oldAnswer) || !strings.Contains(p, closing) || strings.Contains(p, "草地上") {
			t.Error(tc.q, got)
		}
	}
	for _, q := range []string{"去掉所有的旁白，只保留人物对白", "台词不变，把画面改成傍晚"} {
		if got := checkedExample(t, d, q, partial); planBlock.MatchString(got) {
			t.Error(q, got)
		}
	}
}
