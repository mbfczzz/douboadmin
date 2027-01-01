package provider

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"doubo/server/internal/core"
	"doubo/server/internal/llm"
)

// scripted is a chat model that gives these answers one after the other, and
// keeps what it was asked. An answer that begins with a tool's name is a call;
// one that begins with "cut" did not come to its end.
type scripted struct {
	t       *testing.T
	answers []string
	asked   []map[string]any
	silent  bool // says nothing of what a call used
}

func (s *scripted) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	var body map[string]any
	_ = json.NewDecoder(r.Body).Decode(&body)
	s.asked = append(s.asked, body)
	if len(s.asked) > len(s.answers) {
		s.t.Errorf("asked %d times", len(s.asked))
		w.WriteHeader(500)
		return
	}
	answer, delta := s.answers[len(s.asked)-1], map[string]any{}
	if code, _, refused := strings.Cut(answer, " refused"); refused {
		var n int
		_, _ = fmt.Sscan(code, &n)
		w.WriteHeader(n)
		_, _ = io.WriteString(w, `{"error":{"code":"InvalidParameter","message":"tools are not supported by this endpoint"}}`)
		return
	}
	calls := []any{}
	answer, cut := strings.CutPrefix(answer, "cut ")
	for i, one := range strings.Split(answer, "|") {
		if name, arguments, call := strings.Cut(one, " {"); call && (strings.HasSuffix(name, "_plan") || name == "hand_over") {
			id := fmt.Sprintf("call_%d", len(s.asked)+100*i)
			calls = append(calls, map[string]any{"index": i, "id": id, "type": "function", "function": map[string]string{"name": name, "arguments": "{" + arguments}})
		}
	}
	if len(calls) > 0 {
		delta["reasoning_content"], delta["tool_calls"] = "想一想", calls
	} else {
		delta["content"] = answer
	}
	w.Header().Set("Content-Type", "text/event-stream")
	events := []any{map[string]any{"choices": []any{map[string]any{"delta": delta, "finish_reason": map[bool]string{true: "length", false: "stop"}[cut]}}}}
	if !s.silent {
		events = append(events, map[string]any{"choices": []any{}, "usage": map[string]int{"prompt_tokens": 1000, "completion_tokens": 100, "prompt_cache_hit_tokens": 600}})
	}
	for _, event := range events {
		_, _ = fmt.Fprintf(w, "data: %s\n\n", core.Data(event))
	}
	_, _ = io.WriteString(w, "data: [DONE]\n\n")
}

// directed is a project whose turns go through the loop.
type directedProject struct {
	*drama
	chat  *DirectChat
	model *scripted
}

func directedOf(t *testing.T, answers ...string) *directedProject {
	d := &directedProject{drama: filmProjectOf(t), model: &scripted{t: t, answers: answers}}
	srv := httptest.NewServer(d.model)
	t.Cleanup(srv.Close)
	d.put("models", "chat", "", core.Model{ID: "chat", Key: "deepseek:deepseek-flash", Name: "DeepSeek", Kind: "chat", Published: true, Available: true, ReferenceTypes: []string{"image"}, Settings: core.ModelSettings{TokenInputPrice: 0.01, TokenOutputPrice: 0.04}})
	d.chat = &DirectChat{Store: d, Clients: map[string]*llm.Client{"deepseek": {BaseURL: srv.URL, Key: "k"}}, Assets: func(_ context.Context, j core.Job) ([]core.Reference, error) {
		refs := []core.Reference{}
		for range j.Input.Assets {
			refs = append(refs, core.Reference{Type: "image", URL: "https://files.test/1.jpg"})
		}
		return refs, nil
	}}
	return d
}

func (d *directedProject) say(q string, files ...string) string {
	d.t.Helper()
	j := d.ask(q, files...)
	j.Input.Model, j.Input.AgentTurn = "chat", &core.AgentTurn{Card: true, Film: true, Director: true, DirectorThinks: "low"}
	answer, err := d.chat.Generate(d.t.Context(), j)
	if err != nil {
		answer = "ERR " + err.Error()
	}
	d.save(j, answer)
	return answer
}

func lastAsked(s *scripted) string {
	list := s.asked[len(s.asked)-1]["messages"].([]any)
	return string(core.Data(list[len(list)-1]))
}

const madeRight = `make_plan {"asks":["15秒"],"kind":"video","title":"收线","duration":15,"cast":[{"name":"女孩","files":["图片1"]}],"shots":[{"seconds":7,"picture":"女孩拉住风筝线。","camera":"固定机位","lines":[{"who":"女孩","text":"风停了。"}]},{"seconds":8,"picture":"风筝落下。","camera":"跟着风筝下摇","lines":[]}],"reply":"先看手，再看天。"}`

