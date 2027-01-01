package provider

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"doubo/server/internal/core"
)

// oldCard is a card as the old way writes it: no fields of the loop in it.
func oldCard(title, prompt, line string, seconds int) string {
	shots := []any{map[string]any{"time": "0-5秒", "scene": "杯子", "line": line, "onCamera": true}, map[string]any{"time": "5-10秒", "scene": "桌子", "line": []string{}}}
	return "方案在下面。\n```plan\n" + string(core.Data(map[string]any{"kind": "video", "title": title, "prompt": prompt, "duration": seconds, "ratio": "9:16", "resolution": "720p", "shots": shots})) + "\n```"
}

// A card of the old way is given once more as it stands where nothing is to be
// otherwise; else the model has all of it to write it anew, and is asked where
// a line of the user's went.
func TestCardsOfTheOldWayAreKnown(t *testing.T) {
	mug, tent := oldCard("保温杯", "木桌上的保温杯。\n镜头1，女主播说：“早上装的热水，下班还是烫嘴的。”", "早上装的热水，下班还是烫嘴的。", 10), oldCard("露营", "帐篷前的保温杯。\n镜头1，男生说：“喝口热的。”", "喝口热的。", 15)
	open := func(answers ...string) *directedProject {
		d := directedOf(t, answers...)
		d.save(d.ask("保温杯，台词：早上装的热水，下班还是烫嘴的。", "oldpic"), mug)
		d.save(d.ask("再来一条露营的，台词：喝口热的。"), tent)
		return d
	}
	for message, c := range map[string]struct{ call, prompt string }{
		"就按这个生成":     {`edit_plan {"reply":"就按这版来。"}`, "帐篷前的保温杯。"},
		"还是方案1好，就它了": {`edit_plan {"base":1,"reply":"就按这版来。"}`, "木桌上的保温杯。"},
	} {
		d := open(c.call)
		if got := d.say(message); !strings.HasPrefix(got, "就按这版来。\n\n```plan\n") || !strings.HasPrefix(core.PlanPrompt(got), c.prompt) || strings.Count(got, "```") != 2 {
			t.Errorf("%s: %s", message, got)
		}
	}
	d := open(`edit_plan {"base":1,"set":{"ratio":"16:9"},"reply":"横屏了。"}`,
		`make_plan {"asks":["横屏"],"kind":"video","title":"保温杯","duration":10,"ratio":"16:9","shots":[{"seconds":10,"picture":"木桌上的保温杯。","camera":"固定机位","lines":[]}],"not_spoken":[],"reply":"横屏了。"}`, `edit_plan {"reply":"横屏了。"}`)
	d.model.answers = append(d.model.answers, "")[:3]
	got := d.say("回到方案1，改成横屏")
	if told := string(core.Data(d.model.asked[1]["messages"])); !strings.Contains(told, "方案 #1 是旧格式") || !strings.Contains(told, "木桌上的保温杯。") || !strings.Contains(got, `"ratio":"16:9"`) {
		t.Fatal(got, told)
	}
	// The one at hand, written anew without its only line.
	d = directedOf(t, `make_plan {"asks":["横屏"],"kind":"video","title":"保温杯","duration":10,"ratio":"16:9","shots":[{"seconds":10,"picture":"木桌上的保温杯。","camera":"固定机位","lines":[]}],"not_spoken":[],"reply":"横屏了。"}`, `edit_plan {"reply":"横屏了。"}`)
	d.save(d.ask("保温杯，台词：早上装的热水，下班还是烫嘴的。", "oldpic"), mug)
	if d.say("改成横屏"); !strings.Contains(lastAsked(d.model), "「早上装的热水，下班还是烫嘴的。」，这版没有了") {
		t.Fatal(lastAsked(d.model))
	}
}

