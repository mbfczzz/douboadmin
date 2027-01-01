package director

import (
	"encoding/json"
	"math/rand/v2"
	"reflect"
	"strings"
	"testing"
)

// Models without a strict schema write these; none is a reason to ask again.
func TestArgumentsAreReadAsMeant(t *testing.T) {
	want := Made{Plan: Plan{Kind: "video", Title: "收线", Duration: 15, Asks: []string{"15秒"}, Cast: []Role{{Name: "女孩", Files: []string{"图片1"}}}, Rules: []string{"不露脸"}, Light: "窗光；偏冷",
		Shots: []Shot{{Seconds: 7.5, Picture: "拉线。", Lines: []Line{{Who: "女孩", Text: "风停了。"}}}}}, NotSpoken: []int{1, 3}, Reply: "好"}
	for name, arguments := range map[string]string{
		"as it should be":     `{"kind":"video","title":"收线","duration":15,"asks":["15秒"],"cast":[{"name":"女孩","files":["图片1"]}],"rules":["不露脸"],"light":"窗光；偏冷","shots":[{"seconds":7.5,"picture":"拉线。","lines":[{"who":"女孩","text":"风停了。"}]}],"not_spoken":[1,3],"reply":"好"}`,
		"numbers as words":    `{"kind":"video","title":"收线","duration":"15秒","asks":["15秒"],"cast":[{"name":"女孩","files":["图片1"]}],"rules":["不露脸"],"light":"窗光；偏冷","shots":[{"seconds":"7.5s","picture":"拉线。","lines":[{"who":"女孩","text":"风停了。"}]}],"not_spoken":["1",3],"reply":"好"}`,
		"one for a list":      `{"kind":"video","title":"收线","duration":15,"asks":"15秒","cast":{"name":"女孩","files":"图片1"},"rules":"不露脸","light":["窗光。","偏冷"],"shots":{"seconds":7.5,"picture":"拉线。","lines":{"who":"女孩","text":"风停了。"}},"not_spoken":[1,3],"reply":"好"}`,
		"JSON within a text":  `{"kind":"video","title":"收线","duration":15,"asks":["15秒"],"cast":"[{\"name\":\"女孩\",\"files\":[\"图片1\"]}]","rules":["不露脸",""],"light":"窗光；偏冷","shots":"[{\"seconds\":7.5,\"picture\":\"拉线。\",\"lines\":[{\"who\":\"女孩\",\"text\":\"风停了。\"}]}]","not_spoken":[1,3],"reply":"好"}`,
		"nulls and no choice": `{"kind":"Video","title":"收线","duration":15,"captions":"keep","style":null,"original":null,"asks":["15秒"],"cast":[{"name":"女孩","files":["图片1"],"look":null}],"rules":["不露脸",null],"light":"窗光；偏冷","shots":[{"seconds":7.5,"picture":"拉线。","lines":[{"who":"女孩","text":"风停了。","voice":""}]}],"not_spoken":[1,3],"reply":"好"}`,
	} {
		var got Made
		if missed, err := Read(MakePlan, arguments, &got); err != nil || len(missed) > 0 || !reflect.DeepEqual(got, want) {
			t.Errorf("%s: %v %v\n%+v", name, missed, err, got)
		}
	}
	var got Made
	if _, err := Read(MakePlan, `{"kind":"video","shots":[{"seconds":5,"pic`, &got); err == nil {
		t.Error("half a plan was taken")
	}
}

