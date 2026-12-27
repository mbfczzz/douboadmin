package core

import (
	"testing"
)

const walk = "傍晚的海边木栈道，女主从远处走近，海风吹起裙摆，她停在栏杆边回头笑。"

// The seconds of a shot list that the prompt has itself (a user pasted a
// script told by them, a model wrote it so) are the prompt's: the card's
// short words take the place of none of it, whatever the card has.
func TestThePromptsOwnSecondsStay(t *testing.T) {
	const own = "生成视频：10秒，横屏旅行短片。\n【时间轴】\n00—05秒｜全局01:30—01:35｜仰拍石雕｜后期对应：第一句\n05—10秒｜全局01:35—01:40｜她抬头仰望｜后期对应：第二句"
	pairs := own + "\n画面内无字幕。"
	numbered := "海边。\n镜头1（00—03秒）：她走近。\n镜头2（03—08秒）：她回头。\n镜头3（08—10秒）：海面。"
	many := []map[string]string{}
	for range 13 {
		many = append(many, map[string]string{"time": "0-1秒", "scene": "走"})
	}
	for name, plan := range map[string]map[string]any{
		"a card in other words":      {"prompt": own, "shots": shotsAt("0-5秒", "5-10秒")},
		"a card of one shot":         {"prompt": own, "shots": shotsAt("0-10秒")},
		"a card of three":            {"prompt": own, "shots": shotsAt("0-3秒", "3-6秒", "6-10秒")},
		"a card of too many":         {"prompt": own, "shots": many},
		"no card":                    {"prompt": own},
		"words behind the list":      {"prompt": pairs, "shots": shotsAt("0-5秒", "5-10秒")},
		"numbers, a card of two":     {"prompt": numbered, "shots": shotsAt("0-5秒", "5-10秒")},
		"numbers, a card of no time": {"prompt": numbered, "shots": shotsAt("开头", "中间", "结尾")},
	} {
		plan["kind"], plan["light"] = "video", "逆光"
		want, reply := plan["prompt"].(string), timedReply(plan)
		if got, _ := promptOf(t, timedOf(reply)); got != want+"\n【光线】逆光。" {
			t.Errorf("%s, told:\n%s", name, got)
		}
		if got, _ := promptOf(t, WithoutTimes(timedOf(reply))); got != want {
			t.Errorf("%s, taken off:\n%s", name, got)
		}
	}
	// One that was pasted back is told by the card's seconds again, in the
	// card's own words and behind each number.
	for name, c := range map[string][2]string{
		"a list":  {walk + "\n【时间轴】\n00—03秒｜干粮落碗\n03—08秒｜猫耳转动\n", walk + "\n【时间轴】\n00—02秒｜干粮落碗\n02—08秒｜猫耳转动"},
		"numbers": {"海边。\n镜头1（00—03秒）：她走近。\n镜头2（03—08秒）：她回头。", "海边。\n镜头1（00—02秒）：她走近。\n镜头2（02—08秒）：她回头。"},
	} {
		if got, _ := promptOf(t, timedOf(timedReply(map[string]any{"kind": "video", "prompt": c[0], "shots": shotsAt("0-2秒", "2-8秒")}))); got != c[1] {
			t.Errorf("%s pasted back:\n%s", name, got)
		}
	}
}

