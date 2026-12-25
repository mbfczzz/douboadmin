package api

import (
	"doubo/server/internal/core"
	"encoding/json"
	"strings"
	"testing"
)

// The moves cost nothing, are offered only where this server's tools can make
// them, and their words are read for 内容安全 like any other.
func TestThePostMovesAreFreeAndCheckedHere(t *testing.T) {
	a, user := mixFixture(t, true)
	quote := func(edit func(*core.PostEdit)) (int, string) {
		w := call(a, "POST", "/api/jobs/quote", user, "", postInput(func(in *core.JobInput) { edit(in.Mix.Post) }))
		return w.Code, w.Body.String()
	}
	tight, clean := func(p *core.PostEdit) { p.Tight = true }, func(p *core.PostEdit) { p.Clean = true }
	a.MixTools.CanQuiet, a.MixTools.CanClean = false, false
	for want, edit := range map[string]func(*core.PostEdit){"剪掉停顿暂不可用": tight, "降噪暂不可用": clean} {
		if code, body := quote(edit); code != 400 || !strings.Contains(body, want) {
			t.Error(want, code, body)
		}
	}
	if got := call(a, "GET", "/api/mix/config", user, "", nil).Body.String(); strings.Contains(got, `"tight"`) || strings.Contains(got, `"clean":`) {
		t.Error("offered with nothing to make it", got)
	}
	a.MixTools.CanQuiet, a.MixTools.CanClean = true, true
	if got := call(a, "GET", "/api/mix/config", user, "", nil).Body.String(); !strings.Contains(got, `"tight":true`) || !strings.Contains(got, `"clean":true`) {
		t.Error(got)
	}
	for name, edit := range map[string]func(*core.PostEdit){
		"tight": tight, "clean": clean, "reverse": func(p *core.PostEdit) { p.Reverse = true }, "flip": func(p *core.PostEdit) { p.Flip = true },
		"turn": func(p *core.PostEdit) { p.Turn = 270 }, "fades": func(p *core.PostEdit) { p.Fades = "both" },
		"texts": func(p *core.PostEdit) { p.Texts = []core.PostText{{Text: "限时5折", At: 1, To: 3}} },
	} {
		var q struct{ Units int64 }
		if code, body := quote(edit); code != 200 || json.Unmarshal([]byte(body), &q) != nil || q.Units != 0 {
			t.Error(name, code, body)
		}
	}
	for name, edit := range map[string]func(*core.PostEdit){
		"a slant": func(p *core.PostEdit) { p.Turn = 45 }, "no such end": func(p *core.PostEdit) { p.Fades = "middle" },
		"times after a cut": func(p *core.PostEdit) { p.Tight, p.Texts = true, []core.PostText{{Text: "字", At: 1, To: 2}} },
		"past its end":      func(p *core.PostEdit) { p.Texts = []core.PostText{{Text: "字", At: 900, To: 903}} },
	} {
		if code, body := quote(edit); code != 400 {
			t.Error(name, code, body)
		}
	}
	in := postInput(func(in *core.JobInput) { in.Mix.Post.Texts = []core.PostText{{Text: "要检查的字", At: 1, To: 3}} })
	if !strings.Contains(strings.Join(mixWords(in), "|"), "要检查的字") {
		t.Error("words on the picture are not checked")
	}
}