// What an edit changes is made wherever the model wrote it, or refused by name:
// never passed over under a reply that says it is done.
func TestAnEditIsMadeOrRefused(t *testing.T) {
	for arguments, made := range map[string]func(Plan) bool{
		`{"duration":30,"reply":"改成30秒了。"}`:                      func(p Plan) bool { return p.Duration == 30 },
		`{"set":{"ratio":"16:9"},"captions":"不要字幕","reply":"好"}`: func(p Plan) bool { return p.Ratio == "16:9" && p.Captions == "none" },
		`{"set":{"shots":[{"no":2,"picture":"钥匙掉在地上。"}]},"reply":"好"}`: func(p Plan) bool {
			return p.Shots[1].Picture == "钥匙掉在地上。" && p.Shots[0].Picture == storyPlan().Shots[0].Picture
		},
		`{"shots":[{"no":2,"do":"delete"}],"reply":"好"}`:                                            func(p Plan) bool { return len(p.Shots) == 2 },
		`{"shots":[{"no":2,"do":"insert","picture":"空走廊。","seconds":2}],"reply":"好"}`:               func(p Plan) bool { return len(p.Shots) == 4 && p.Shots[2].Picture == "空走廊。" },
		`{"shots":[{"no":1,"lines":null}],"reply":"好"}`:                                             func(p Plan) bool { return len(p.Shots[0].Lines) == 0 },
		`{"shots":[{"no":1,"do":"change","seconds":null,"picture":"雨。","lines":null}],"reply":"好"}`: func(p Plan) bool { return len(p.Shots[0].Lines) == 1 && p.Shots[0].Picture == "雨。" },
		`{"set":"{\"duration\":30,\"ratio\":\"16:9\"}","reply":"好"}`:                                func(p Plan) bool { return p.Duration == 30 && p.Ratio == "16:9" },
		`{"set":[{"duration":30},{"ratio":"16:9"}],"reply":"好"}`:                                    func(p Plan) bool { return p.Duration == 30 && p.Ratio == "16:9" },
		`{"shots":{"no":2,"duration":8},"reply":"好"}`:                                               func(p Plan) bool { return p.Shots[1].Seconds == 8 },
		`{"set":{"original":{"video":"视频1","use":"change","swaps":[{"who":"女生","to":"图片1","keep":["发型"]}]}},"reply":"好"}`: func(p Plan) bool {
			return p.Shots == nil && p.Cast == nil && p.Light == "" && p.Ratio == "" && p.Duration == 0 && p.Original.Swaps[0].Keep[0] == "hair"
		},
	} {
		got, problems := edit(t, arguments).Apply(storyPlan())
		if len(problems) > 0 || !made(got) {
			t.Errorf("%s: %+v %v", arguments, got, problems)
		}
	}
	var c Changed
	if missed, err := Read(EditPlan, `{"colour":"红","set":{"ratio":"16:9"},"reply":"改成红的了。"}`, &c); err != nil || len(missed) != 1 || missed[0] != "colour" || c.Set["ratio"] == nil {
		t.Error(missed, err)
	}
	// What a new plan says of its original may stand beside it.
	var made Made
	if _, err := Read(MakePlan, `{"kind":"video","title":"雨夜","use":"reference","video":"视频1","for":"冷色调","shots":[{"seconds":5,"picture":"雨。"}],"reply":"好"}`, &made); err != nil || made.Original == nil || made.Original.Video != "视频1" || made.Original.For != "冷色调" {
		t.Error(err, made.Original)
	}
	if missed, err := Read(MakePlan, `{"kind":"video","title":"雨夜","mood":"冷冷清清的","asks":["15秒"],"asks_done":["15秒",true],"shots":[{"seconds":5,"picture":"雨。"}],"reply":"好"}`, &made); err != nil || len(missed) != 1 || missed[0] != "mood" || len(made.Shots) != 1 {
		t.Error(missed, err)
	}
	// A bracket too many closes the shots early: what is read then is half a plan.
	if _, err := Read(MakePlan, `{"kind":"video","title":"雨","duration":15,"shots":[{"seconds":5,"picture":"女孩站在门口看雨。","lines":[]]},{"seconds":5,"picture":"男孩撑伞跑过来，水花溅起。"},{"seconds":5,"picture":"两人并肩走远。"}],"reply":"好"}`, &Made{}); err == nil {
		t.Error("half a plan was taken")
	}
}

