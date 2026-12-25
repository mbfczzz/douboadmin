package core

import (
	"fmt"
	"strings"
	"testing"
)

var moveTools = PostTools{Erase: true, Hear: true, Dub: true, Translate: true, Separate: true, Tight: true, Clean: true}

// A plan asks for the moves in a model's own words, and the job has them: a
// joint by its name, played backwards, mirrored, turned, in from black, words
// on the picture, the hiss down.
func TestAPlanAsksForTheMoves(t *testing.T) {
	moves := `"joint":"叠化转场","reverse":"是","flip":true,"turn":"逆时针90度","fades":"片头和片尾","clean":true,
		"texts":[{"text":"限时 5 折","at":"3秒","to":6,"position":"上方","size":"大"},{"text":"点击下方购买","from":10,"position":"底部"},"开头的字"]}`
	out, in, _ := boundPost(t, testReel(moveTools), `{"kind":"post","title":"紧凑版","clips":[{"video":"成片1"},{"video":"成片3"}],`+moves)
	p := in.Post()
	if p == nil || p.Tight || p.Joint != PostDissolve || !p.Reverse || !p.Flip || p.Turn != 270 || p.Fades != "both" || !p.Clean {
		t.Fatalf("%s", out)
	}
	if len(p.Texts) != 3 || p.Texts[0] != (PostText{Text: "限时 5 折", At: 3, To: 6, Position: "top", Size: "large"}) ||
		p.Texts[1] != (PostText{Text: "点击下方购买", At: 10, To: 13, Position: "bottom"}) || p.Texts[2] != (PostText{Text: "开头的字", At: 0, To: 3}) {
		t.Fatalf("%+v", p.Texts)
	}
	// 去停顿 with words set at times of the film is refused in words: the times would no longer be right.
	if out, _, fields := boundPost(t, testReel(moveTools), `{"kind":"post","clips":[{"video":"成片1"}],"tight":true,`+moves); !strings.Contains(out, "剪掉停顿后时间会变") || fields != nil {
		t.Fatal(out)
	}
}

func TestTheMovesBecomeAJobAndItsSteps(t *testing.T) {
	out, in, fields := boundPost(t, testReel(moveTools), `{"kind":"post","title":"紧凑版","clips":[{"video":"成片1"},{"video":"成片3"}],"tight":true,"joint":"slide","flip":true,"turn":90,"fades":"out","clean":true}`)
	p := in.Post()
	if p == nil || !p.Tight || p.Joint != PostSlide || !p.Flip || p.Turn != 90 || p.Fades != "out" || !p.Clean {
		t.Fatalf("%s", out)
	}
	if steps := fmt.Sprint(fields["steps"]); steps != "[拼接 2 段 剪辑 剪掉停顿 滑动转场 镜像 旋转 90 度 降噪 片尾淡出]" || fields["duration"] != 28.2-PostOverlap {
		t.Error(steps, fields["duration"])
	}
	// What this server cannot do now is taken out and named; the rest is made.
	out, in, _ = boundPost(t, testReel(allTools), `{"kind":"post","clips":[{"video":"成片1"}],"tight":true,"clean":true,"flip":true}`)
	if p = in.Post(); p == nil || p.Tight || p.Clean || !p.Flip || !strings.Contains(out, "剪掉停顿、降噪现在还做不了") {
		t.Fatalf("%s", out)
	}
	// Backwards, what is said cannot be subtitled as heard.
	if out, _, fields := boundPost(t, testReel(moveTools), `{"kind":"post","clips":[{"video":"成片1"}],"reverse":true,"subtitles":{"auto":true}}`); fields != nil || !strings.Contains(out, "倒放后话是倒着的") {
		t.Fatal(out)
	}
}