// Changed by the old way, a card says what it says now: its fields from before
// are shown to nobody, and it is no other work. What an earlier version had to
// say is there for "台词还是用方案1的".
func TestOnlyWhatTheCardsSayNowIsShown(t *testing.T) {
	d := directedOf(t, madeRight, "好。", "好。")
	card := d.say("女孩用图1，15秒放风筝。女孩：风停了。", "oldpic")
	d.save(d.ask("缩短到10秒，台词换成：明天见。"), strings.NewReplacer(`"duration":15,"kind"`, `"duration":10,"kind"`, "“风停了。”", "“明天见。”", `"line":"风停了。"`, `"line":"明天见。"`).Replace(card))
	d.say("第二镜改成风筝挂在树上")
	state := lastAsked(d.model)
	if strings.Contains(state, `\"draft\"`) || strings.Contains(state, "之前的方案 #1 的全部内容") || !strings.Contains(state, "明天见。") || !strings.Contains(state, "台词：女孩「风停了。」") {
		t.Fatal(state)
	}
	if theirs := "```json\n{\"title\":\"开业活动\",\"draft\":true}\n```"; withoutDraft(theirs) != theirs {
		t.Fatal("a block that is none of ours was changed")
	}
	// Who was replaced in a card of the old way is known too.
	swapped := strings.Replace(oldCard("换人", "把@视频1里的女主播换成@图片1", "", 10), `"kind"`, `"faceReplacement":{"faces":[{"role":"女主播","image":"@图片1"}]},"kind"`, 1)
	if got := plansOf([]core.Job{{Result: swapped}}); len(got) != 1 || got[0].known || got[0].plan.Original == nil || got[0].plan.Original.Swaps[0].To != "图片1" {
		t.Fatalf("%+v", got)
	}
}

// A project keeps the skill that it was opened with before several could be
// pinned.
func TestAnOldProjectKeepsItsSkill(t *testing.T) {
	d := directedOf(t, "好。")
	row, err := d.Get(t.Context(), "agent_sessions", "proj")
	if err != nil {
		t.Fatal(err)
	}
	var session core.AgentSession
	_ = json.Unmarshal(row.Data, &session)
	session.Skill, session.Skills = "image", nil
	row.Data = core.Data(session)
	if _, err = d.Put(t.Context(), "agent_sessions", row, row.Version); err != nil {
		t.Fatal(err)
	}
	d.say("给我的店做一个")
	if system := fmt.Sprint(d.model.asked[0]["messages"].([]any)[0]); !strings.Contains(system, "【用户选的技能：") {
		t.Fatal(system)
	}
}

// A long text is carried on in a second call. Stopped in that, all that the user
// was reading stays.
func TestStoppedWhileALongTextIsCarriedOn(t *testing.T) {
	d := directedOf(t)
	j := d.ask("写200条放风筝的文案", "oldpic")
	j.Input.Model, j.Input.AgentTurn = "chat", &core.AgentTurn{Card: true, Director: true}
	calls := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		w.Header().Set("Content-Type", "text/event-stream")
		if calls == 1 {
			_, _ = io.WriteString(w, `data: {"choices":[{"delta":{"content":"第1条：风往海那边吹。"},"finish_reason":"length"}]}`+"\n\n"+`data: {"choices":[],"usage":{"prompt_tokens":1000,"completion_tokens":100}}`+"\n\ndata: [DONE]\n\n")
			return
		}
		_, _ = io.WriteString(w, `data: {"choices":[{"delta":{"content":"第2条：线要放长。"}}]}`+"\n\n")
		w.(http.Flusher).Flush()
		for i := 0; i < 400 && !strings.Contains(Partial(r.Context(), d, j.ID), "第2条"); i++ {
			time.Sleep(5 * time.Millisecond)
		}
		if err := StopChat(r.Context(), d, j.ID, j.UserID); err != nil {
			t.Error(err)
		}
		<-r.Context().Done()
	}))
	defer srv.Close()
	d.chat.Clients["deepseek"].BaseURL = srv.URL
	if got, err := d.chat.Generate(t.Context(), j); err != nil || !strings.Contains(got, "第1条") || !strings.Contains(got, "第2条：线要放长。") || !strings.HasSuffix(got, "（已停止回复）") {
		t.Fatal(got, err)
	}
}
