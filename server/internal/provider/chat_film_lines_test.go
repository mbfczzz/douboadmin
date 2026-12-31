package provider

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"
)

// A script given for a whole drama is told part by part: each part has its own
// lines and none of another's.
func TestAScriptIsToldPartByPart(t *testing.T) {
	lines := strings.Split("男：你昨天去哪了？|女：我在公司加班到十二点。|男：你同事说你六点就走了。|女：你查我？你凭什么查我？|男：因为我看见你上了别人的车。|女：那是我爸派来接我的司机。", "|")
	told := func(from, to int) (out string) {
		for i, line := range lines[from:to] {
			who, words, _ := strings.Cut(line, "：")
			out += fmt.Sprintf("镜头%d（%d—%d秒）：%s主开口说：“%s”\n", i+1, i*10, i*10+10, who, words)
		}
		return out
	}
	film := map[string]any{"title": "接我的司机", "cast": []any{map[string]any{"name": "男主", "look": "短发"}, map[string]any{"name": "女主", "look": "长发"}},
		"parts": []any{map[string]any{"title": "质问", "seconds": 30, "story": "质问"}, map[string]any{"title": "真相", "seconds": 30, "story": "真相"}}}
	for _, ask := range []string{"做一个1分钟的短剧\n", "分两段拍这个剧本：\n"} {
		d := filmProjectOf(t)
		j := d.ask(ask + strings.Join(lines, "\n"))
		part := func(q string, said map[string]any) (prompt, note string) {
			if q != "" {
				j = d.ask(q)
			}
			turn := projectTurn(t.Context(), d, j, true)
			answer := markedPlan(t.Context(), d, turn, filmPlan(said))
			var plan struct{ Prompt string }
			if g := planBlock.FindString(answer); g == "" || json.Unmarshal([]byte(g[strings.Index(g, "{"):strings.LastIndex(g, "}")+1]), &plan) != nil {
				t.Fatal(answer)
			}
			prompt = plan.Prompt
			_, note = d.told(turn)
			d.save(j, answer)
			return prompt, note
		}
		one, _ := part("", map[string]any{"title": "质问", "part": 1, "film": film, "prompt": told(0, 3)})
		d.make(1, one)
		two, note := part("接着拍", map[string]any{"title": "真相", "part": 2, "prompt": told(3, 6)})
		for i, line := range lines {
			_, words, _ := strings.Cut(line, "：")
			if in := strings.Contains(one, words); in != (i < 3) {
				t.Errorf("%s: part 1 has line %d: %v\n%s", ask, i+1, in, one)
			}
			if in := strings.Contains(two, words); in != (i >= 3) {
				t.Errorf("%s: part 2 has line %d: %v\n%s", ask, i+1, in, two)
			}
		}
		if !strings.Contains(note, "上一段说到“你同事说你六点就走了。”，这一段从“你查我？") {
			t.Error(note)
		}
	}
}

// A message that speaks of a picture and brings none is about the last that the
// user sent, which the model is shown again, beside the frame of the film.
func TestAPictureIsShownAgain(t *testing.T) {
	d := filmProjectOf(t)
	d.put("assets", "her", "u", map[string]any{"type": "image/jpeg", "width": 1080, "height": 1920})
	j := d.ask("做一个60秒的短剧")
	d.save(j, markedPlan(t.Context(), d, projectTurn(t.Context(), d, j, true), filmPlan(map[string]any{"part": 1, "film": map[string]any{"title": "雨夜", "parts": []any{map[string]any{"title": "一", "seconds": 30}, map[string]any{"title": "二", "seconds": 30}}}, "prompt": "她接电话。"})))
	d.make(1, "她接电话。")
	j = d.ask("女主用这张", "her")
	d.save(j, "好的，记下了。")
	for q, again := range map[string]bool{"我刚发的图你没看吧": true, "图里没有项链": true, "接着拍": false, "女主换成图片1": false} {
		turn := projectTurn(t.Context(), d, d.ask(q), true)
		shown := filmShown(turn).Input.Assets
		if slices.Contains(shown, "her") != again || len(turn.Input.Assets) > 0 {
			t.Errorf("%s: shown %v", q, shown)
		}
		note := notSentNow(turn, func(id string) string { return "【" + id + "】" })
		if strings.Contains(note, "【her】是用户前面发的图") != again || !strings.Contains(note, "是上一段成片里的画面，不是用户发的图") {
			t.Errorf("%s: %q", q, note)
		}
	}
	// With a picture of its own the message is about that one, and a model that sees none is shown none.
	if turn := projectTurn(t.Context(), d, d.ask("图里没有项链", "her"), true); len(turn.Input.AgentTurn.Again) > 0 {
		t.Error("shown twice")
	}
	if turn := projectTurn(t.Context(), d, d.ask("图里没有项链"), false); len(turn.Input.AgentTurn.Again) > 0 {
		t.Error("shown to a model that sees nothing")
	}
}