// How a turn, the two ends and a joint are said.
func TestTurnsAndFadesAsTheyAreSaid(t *testing.T) {
	for raw, want := range map[any]int{90.0: 90, "90": 90, "90度": 90, "顺时针90°": 90, "逆时针 90 度": 270, "逆时针": 270, "向左转": 270, "右转": 90, 180.0: 180, "倒过来": 180,
		-90.0: 270, 270.0: 270, 360.0: 0, 45.0: 0, "歪一点": 0, "": 0} {
		if got := readTurn(raw); got != want {
			t.Errorf("%v: %d", raw, got)
		}
	}
	if readTurn(nil) != 0 || readTurn(true) != 0 {
		t.Error("no turn said")
	}
	for raw, want := range map[any]string{"in": "in", "片头": "in", "开头淡入": "in", "out": "out", "片尾淡出": "out", "both": "both", "首尾": "both", "片头和片尾": "both", true: "both", "": "", false: ""} {
		if got := readFades(raw); got != want {
			t.Errorf("%v: %q", raw, got)
		}
	}
	for said, want := range map[string]string{"fade": PostFade, "淡入淡出": PostFade, "黑场过渡": PostFade, "叠化": PostDissolve, "交叉淡化": PostDissolve, "dissolve": PostDissolve, "crossfade": PostDissolve,
		"滑动": PostSlide, "推入": PostSlide, "slide": PostSlide, "擦除": PostWipe, "wipe": PostWipe, "划像": PostWipe, "旋转": "", "": ""} {
		if got := readPost(map[string]any{"joint": said}).joint; got != want {
			t.Errorf("%q: %q", said, got)
		}
	}
}

// A finished 后期 changed in one move keeps the rest, and says what changes
// in the user's words; its moves are told back for the next change.
func TestAMoveOfAFinishedPostIsChanged(t *testing.T) {
	done := func() *Reel {
		r := doneReel(t, func(in *JobInput) {
			p := in.Mix.Post
			p.Reverse, p.Flip, p.Turn, p.Fades, p.Clean = true, true, 180, "in", true
			p.Subtitles.Lines = []PostLine{{Text: "那一夜", At: 1, To: 3}} // the user's own: as heard they could not be laid on a film played backwards
		})
		r.Tools = moveTools
		return r
	}
	out, in, fields := boundPost(t, done(), `{"kind":"post","base":"成片5","reverse":false,"turn":90,"music":{"volume":15}}`)
	p := in.Post()
	if p == nil || p.Reverse || p.Turn != 90 || !p.Flip || p.Fades != "in" || !p.Clean || in.Mix.MusicVolume != 0.15 || p.Narration != "那一夜" || p.Joint != PostFade {
		t.Fatalf("%s", out)
	}
	if steps := fmt.Sprint(fields["steps"]); steps != "[改配乐 不再倒放 改旋转 其余照旧]" {
		t.Error(steps)
	}
	for plan, want := range map[string]string{
		`{"kind":"post","base":"成片5","reverse":false}`:            "[不再倒放 其余照旧]",
		`{"kind":"post","base":"成片5","flip":false,"clean":false}`: "[不再镜像 不再降噪 其余照旧]",
		`{"kind":"post","base":"成片5","fades":"both"}`:             "[改淡入淡出 其余照旧]",
		`{"kind":"post","base":"成片5","fades":false,"turn":false}`: "[去掉旋转 去掉淡入淡出 其余照旧]",
		`{"kind":"post","base":"成片5","joint":"dissolve"}`:         "[改转场 其余照旧]",
		`{"kind":"post","base":"成片5","texts":[{"text":"最后一天"}]}`:  "[加画面文字 其余照旧]",
	} {
		if out, _, fields := boundPost(t, done(), plan); fmt.Sprint(fields["steps"]) != want {
			t.Errorf("%s: %v\n%s", plan, fields["steps"], out)
		}
	}
	// Told back as a plan writes them (for the Agent to change one of them).
	told := done().planOf(done().Videos[5].Edit.Input)
	if told["tight"] != nil || told["reverse"] != true || told["flip"] != true || told["turn"] != 180.0 || told["fades"] != "in" || told["clean"] != true {
		t.Fatal(told)
	}
	texts := doneReel(t, func(in *JobInput) {
		in.Mix.Post.Texts = []PostText{{Text: "限时5折", At: 1, To: 4, Position: "bottom"}}
	})
	texts.Tools = moveTools
	out, in, fields = boundPost(t, texts, `{"kind":"post","base":"成片5","texts":[{"text":"最后一天","at":1,"to":4}]}`)
	if p = in.Post(); p == nil || len(p.Texts) != 1 || p.Texts[0].Text != "最后一天" || fmt.Sprint(fields["steps"]) != "[改画面文字 其余照旧]" {
		t.Fatalf("%s", out)
	}
}

