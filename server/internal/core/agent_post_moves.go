package core

import (
	"strings"
)

// How a plan says the moves of post_moves.go: "tight":true, "reverse":true,
// "flip":true, "turn":90, "fades":"片头", "clean":true,
// "texts":[{"text":"限时5折","at":3,"to":6,"position":"上方","size":"大"}],
// and a joint by its name or as people say it (叠化, 滑动, 擦除).

type postMoves struct {
	tight, reverse, flip, clean bool
	turn                        int
	fades                       string
	texts                       []PostText
}

// jointWords: each row a joint's name, then how it is said. 淡 alone is the
// fade through black there always was; 交叉淡化 is one clip melting into the next.
var jointWords = [][]string{{PostDissolve, "叠", "溶", "交叉", "cross"}, {PostSlide, "滑", "推", "push"}, {PostWipe, "擦", "划", "扫"}, {PostFade, "淡", "黑场", "fade"}}

func (p *postAsked) readMoves(v map[string]any) {
	p.joint = wordFor(v["joint"], jointWords)
	p.tight, p.reverse, p.flip, p.clean = readYes(v["tight"]), readYes(v["reverse"]), readYes(v["flip"]), readYes(v["clean"])
	p.turn, p.fades = readTurn(v["turn"]), readFades(v["fades"])
	list, _ := v["texts"].([]any)
	if one, ok := v["texts"].(map[string]any); ok {
		list = []any{one}
	}
	for _, raw := range list {
		t, _ := raw.(map[string]any)
		if text, ok := raw.(string); ok { // only the words: shown as the film begins
			t = map[string]any{"text": text}
		}
		at := readSeconds(firstOf(t["at"], t["from"]))
		text := PostText{Text: strings.Join(strings.Fields(readText(t["text"], 60)), " "), At: at, To: readSeconds(t["to"]),
			Position: wordFor(t["position"], postWords.place), Size: wordFor(t["size"], postWords.size)}
		if text.To <= text.At { // no end said: three seconds of it
			text.To = text.At + 3
		}
		if text.Size == "normal" {
			text.Size = ""
		}
		if text.Text != "" && len(p.texts) < MaxPostTexts+1 {
			p.texts = append(p.texts, text)
		}
	}
}

func firstOf(values ...any) any {
	for _, v := range values {
		if v != nil {
			return v
		}
	}
	return nil
}

var turnWords = strings.NewReplacer("度", "", "°", "", "顺时针", "", "逆时针", "", "向右", "", "向左", "", "旋转", "", "右转", "", "左转", "", "转", "")

// readTurn reads 90, "90度", 顺时针, 逆时针 90 (270), -90 and 倒过来 (180); 0 for
// anything else.
func readTurn(raw any) int {
	text, _ := raw.(string)
	left := containsAny(text, "逆时针", "向左", "左转")
	turn := int(readSeconds(turnWords.Replace(text)))
	if n, ok := raw.(float64); ok {
		turn = int(n)
	}
	switch {
	case turn == 0 && containsAny(text, "倒过来", "颠倒"):
		turn = 180
	case turn == 0 && left:
		turn = 270
	case turn == 0 && containsAny(text, "顺时针", "向右", "右转"):
		turn = 90
	case left:
		turn = -turn
	}
	if turn = (turn%360 + 360) % 360; turn%90 != 0 {
		return 0
	}
	return turn
}

// readFades reads in, out, both, true and 片头, 片尾, 首尾.
func readFades(raw any) string {
	text, _ := raw.(string)
	text = strings.ToLower(text)
	in, out := containsAny(text, "in", "入", "片头", "开头", "开始"), containsAny(text, "out", "出", "片尾", "结尾", "结束")
	switch {
	case raw == true || containsAny(text, "both", "两头", "首尾", "头尾", "都") || in && out:
		return "both"
	case in:
		return "in"
	case out:
		return "out"
	}
	return ""
}

// said tells them back as a plan writes them.
func (p PostEdit) movesSaid(plan map[string]any) {
	put := func(yes bool, key string, value any) {
		if yes {
			plan[key] = value
		}
	}
	put(p.Tight, "tight", true)
	put(p.Reverse, "reverse", true)
	put(p.Flip, "flip", true)
	put(p.Turn != 0, "turn", p.Turn)
	put(p.Fades != "", "fades", p.Fades)
	put(p.Clean, "clean", true)
	put(len(p.Texts) > 0, "texts", p.Texts)
}
