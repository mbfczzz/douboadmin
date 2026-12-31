package core

import (
	"strings"
	"testing"
)

func candyPlan(lines ...string) string {
	prompt, shots := "一张木桌。", []map[string]any{}
	for i, line := range lines {
		n := trimNumber(float64(i + 1))
		prompt += "\n镜头" + n + "：手拿起一颗糖。旁白：“" + line + "”"
		shots = append(shots, map[string]any{"time": trimNumber(float64(i*4)) + "-" + trimNumber(float64(i*4+4)) + "秒", "scene": "桌面", "line": line})
	}
	return "好的，只改 0-4 秒的口播为「" + strings.TrimRight(lines[0], "。！") + "」。\n```plan\n" + string(Data(map[string]any{"kind": "video", "duration": 4 * len(lines), "prompt": prompt, "shots": shots})) + "\n```"
}

// A line typed for a shot is said as it was typed: in the prompt, on its row, and beside
// the card.
func TestALineTypedForAShotIsNotPolished(t *testing.T) {
	const other = "嚼着不粘牙，一颗一颗刚刚好。"
	for _, x := range []struct{ message, said, want string }{
		{"0-4秒请给我改为外婆的味道，一口下去满满的都是童年。", "外婆的味道，一口下去满是童年。", "外婆的味道，一口下去满满的都是童年。"},
		{"0~4秒，请给我改为，外婆的味道，一口下去满满的都是童年", "外婆的味道，一口下去都是童年！", "外婆的味道，一口下去满满的都是童年！"},
		{"0-4秒台词改为外婆的味道，一口下去满满的都是童年，其他不变", "外婆的味道，一口下去满是童年。", "外婆的味道，一口下去满满的都是童年。"},
		{"0-4秒镜头的口播改成外婆的味道，一口下去满满的都是童年", "外婆的味道，一口下去满是童年。", "外婆的味道，一口下去满满的都是童年。"},
		{"第一句换成这颗糖我从小吃到大真的吃不腻", "这颗糖我从小吃到大，真吃不腻。", "这颗糖我从小吃到大真的吃不腻。"},
		{"开头改成这颗糖我从小吃到大真的吃不腻\n背景换成厨房", "这颗糖，从小吃到大，真的吃不腻。", "这颗糖我从小吃到大真的吃不腻。"},
	} {
		got := AsTyped(candyPlan(x.said, other), x.message)
		if want := candyPlan(x.want, other); got != want {
			t.Errorf("%s:\n%s\nwant\n%s", x.message, got, want)
		}
	}
}

// What was typed wrong may be written right, and nothing else is touched.
func TestWhatIsNoTypedLineStays(t *testing.T) {
	const line = "外婆的味道，一口下去满是童年。"
	for _, message := range []string{
		"0-4秒改为外婆的味到，一口下去满是童年",   // a letter put right
		"0-4秒改为外婆的味道，一口下去满是童年。",  // so it is
		"把外婆的味道，一口下去满满的都是童年改短一点", // no word of what it becomes
		"0-4秒改成类似外婆的味道一口下去满满童年的感觉",
		"0-4秒改成外婆的味道，润色一下，一口下去满满的都是童年",
		"0-4秒改成一个讲外婆的味道和童年的文案",
		"0-4秒画面改成外婆端着一碗糖走进厨房", "0-4秒特写改成外婆的味道，一口下去满满的都是童年", "把字幕改成外婆的味道，一口下去满满的都是童年",
		"杯子换成红色的", "背景改成外婆家的老厨房，满是童年的旧物件", "改成竖屏", "改成30秒", "好的", "",
	} {
		if got := AsTyped(candyPlan(line, "解馋的时候来一颗。"), message); got != candyPlan(line, "解馋的时候来一颗。") {
			t.Errorf("%s:\n%s", message, got)
		}
	}
	if got := AsTyped("好的，外婆的味道，一口下去满是童年。", "改为外婆的味道，一口下去满满的都是童年"); got != "好的，外婆的味道，一口下去满是童年。" { // no plan
		t.Error(got)
	}
	if typed := "0-4秒改为外婆的味到，一口下去满是童年，一字不要改我的台词"; !strings.Contains(AsTyped(candyPlan(line), typed), "旁白：“外婆的味到，一口下去满是童年。”") {
		t.Error("to the letter, as asked")
	}
}