// 去停顿 on a finished 后期 and off it again, said as the user reads it.
func TestPausesAreCutAndKept(t *testing.T) {
	plain := func(tight bool) *Reel {
		r := doneReel(t, func(in *JobInput) { in.Mix.Post.Tight = tight })
		r.Tools = moveTools
		return r
	}
	if _, in, fields := boundPost(t, plain(false), `{"kind":"post","base":"成片5","tight":true}`); in.Post() == nil || !in.Post().Tight || fmt.Sprint(fields["steps"]) != "[剪掉停顿 其余照旧]" {
		t.Fatal(fields)
	}
	if _, in, fields := boundPost(t, plain(true), `{"kind":"post","base":"成片5","tight":false}`); in.Post() == nil || in.Post().Tight || fmt.Sprint(fields["steps"]) != "[保留停顿 其余照旧]" {
		t.Fatal(fields)
	}
	// A server that cannot listen for pauses keeps the ones a finished 后期 was made with, and adds none.
	old := plain(true)
	old.Tools = allTools
	if _, in, _ := boundPost(t, old, `{"kind":"post","base":"成片5","music":{"volume":15}}`); in.Post() == nil || !in.Post().Tight {
		t.Fatal("what it was made with stays")
	}
}

// The Agent is told of each move this server can make, and of no other.
func TestTheRulesNameTheMoves(t *testing.T) {
	all, few := moveTools.MoveRules("把视频倒放"), allTools.MoveRules("加个转场")
	for _, word := range []string{`tight：true`, `"dissolve" 叠化`, `reverse：true 倒放`, `flip：true 左右镜像`, `turn：90|180|270`, `fades："in"`, `texts：[{"text"`, `clean：true`, "数字人、对口型"} {
		if !strings.Contains(all, word) {
			t.Errorf("not told of %s", word)
		}
	}
	if strings.Contains(few, "tight：") || strings.Contains(few, `clean：`) || !strings.Contains(few, `reverse：true`) {
		t.Error("told of what cannot be done here")
	}
	// Only a message that asks for one brings them: every other plan is told what it always was.
	for q, told := range map[string]bool{"把停顿剪掉": true, "镜像一下": true, "旋转90度": true, "画面上加一行文字：限时5折": true, "片尾淡出": true, "降噪": true, "能做数字人吗": true,
		"加字幕": false, "配个音乐": false, "剪到10秒": false, "改成横屏": false, "接着拍下一段": false} {
		if (moveTools.MoveRules(q) != "") != told {
			t.Errorf("%q: told %v", q, !told)
		}
	}
	// A server that takes the hiss down for nothing says so there, not that the voices be kept alone.
	if base := moveTools.Rules(); strings.Contains(base, "降噪") || !strings.Contains(allTools.Rules(), `降噪、去杂音：voice 写 "vocal"`) || strings.Contains(base, "tight") {
		t.Error("the rules of every plan")
	}
	in := JobInput{Prompt: "把视频倒放", AgentTurn: &AgentTurn{Reel: &Reel{Told: true, Tools: moveTools}}}
	if rules := in.TurnRules(); !strings.Contains(rules, "【后期】") || !strings.Contains(rules, "reverse：true") {
		t.Error("a turn that asks for a move is told of them")
	}
	if in.Prompt = "加字幕"; strings.Contains(in.TurnRules(), "reverse：true") {
		t.Error("…and no other turn")
	}
	if guide := moveTools.Guide(); !strings.Contains(guide, "剪掉停顿") || !strings.Contains(guide, "倒放") || !strings.Contains(guide, "加画面文字") || !strings.Contains(guide, "降噪") ||
		strings.Contains(allTools.Guide(), "剪掉停顿") {
		t.Error(guide)
	}
}
