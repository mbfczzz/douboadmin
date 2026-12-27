package core

import (
	"slices"
	"strings"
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

// A film is told seconds only where they hold: made as long as they say, by
// a model that goes by them. Else they come out, and no shot with them.
func TestAFilmIsToldTheSecondsThatHold(t *testing.T) {
	const two = "海边。\n镜头1：她从远处走近，裙摆被风带起。\n镜头2：她停在栏杆边，回头笑。"
	const rows = "\n【光线】逆光。\n【运镜】镜头1跟拍，镜头2固定。"
	told := strings.NewReplacer("镜头1：", "镜头1（00—04秒）：", "镜头2：", "镜头2（04—10秒）：").Replace(two) + rows
	listed, numbered := walk+"\n【时间轴】\n00—04秒｜她走近\n04—10秒｜她回头笑\n【光线】逆光。", walk+"\n【分镜】\n镜头1：她走近\n镜头2：她回头笑\n【光线】逆光。"
	reads := []Model{{Name: "HappyWan 特价1", Key: "happywan"}, {Name: "Sd 2.5 特价1", Key: "relay-a"}, {Name: "Sd 2.5 flash 特价1", Key: "seedance-2.5-flash"},
		{Name: "视频模型", Key: "arkvideo:doubao-seedance-2-5-260628"}, {Name: "Seedance 2.5 官方", Key: "seedance-2.0-S10"}, {Name: "可灵 2.0", Key: "kling-2.0"}, {}}
	not := []Model{{Name: "Sd 2.0 fast 特价2", Key: "relay-b"}, {Name: "特价视频", Key: "seedance-2.0-S10"}, {Name: "SD 2.0 mini", Key: "x"},
		{Name: "视频模型", Key: "arkvideo:doubao-seedance-2-0-260128"}, {Name: "视频模型", Key: "arkvideo:doubao-seedance-2-0-fast-260128"}, {Name: "视频模型", Key: "arkvideo:doubao-seedance-2-0-mini-260615"}}
	made := func(m Model, prompt string, seconds int) string {
		in := JobInput{Kind: "video", SessionID: "s", Prompt: prompt, Duration: seconds}
		FitTimes(&in, m)
		again := in
		if FitTimes(&again, m); again.Prompt != in.Prompt {
			t.Errorf("%s, fitted twice:\n%s", m.Name, again.Prompt)
		}
		return in.Prompt
	}
	for _, m := range append(slices.Clone(reads), not...) {
		reader := slices.IndexFunc(reads, func(r Model) bool { return r.Name == m.Name && r.Key == m.Key }) >= 0
		for _, c := range []struct{ told, bare string }{{told, two + rows}, {listed, numbered}} {
			for seconds, whole := range map[int]bool{10: true, 0: true, 5: false, 15: false} {
				want := c.bare
				if reader && whole {
					want = c.told
				}
				if got := made(m, c.told, seconds); got != want {
					t.Errorf("%s %s, %d seconds:\n%s", m.Name, m.Key, seconds, got)
				}
			}
			if got := made(m, c.bare, 10); got != c.bare {
				t.Errorf("%s, no seconds told:\n%s", m.Name, got)
			}
		}
		// Seconds in a form of the user's own are the user's, with any model;
		// so is everything that no plan of the Agent's was made into.
		for _, own := range []string{
			"旅行短片。\n00—05秒｜全局01:30—01:35｜仰拍雕塑\n仰拍石雕，缓慢摇镜。\n\n05—10秒｜全局01:35—01:40｜她仰望\n她抬头仰望。",
			"旅行短片。\n【时间轴】\n00—05秒｜仰拍雕塑\n仰拍石雕，缓慢摇镜。\n05—10秒｜她仰望\n她抬头仰望。",
			"镜头1（0-5秒）：石雕。\n镜头2（5-10秒）：她抬头。", "0-5秒：石雕。5-10秒：她抬头。", "[0-5秒] 石雕\n[5-10秒] 她抬头",
		} {
			for _, seconds := range []int{10, 5} {
				if got := made(m, own, seconds); got != own {
					t.Errorf("%s, the user's own:\n%s", m.Name, got)
				}
			}
		}
		for name, in := range map[string]JobInput{"no project": {Kind: "video", Prompt: told, Duration: 5}, "a picture": {Kind: "image", SessionID: "s", Prompt: told}} {
			if FitTimes(&in, m); in.Prompt != told {
				t.Errorf("%s, %s:\n%s", m.Name, name, in.Prompt)
			}
		}
	}
	// A list that somebody wrote in the same form loses its seconds alone.
	const own = walk + "\n【时间轴】\n00—05秒｜全局01:30—01:35｜仰拍石雕\n05—10秒｜全局01:35—01:40｜她仰望"
	if got := made(not[0], own, 10); got != walk+"\n【分镜】\n镜头1：全局01:30—01:35｜仰拍石雕\n镜头2：全局01:35—01:40｜她仰望" {
		t.Errorf("a list of the user's:\n%s", got)
	}
}

// Made with the seconds or without them, the project remembers the work by
// the prompt as the model wrote it, and goes on from that.
func TestAFilmMadeWithoutSecondsIsRememberedTheSame(t *testing.T) {
	for name, prompt := range map[string]string{"numbers": catFilm, "a list": walk, "seconds of its own": walk + "\n【时间轴】\n00—02秒｜远处的人影\n02—05秒｜裙摆被风吹起\n05—15秒｜她扶着栏杆回头"} {
		plan := map[string]any{"kind": "video", "title": "短片", "duration": 15, "prompt": prompt, "shots": shotsAt("0-2秒", "2-5秒", "5-15秒"), "light": "窗光", "join": "停在碗上"}
		chat := Job{ID: "chat", Status: "succeeded", Input: JobInput{Kind: "chat", Purpose: "agent", SessionID: "s", Prompt: "用图片1拍一条短片"}, Result: timedOf(timedReply(plan))}
		told, _ := promptOf(t, chat.Result)
		for _, m := range []Model{{Name: "HappyWan"}, {Name: "Sd 2.0 fast"}} {
			in := JobInput{Kind: "video", SessionID: "s", Prompt: told, Duration: 15, Assets: []string{"cat"}}
			FitTimes(&in, m)
			var memory AgentMemory
			memory.Observe(chat, map[string]string{"cat": "图片1"})
			memory.Observe(Job{ID: "made", Status: "succeeded", Input: in}, map[string]string{"cat": "图片1"})
			want := prompt
			if name == "seconds of its own" && m.Name != "HappyWan" {
				want = walk + "\n【分镜】\n镜头1：远处的人影\n镜头2：裙摆被风吹起\n镜头3：她扶着栏杆回头" // as it was made
			}
			if memory.Confirmed.Prompt != want {
				t.Errorf("%s, made by %s, is remembered as\n%s", name, m.Name, memory.Confirmed.Prompt)
			}
		}
	}
}