// A plan that is right is a card at once, and says what the model said.
func TestTheLoopMakesACard(t *testing.T) {
	d := directedOf(t, madeRight)
	got := d.say("女孩用图1，15秒放风筝", "oldpic")
	if !strings.HasPrefix(got, "先看手，再看天。\n\n```plan\n") || core.PlanKind(got) != "video" || !strings.Contains(core.PlanPrompt(got), "女孩开口说：“风停了。”") {
		t.Fatal(got)
	}
	asked := d.model.asked[0]
	if asked["thinking"].(map[string]any)["type"] != "enabled" || asked["reasoning_effort"] != "low" || len(asked["tools"].([]any)) != 3 {
		t.Fatal(asked["thinking"], asked["tools"])
	}
	if last := lastAsked(d.model); !strings.Contains(last, "image_url") || !strings.Contains(last, "图片1（这条消息发来的）") || !strings.Contains(last, "女孩用图1，15秒放风筝") {
		t.Fatal(last)
	}
}

// What does not add up goes back to the model with the reason and its own
// reasoning; the user sees only the plan that passed, and pays for both calls.
func TestTheModelPutsItsPlanRight(t *testing.T) {
	d := directedOf(t, strings.Replace(madeRight, "图片1", "图片9", 1), madeRight)
	j := d.ask("女孩用图1，15秒放风筝", "oldpic")
	j.Input.Model, j.Input.AgentTurn = "chat", &core.AgentTurn{Card: true, Director: true}
	got, err := d.chat.Generate(t.Context(), j)
	if err != nil || core.PlanKind(got) != "video" || strings.Contains(got, "图片9") {
		t.Fatal(got, err)
	}
	list := d.model.asked[1]["messages"].([]any)
	back, call := string(core.Data(list[len(list)-1])), list[len(list)-2].(map[string]any)
	if !strings.Contains(back, "没有「图片9」") || !strings.Contains(back, `"tool_call_id":"call_1"`) || call["reasoning_content"] != "想一想" {
		t.Fatal(back, call)
	}
	var e Execution
	row, _ := d.Get(t.Context(), "executions", j.ID)
	if _ = json.Unmarshal(row.Data, &e); e.InputTokens != 2000 || e.OutputTokens != 200 || e.CachedTokens != 1200 || e.Phase != "succeeded" {
		t.Fatalf("%+v", e)
	}
}

// A provider that does not say what a call used is charged for by its length.
func TestUsageThatIsNotSaidIsEstimated(t *testing.T) {
	d := directedOf(t, madeRight)
	d.model.silent = true
	j := d.ask("女孩用图1，15秒放风筝", "oldpic")
	j.Input.Model, j.Input.AgentTurn = "chat", &core.AgentTurn{Card: true, Director: true}
	if _, err := d.chat.Generate(t.Context(), j); err != nil {
		t.Fatal(err)
	}
	var e Execution
	row, _ := d.Get(t.Context(), "executions", j.ID)
	if _ = json.Unmarshal(row.Data, &e); e.InputTokens < 2000 || e.OutputTokens < 200 {
		t.Fatalf("%d in, %d out", e.InputTokens, e.OutputTokens)
	}
}

// A doubt is raised once. A model that stands by its plan is not argued with,
// whether it hands it over again, says so by a word or in words alone.
func TestADoubtIsRaisedOnce(t *testing.T) {
	for _, again := range []string{madeRight, `edit_plan {"reply":"先看手，再看天。图2这版用不上。"}`, "图2这版用不上，方案不变。"} {
		d := directedOf(t, madeRight, again)
		got := d.say("拍一条放风筝的，15秒", "oldpic", "actor")
		if core.PlanKind(got) != "video" || len(d.model.asked) != 2 || !strings.Contains(lastAsked(d.model), "图片2没有用上") || !strings.HasPrefix(got, "先看手，再看天。") || strings.Contains(again, "图2") != strings.Contains(got, "图2这版用不上") {
			t.Error(got, len(d.model.asked))
		}
	}
}

// What was sent back is put right from where it stands: of a new plan as of a
// change only what is wrong has to come again, and nothing else is lost.
func TestACorrectionBuildsOnWhatWasHandedOver(t *testing.T) {
	d := directedOf(t, strings.Replace(madeRight, `"duration":15`, `"duration":70`, 1), `edit_plan {"set":{"duration":30},"reply":"改成 30 秒，一条最长就这么多。"}`)
	d.save(d.ask("做一条喝水的"), "好。\n"+memoryPlan("女孩喝水。"))
	if got := d.say("换一条：女孩用图1放风筝，70秒", "oldpic"); !strings.Contains(got, "风停了。") || !strings.Contains(got, `"duration":30`) || !strings.HasPrefix(got, "改成 30 秒") {
		t.Fatal(got)
	}
	lit := strings.Replace(madeRight, `"reply"`, `"light":"夕阳从左后方照在女孩的白毛衣上。","reply"`, 1)
	d = directedOf(t, lit, `edit_plan {"set":{"cast":[{"name":"女孩","files":["图片2"]}]},"reply":"女孩换成图片2了。"}`, `edit_plan {"set":{"light":"夕阳从左后方照在女孩的蓝外套上。"},"reply":"女孩换成图片2了，光线也跟着改了。"}`)
	d.say("女孩用图1，15秒放风筝", "oldpic")
	if got := d.say("女孩换成图片2", "actor"); !strings.Contains(got, "女孩：@图片2") || !strings.Contains(got, "【光线】夕阳从左后方照在女孩的蓝外套上。") || strings.Contains(got, "@图片1") {
		t.Fatal(got)
	}
}

