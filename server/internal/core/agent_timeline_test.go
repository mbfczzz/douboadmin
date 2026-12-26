package core

import (
	"encoding/json"
	"strings"
	"testing"
)

func timed(prompt string, times ...string) facePlan {
	var p facePlan
	shots := []map[string]string{}
	for _, at := range times {
		shots = append(shots, map[string]string{"time": at, "scene": "她走进咖啡店"})
	}
	_ = json.Unmarshal(Data(map[string]any{"prompt": prompt, "shots": shots}), &p)
	return p
}

func TestATimelineIsFittedToALength(t *testing.T) {
	for _, tc := range []struct {
		seconds int
		times   []string
		want    string
	}{
		{15, []string{"0-4秒", "4-10秒"}, "0-6秒 6-15秒"},
		{8, []string{"0-5秒", "5-15秒"}, "0-3秒 3-8秒"},
		{8, []string{"0-3秒", "3-6秒", "6-10秒", "10-15秒"}, "0-2秒 2-3秒 3-5秒 5-8秒"},
		{15, []string{"0–3s", "4 – 7 s", "8～10秒"}, "0–5s 6 – 11 s 12～15秒"}, // counted by whole seconds
		{4, []string{"0-1秒", "1-2秒", "2-3秒", "3-4秒", "4-5秒", "5-6秒"}, "0-0.7秒 0.7-1.3秒 1.3-2秒 2-2.7秒 2.7-3.3秒 3.3-4秒"},
		{10, []string{"0-2.5秒", "2.5秒到5秒"}, "0-5秒 5秒到10秒"},
	} {
		p := timed("镜头缓缓推近", tc.times...)
		line := timelineOf(p)
		if !line.fit(tc.seconds) {
			t.Fatal(tc.times)
		}
		got := []string{}
		for _, shot := range p.Shots {
			got = append(got, line.within(shot.Time))
		}
		if strings.Join(got, " ") != tc.want {
			t.Errorf("%d: %v, want %s", tc.seconds, got, tc.want)
		}
	}
	p := timed("0-4秒，她停顿1-2秒，说：“等我3-5秒。”4-10秒，镜头约2-3秒推近。")
	line := timelineOf(p)
	if got := line.within(p.Prompt); !line.fit(5) || got != p.Prompt {
		t.Fatal(got)
	}
	if got, want := line.within(p.Prompt), "0-2秒，她停顿1-2秒，说：“等我3-5秒。”2-5秒，镜头约2-3秒推近。"; got != want {
		t.Fatal(got)
	}
	for _, p := range []facePlan{timed("她走进咖啡店"), timed("", "0-4秒"), timed("", "3-5秒", "5-8秒"), timed("每个镜头停顿1-2秒，持续2-3秒")} {
		if line := timelineOf(p); line.fit(8) {
			t.Error("no timeline to move:", p.Prompt, p.Shots)
		}
	}
}

func planOf(t *testing.T, reply string) (p facePlan, seconds int, fields map[string]any) {
	t.Helper()
	fields = planFields(t, reply)
	if err := json.Unmarshal(Data(fields), &p); err != nil {
		t.Fatal(err)
	}
	s, _ := fields["duration"].(float64)
	return p, int(s), fields
}

// A follow-up keeps the length that was set: the plan is fitted, not refused.
func TestAPlanKeepsTheLengthThatWasSet(t *testing.T) {
	m := draftMemory()
	reply := revisedMemoryPlan(m, "时长改为8秒", `{"kind":"video","prompt":"推门。0-5秒推门，5-15秒坐下。","shots":[{"time":"0-5秒","scene":"推门","line":"等我5-8秒","onCamera":true},{"time":"5-15秒","scene":"坐下"}]}`)
	p, seconds, fields := planOf(t, reply)
	if seconds != 8 || memoryTimeline(p) != 8 || p.Shots[0].Time != "0-3秒" || p.Shots[1].Time != "3-8秒" || p.Shots[0].Line != "等我5-8秒" || !strings.Contains(p.Prompt, "0-3秒推门，3-8秒坐下") {
		t.Fatal(reply)
	}
	if shot := fields["shots"].([]any)[0].(map[string]any); shot["onCamera"] != true {
		t.Fatal(shot)
	}
	// Nothing more said of it: the length they named stays, one they never did
	// does not.
	const shorter = `{"kind":"video","duration":10,"prompt":"人物参考@图片12。配乐用@音频3。参考@视频2的运镜，推门。","shots":[{"time":"0-4秒"},{"time":"4-10秒"}]}`
	for named, want := range map[bool]int{true: 15, false: 10} {
		m.Timed = named
		if p, seconds, _ := planOf(t, revisedMemoryPlan(m, "台词改短一点", shorter)); seconds != want || memoryTimeline(p) != want {
			t.Fatal(named, p, seconds)
		}
	}
}