// What nothing can be made of is told by its name, and never dropped under a
// reply that says it is in; what can be told from the text is read.
func TestWhatCannotBeReadIsTold(t *testing.T) {
	shot := func(fields string) string {
		return `{"kind":"video","title":"雨","duration":5,"shots":[{"seconds":5,"picture":"雨。",` + fields + `}],"reply":"好"}`
	}
	for arguments, want := range map[string]string{
		shot(`"lines":["男主：这个位置有人吗？","女主:没有"]`):                                                                                  "",
		shot(`"lines":["这个位置有人吗"]`):                                                                                              "shots.lines",
		shot(`"lines":[],"dialogue":"这个位置有人吗？"`):                                                                                 "shots.dialogue",
		shot(`"lines":[{"who":"旁白","say":"这个位置有人吗？"}]`):                                                                          "shots.lines.say",
		`{"kind":"video","title":"雨","rules":[{"rule":"不露脸"}],"reply":"好"}`:                                                      "rules",
		`{"kind":"video","title":"雨","sound":{"music":"轻快的吉他"},"reply":"好"}`:                                                     "sound",
		`{"kind":"video","title":"雨","original":{"video":"视频1","use":"change","changes":[{"what":"背景","to":"海边"}]},"reply":"好"}`: "original.changes",
	} {
		var made Made
		missed, err := Read(MakePlan, arguments, &made)
		if err != nil || strings.Join(missed, " ") != want {
			t.Errorf("%s: %v %v", arguments, missed, err)
		}
		if want == "" && (len(made.Shots[0].Lines) != 2 || made.Shots[0].Lines[0] != (Line{Who: "男主", Text: "这个位置有人吗？"})) {
			t.Error(made.Shots)
		}
	}
	// A voice by another name is heard, and no lips move to it.
	var made Made
	if _, err := Read(MakePlan, shot(`"lines":[{"who":"女孩","text":"风停了。","voice":"旁白（女声）"},{"who":"女孩","text":"走吧。","voice":"内心OS"}]`), &made); err != nil || made.Shots[0].Lines[0].aloud() || made.Shots[0].Lines[1].aloud() {
		t.Error(err, made.Shots)
	}
}

// Whatever is written into the fields, nothing breaks: it is read or refused.
func TestNoArgumentsBreakAnything(t *testing.T) {
	r, f := rand.New(rand.NewPCG(3, 9)), storyFacts("母亲：就留下这把钥匙。")
	odd := []any{nil, "", "15秒", -3.0, 0.0, 1e9, true, []any{}, []any{nil, "图片1"}, map[string]any{}, "图片9", "@视频1", strings.Repeat("长", 900), map[string]any{"video": "视频1", "use": "change"}}
	var mangle func(v any) any
	mangle = func(v any) any {
		if r.IntN(9) == 0 {
			return odd[r.IntN(len(odd))]
		}
		switch v := v.(type) {
		case map[string]any:
			for k := range v {
				v[k] = mangle(v[k])
			}
		case []any:
			for i := range v {
				v[i] = mangle(v[i])
			}
		}
		return v
	}
	for range 4000 {
		var v map[string]any
		_ = json.Unmarshal(raw(storyPlan()), &v)
		if r.IntN(3) == 0 {
			v["original"] = map[string]any{"video": "视频1", "use": "change", "swaps": []any{map[string]any{"who": "女主播", "to": "图片1"}}}
		}
		if r.IntN(3) == 0 {
			v["series"] = map[string]any{"total": 30, "parts": []any{map[string]any{"seconds": 15, "story": "一"}, map[string]any{"seconds": 15, "story": "二"}}}
		}
		var made Made
		if _, err := Read(MakePlan, string(raw(mangle(v))), &made); err != nil {
			continue
		}
		p := made.Plan.Tidy()
		if p.Duration > 0 && p.Duration < 1000 {
			p.Shots = Fit(p.Shots, p.Duration)
		}
		_ = f.Check(p, storyPlan(), made.NotSpoken, []*Edit{nil, {}}[r.IntN(2)])
		if card, _, err := f.Card(p); err == nil && !json.Valid([]byte(card)) {
			t.Fatal(card)
		}
		var c Changed
		if _, err := Read(EditPlan, string(raw(map[string]any{"set": mangle(v), "shots": mangle([]any{map[string]any{"no": 2, "seconds": 3}}), "reply": "好"})), &c); err == nil {
			next, _ := c.Apply(storyPlan())
			_ = next.Tidy()
		}
	}
}
