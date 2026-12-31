package provider

import (
	"strings"
	"unicode"
)

// The editor has its own 20-character preview. For automatically heard
// speech, prefer complete clauses and avoid a very short last flash.
const captionChars = 20

func captionCut(text []rune, auto bool) int {
	if len(text) <= captionChars {
		return len(text)
	}
	if !auto {
		for i := captionChars - 1; i >= captionChars/2; i-- {
			if strings.ContainsRune("，。！？、；,.!?; ", text[i]) {
				return i + 1
			}
		}
		return captionChars
	}
	// Look back far enough for a short first clause. "您好先生，…" often
	// leaves exactly one more line, with no other punctuation until the end.
	best, score := captionChars, -1000
	for n := 5; n <= captionChars; n++ {
		a, b := text[n-1], text[n]
		if strings.ContainsRune("，。！？、；：,.!?;:）》”」", b) || strings.ContainsRune("（《“「", a) {
			continue
		}
		points := n
		if left := len(text) - n; left < 5 {
			points -= 15 * (5 - left)
		}
		if strings.ContainsRune("。！？；!?;", a) {
			points += 70
		} else if strings.ContainsRune("，、,：:", a) || unicode.IsSpace(a) {
			points += 50
		} else if niceBoundary(text, n) {
			points += 20
		}
		if joinsWord(a, b) || insideTerm(text, n) {
			points -= 100
		}
		if points > score {
			best, score = n, points
		}
	}
	return best
}

func niceBoundary(text []rune, n int) bool {
	if strings.ContainsRune("了的吧呢啊呀嘛吗过", text[n-1]) {
		return true
	}
	tail := string(text[n:min(n+3, len(text))])
	for _, first := range []string{"但是", "不过", "因为", "所以", "如果", "还是", "就是", "都是", "现在", "然后", "我们", "你们", "他们", "而且", "才能", "才是", "不要", "不然", "其实", "已经", "也要"} {
		if strings.HasPrefix(tail, first) {
			return true
		}
	}
	return false
}

func joinsWord(a, b rune) bool {
	latin := func(c rune) bool {
		return unicode.Is(unicode.Latin, c) || unicode.IsDigit(c) || strings.ContainsRune("._-％%", c)
	}
	return latin(a) && latin(b) || unicode.IsDigit(a) && strings.ContainsRune("年月日时点分秒元万亿斤克米件个套次", b)
}

// Common terms that can straddle the fallback boundary without punctuation.
func insideTerm(text []rune, n int) bool {
	pair := string(text[n-1 : n+1])
	return strings.Contains(" 老板 定义 标准 经理 先生 女士 主任 老师 总监 同学 主角 会员 资产 公司 集团 物业 名下 品牌 产品 价格 质量 生活 工作 朋友 你们 我们 他们 大家 现在 今天 明天 昨天 这个 那个 一起 不要 不是 可以 为什么 怎么 什么 需要 解释 合作 终止 ", " "+pair+" ")
}