// The words beside a call are the answer where the call has none.
// A plan that never comes right is no card: the user hears what is in the way.
func TestAWrongPlanNeverBecomesACard(t *testing.T) {
	wrong := strings.Replace(madeRight, `"duration":15`, `"duration":70`, 1)
	d := directedOf(t, wrong, wrong, wrong, wrong, "一条最长只能做 30 秒，要不要分成三条？")
	if got := d.say("做一条70秒的"); planBlock.MatchString(got) || !strings.Contains(got, "最长只能做 30 秒") {
		t.Fatal(got)
	}
	d = directedOf(t, wrong, wrong, wrong, wrong, wrong) // it does not listen either
	if got := d.say("做一条70秒的"); planBlock.MatchString(got) || !strings.Contains(got, "一条视频做不了 70 秒") || strings.Contains(got, "reply") {
		t.Fatal(got)
	}
}

// Each change may come as a call of its own, and all of them count.
func TestSeveralEditsInOneAnswerAreAllMade(t *testing.T) {
	d := directedOf(t, madeRight, `edit_plan {"shots":[{"no":1,"lines":[{"who":"女孩","text":"起风了。"}]}]}|edit_plan {"shots":[{"no":2,"picture":"风筝挂在树上。"}],"set":{"ratio":"16:9"},"reply":"都改好了。"}`)
	d.say("女孩用图1，15秒放风筝", "oldpic")
	if got := d.say("第一句改成起风了，第二镜风筝挂树上，横屏"); !strings.HasPrefix(got, "都改好了。") || !strings.Contains(got, "起风了。") || !strings.Contains(got, "风筝挂在树上。") || !strings.Contains(got, `"ratio":"16:9"`) {
		t.Fatal(got)
	}
	d = directedOf(t, madeRight+"|"+madeRight, madeRight) // two films: one card at a time
	if got := d.say("做两条放风筝的", "oldpic"); core.PlanKind(got) != "video" || !strings.Contains(lastAsked(d.model), "见上一条") {
		t.Fatal(got)
	}
}

// Words about a plan without a call for one leave the user without a card.
// What stands beside a call is kept with the reply, unless it says the same.
// A call that the model wrote out as text is the call.
// A model that writes its plans as text whatever it is told is read the old way.
// Second thoughts that come to nothing cost nobody the plan: the provider fails,
// says nothing, or the model only makes it worse.
func TestAFailedSecondThoughtKeepsThePlan(t *testing.T) {
	worse := strings.Replace(madeRight, "图片1", "图片9", 1)
	for name, then := range map[string][]string{"it fails": {"503 refused"}, "it says nothing": {""}, "it gets worse": {worse, worse, worse}, "worse, then it fails": {worse, "503 refused"}} {
		d := directedOf(t, append([]string{madeRight}, then...)...)
		if got := d.say("拍一条放风筝的，15秒", "oldpic", "actor"); core.PlanKind(got) != "video" || strings.Contains(got, "图片9") || len(d.model.asked) != len(then)+1 {
			t.Error(name, got, len(d.model.asked))
		}
	}
	d := directedOf(t, strings.Replace(madeRight, "图片1", "图片9", 1), "503 refused")
	if got := d.say("拍一条放风筝的，15秒"); !strings.HasPrefix(got, "ERR ") {
		t.Fatal(got)
	}
}

// "往后再延长5秒" makes a second part of two, and no drama: another film after it
// is for the loop again.
func TestALongerVideoIsNoDrama(t *testing.T) {
	card := func(fields string) core.Job {
		return core.Job{Result: "好。\n```plan\n{\"kind\":\"video\",\"prompt\":\"雨。\"" + fields + "}\n```"}
	}
	plain, ours, longer, first, second := card(""), card(`,"part":1,"draft":{}`), card(`,"part":2`), card(`,"part":1`), card(`,"part":"2"`)
	for name, c := range map[string]struct {
		turns []core.Job
		drama bool
	}{
		"none":                           {[]core.Job{plain}, false},
		"ours has only its first part":   {[]core.Job{ours}, false},
		"some seconds more":              {[]core.Job{plain, longer}, true},
		"and then another film":          {[]core.Job{plain, longer, plain}, false},
		"and then only words":            {[]core.Job{longer, {Result: "可以的。"}}, true},
		"a drama of the old way":         {[]core.Job{first, second, plain}, true},
		"one begun here and gone on old": {[]core.Job{ours, second, plain}, true},
		"longer twice, and then another": {[]core.Job{longer, card(`,"part":3`), plain}, false},
	} {
		if got := ofDrama(c.turns); got != c.drama {
			t.Errorf("%s: %v", name, got)
		}
	}
}
