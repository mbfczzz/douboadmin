package core

import (
	"encoding/json"
	"strings"
	"testing"
)

// A prompt that numbers more or fewer shots than its card has is told when
// each runs all the same: the card gets as many, and the length stays.
func TestEveryShotIsToldItsSeconds(t *testing.T) {
	const tea = "雪后的茶园。\n镜头1：女士坐在窗边倒茶，热气升起，墙上写着“春山”。\n镜头2：@图片4 里的茶叶近景。\n镜头3：她抬头笑着说：“这一口，才是春天。”镜头固定。\n【约束】不出现字幕。"
	for name, c := range map[string]struct {
		times []string
		want  []string
	}{
		"fewer than the card": {[]string{"0-3秒", "3-7秒", "7-13秒", "13-15秒"}, []string{"00—07秒", "07—13秒", "13—15秒"}},
		"more than the card":  {[]string{"0-5秒", "5-15秒"}, nil},
	} {
		plan := map[string]any{"kind": "video", "title": "茶", "duration": 15, "prompt": tea, "shots": shotsAt(c.times...), "light": "窗光"}
		reply := timedOf(timedReply(plan))
		got, fields := promptOf(t, reply)
		if strings.Count(got, "秒）：") != 3 || !strings.Contains(got, "镜头1（00—") || !strings.Contains(got, "—15秒）：她抬头") || !strings.HasSuffix(got, "\n【光线】窗光。") {
			t.Fatalf("%s:\n%s", name, got)
		}
		if want := WithoutShotTimes(strings.TrimSuffix(got, "\n【光线】窗光。")); want != tea {
			t.Errorf("%s: words were changed\n%s", name, want)
		}
		var card []struct{ Time, Scene, Line, Asset string }
		if json.Unmarshal(Data(fields["shots"]), &card) != nil || len(card) != 3 || card[1].Asset != "图片4" || card[0].Line != "" || card[2].Line != "这一口，才是春天。" || !strings.HasPrefix(card[0].Scene, "女士坐在窗边倒茶") {
			t.Errorf("%s: %+v", name, card)
		}
		if again := timedOf(reply); again != reply {
			t.Errorf("%s, told twice:\n%s", name, again)
		}
		if back, _ := promptOf(t, WithoutTimes(reply)); back != tea {
			t.Errorf("%s, taken off:\n%s", name, back)
		}
	}
	// A shot of no time, or two that overlap, are given theirs.
	for _, times := range [][]string{{"0-5秒", "5-15秒", "15-15秒"}, {"0-8秒", "8-15秒", "12-15秒"}} {
		reply := timedOf(timedReply(map[string]any{"kind": "video", "duration": 15, "prompt": tea, "shots": shotsAt(times...)}))
		if got, _ := promptOf(t, reply); strings.Count(got, "秒）：") != 3 || !strings.Contains(got, "—15秒）：她抬头") || timedOf(reply) != reply {
			t.Errorf("%v:\n%s", times, got)
		}
	}
	// A line that only the card has is sent along by the app, called by its
	// seconds; made at another length, it goes with its shot.
	const two = "海边。\n镜头1：她走近，海风吹起裙摆。\n镜头2：她停在栏杆边回头笑。"
	shots := []map[string]string{{"time": "0-4秒", "scene": "走近"}, {"time": "4-10秒", "scene": "回头", "line": "你来啦"}}
	got, _ := promptOf(t, timedOf(timedReply(map[string]any{"kind": "video", "duration": 10, "prompt": two, "shots": shots, "light": "逆光"})))
	if !strings.Contains(got, "镜头2（04—10秒）：") || !strings.HasSuffix(got, "\n【光线】逆光。") {
		t.Errorf("a line of the card's own:\n%s", got)
	}
	in := JobInput{Kind: "video", SessionID: "s", Duration: 5, Prompt: got + "\n分镜：\n4-10秒：台词：“你来啦，等了4-10秒”"}
	if FitTimes(&in); !strings.Contains(in.Prompt, "镜头2（02—05秒）：") || !strings.HasSuffix(in.Prompt, "\n分镜：\n2-5秒：台词：“你来啦，等了4-10秒”") {
		t.Errorf("sent along, at another length:\n%s", in.Prompt)
	}
	// Eight shots over a card of seven, as models write it.
	long := "茶。"
	for _, n := range []string{"1", "2", "3", "4", "5", "6", "7", "8"} {
		long += "\n镜头" + n + "：她在茶园里走过，镜头缓缓跟随。"
	}
	got, _ = promptOf(t, timedOf(timedReply(map[string]any{"kind": "video", "duration": 30, "prompt": long, "shots": shotsAt("0-6秒", "6-13秒", "13-17秒", "17-21秒", "21-24秒", "24-27秒", "27-30秒")})))
	if strings.Count(got, "秒）：") != 8 || !strings.Contains(got, "镜头8（26—30秒）") {
		t.Error(got)
	}
}