// A film is told the seconds of its shots whatever model makes it, ending
// where it does: made at another length, each shot has its share of that.
func TestAFilmIsToldTheSecondsItHas(t *testing.T) {
	const rows = "\n【光线】逆光。\n【运镜】镜头1跟拍，镜头2固定。"
	at := func(a, b, c string) string {
		return "海边。\n镜头1（" + a + "—" + b + "秒）：她走近，牌上写着“09—10秒”。\n镜头2（" + b + "—" + c + "秒）：她回头笑。" + rows
	}
	list := func(a, b, c string) string {
		return walk + "\n【时间轴】\n" + a + "—" + b + "秒｜走近\n" + b + "—" + c + "秒｜回头" + rows
	}
	made := func(prompt string, seconds int) string {
		in := JobInput{Kind: "video", SessionID: "s", Prompt: prompt, Duration: seconds}
		FitTimes(&in)
		again := in
		if FitTimes(&again); again.Prompt != in.Prompt {
			t.Errorf("fitted twice:\n%s", again.Prompt)
		}
		return in.Prompt
	}
	for _, form := range []func(a, b, c string) string{at, list} {
		for seconds, want := range map[int]string{10: form("00", "04", "10"), 0: form("00", "04", "10"), 5: form("00", "02", "05"), 15: form("00", "06", "15"), 2: form("00", "01", "02"), 1: form("00", "00.5", "01")} {
			if got := made(form("00", "04", "10"), seconds); got != want {
				t.Errorf("%d seconds:\n%s", seconds, got)
			}
		}
	}
	const half = "镜头1（00—02.5秒）：走近。\n镜头2（02.5—03秒）：停下。\n镜头3（03—09.5秒）：回头。"
	if got := made(half, 10); got != half {
		t.Errorf("half a second:\n%s", got)
	}
	if got := made(half, 5); got != "镜头1（00—01秒）：走近。\n镜头2（01—02秒）：停下。\n镜头3（02—05秒）：回头。" {
		t.Errorf("a short shot is still one:\n%s", got)
	}
	// Seconds in a form of the user's own are the user's; so is everything
	// that no plan of the Agent's was made into.
	for _, own := range []string{
		"旅行短片。\n00—05秒｜全局01:30—01:35｜仰拍雕塑\n仰拍石雕，缓慢摇镜。\n\n05—10秒｜全局01:35—01:40｜她仰望\n她抬头仰望。",
		"镜头1（0-5秒）：石雕。\n镜头2（5-10秒）：她抬头。", "0-5秒：石雕。5-10秒：她抬头。", "[0-5秒] 石雕\n[5-10秒] 她抬头", walk, "",
	} {
		if got := made(own, 5); got != own {
			t.Errorf("the user's own:\n%s", got)
		}
	}
	told := at("00", "04", "10")
	for name, in := range map[string]JobInput{"no project": {Kind: "video", Prompt: told, Duration: 5}, "a picture": {Kind: "image", SessionID: "s", Prompt: told, Duration: 5}} {
		if FitTimes(&in); in.Prompt != told {
			t.Errorf("%s:\n%s", name, in.Prompt)
		}
	}
}

// Made at the length planned or at another, the project remembers the work
// by the prompt as the model wrote it, and goes on from that.
func TestAFilmOfAnotherLengthIsRememberedTheSame(t *testing.T) {
	for name, prompt := range map[string]string{"numbers": catFilm, "a list": walk} {
		plan := map[string]any{"kind": "video", "title": "短片", "duration": 15, "prompt": prompt, "shots": shotsAt("0-2秒", "2-5秒", "5-15秒"), "light": "窗光"}
		chat := Job{ID: "chat", Status: "succeeded", Input: JobInput{Kind: "chat", Purpose: "agent", SessionID: "s", Prompt: "用图片1拍一条短片"}, Result: timedOf(timedReply(plan))}
		told, _ := promptOf(t, chat.Result)
		for _, seconds := range []int{15, 10, 30} {
			in := JobInput{Kind: "video", SessionID: "s", Prompt: told, Duration: seconds, Assets: []string{"cat"}}
			FitTimes(&in)
			var memory AgentMemory
			memory.Observe(chat, map[string]string{"cat": "图片1"})
			memory.Observe(Job{ID: "made", Status: "succeeded", Input: in}, map[string]string{"cat": "图片1"})
			if memory.Confirmed.Prompt != prompt {
				t.Errorf("%s, %d seconds, is remembered as\n%s", name, seconds, memory.Confirmed.Prompt)
			}
		}
	}
}
