package core

import (
	"fmt"
	"strings"
	"testing"
)

// The mini-program reads a plan in ways of its own (utils/agent-plan.ts): a
// prompt shorter than its shots is a summary to it, which it sends with the
// shots; the seconds that it finds are the film's length; and of a prompt
// with seconds it sends along the shots whose seconds are not in it. What is
// added to a prompt leaves all three as they were.
func TestTheAppReadsAToldPlanAsItDid(t *testing.T) {
	rows := func(plan map[string]any) map[string]any {
		plan["kind"], plan["light"], plan["camera"] = "video", "逆光", "镜头1固定，镜头2推近"
		return plan
	}
	shots := func(scene string, times ...string) []map[string]string {
		out := []map[string]string{}
		for _, time := range times {
			out = append(out, map[string]string{"time": time, "scene": scene})
		}
		return out
	}
	// A summary of its shots: the app sends them along, so nothing is added.
	const long = "她从木栈道的远处走过来，海风带起裙摆，脚步不紧不慢"
	for name, prompt := range map[string]string{"numbered": "镜头1：走近。\n镜头2：回头笑。", "a paragraph": "海边，她走近后回头笑。", "by two characters": "镜头1：" + long + "。\n镜头2：" + long + "。"} {
		reply := timedReply(rows(map[string]any{"prompt": prompt, "shots": shots(long+"，停在栏杆边", "0-4秒", "4-10秒")}))
		if got := timedOf(reply); got != reply {
			t.Errorf("a summary, %s:\n%s", name, got)
		}
	}
	// As long as its shots: told.
	whole := "镜头1：" + long + "，停在栏杆边。\n镜头2：" + long + "，回头笑了。"
	if got, _ := promptOf(t, timedOf(timedReply(rows(map[string]any{"prompt": whole, "shots": shots(long+"，停在栏杆边", "0-4秒", "4-10秒")})))); !strings.Contains(got, "镜头1（00—04秒）：") || !strings.HasSuffix(got, "\n【光线】逆光。\n【运镜】镜头1固定，镜头2推近。") {
		t.Errorf("as long as its shots:\n%s", got)
	}
	// Seconds are told only where the app reads the same from the card alone:
	// of two shots or more, no more than it takes, each with what happens in
	// it and a time that it reads whole. The rows are told all the same.
	two := "镜头1：她从远处走近，裙摆被风带起。\n镜头2：她停在栏杆边，回头笑。"
	many, times := "", []string{}
	for i := range 13 {
		many += fmt.Sprintf("镜头%d：她往前走了一步，海风吹过。\n", i+1)
		times = append(times, fmt.Sprintf("%d-%d秒", i, i+1))
	}
	for name, plan := range map[string]map[string]any{
		"one shot":                  {"prompt": "镜头1：她从远处走近，停在栏杆边回头笑。", "shots": shots("走近", "0-8秒")},
		"more shots than it takes":  {"prompt": strings.TrimSpace(many), "shots": shots("走", times...)},
		"a shot that tells nothing": {"prompt": two, "shots": []map[string]string{{"time": "0-4秒", "scene": "走近"}, {"time": "4-10秒", "scene": " "}}},
		"a shot of no time":         {"prompt": two, "shots": shots("走近", "0-10秒", "10-10秒")},
		"the length of a video":     {"prompt": strings.Replace(two, "她停", "广告牌下她停", 1), "shots": shots("走近", "0-4秒", "4-9.5秒")}, // the create page reads "5秒）：广告"
		"a time it reads in part":   {"prompt": two, "shots": []map[string]string{{"time": "0-4秒", "scene": "走近"}, {"time": "开场画面结束之后的第4-10秒", "scene": "回头"}}},
	} {
		got, _ := promptOf(t, timedOf(timedReply(rows(plan))))
		if want, _ := plan["prompt"].(string); got != want+"\n【光线】逆光。\n【运镜】镜头1固定，镜头2推近。" {
			t.Errorf("%s:\n%s", name, got)
		}
	}
	// A row may tell seconds within those of the shots, where these stand in
	// the prompt; else they would be another timeline to the app.
	told := strings.NewReplacer("镜头1：", "镜头1（00—04秒）：", "镜头2：", "镜头2（04—10秒）：").Replace(two)
	for camera, want := range map[string]string{
		"0-4秒远景跟拍；4-10秒中近景固定": told + "\n【光线】逆光。\n【运镜】0-4秒远景跟拍；4-10秒中近景固定。",
		"前2到3秒快速推近":           told + "\n【光线】逆光。\n【运镜】前2到3秒快速推近。",
		"0-12秒一直手持":           told + "\n【光线】逆光。", // beyond the film's end
	} {
		plan := rows(map[string]any{"prompt": two, "shots": shots("走近", "0-4秒", "4-10秒")})
		plan["camera"] = camera
		if got, _ := promptOf(t, timedOf(timedReply(plan))); got != want {
			t.Errorf("a row that tells %s:\n%s", camera, got)
		}
		// The shots' seconds are not in the prompt (it numbers three): no row tells any.
		plan["prompt"] = two + "\n镜头3：海面。"
		if got, _ := promptOf(t, timedOf(timedReply(plan))); got != two+"\n镜头3：海面。\n【光线】逆光。" {
			t.Errorf("a row that tells %s beside no seconds:\n%s", camera, got)
		}
	}
	// Half a second is told as the card has it.
	halves := rows(map[string]any{"prompt": two, "shots": shots("走近", "0-4.5秒", "4.5-9.5秒")})
	if got, _ := promptOf(t, timedOf(timedReply(halves))); got != strings.NewReplacer("镜头1：", "镜头1（00—04.5秒）：", "镜头2：", "镜头2（04.5—09.5秒）：").Replace(two)+"\n【光线】逆光。\n【运镜】镜头1固定，镜头2推近。" {
		t.Errorf("half a second:\n%s", got)
	} else if back, _ := promptOf(t, WithoutTimes(timedOf(timedReply(halves)))); back != two || WithoutShotTimes(got) != two+"\n【光线】逆光。\n【运镜】镜头1固定，镜头2推近。" {
		t.Errorf("half a second, taken off:\n%s", back)
	}
	// Shots that begin after the film does: a row from its first second would
	// make a timeline of what was none.
	late := rows(map[string]any{"prompt": two, "shots": shots("走近", "2-4秒", "4-10秒")})
	late["camera"] = "0-4秒远景"
	if got, _ := promptOf(t, timedOf(timedReply(late))); got != strings.NewReplacer("镜头1：", "镜头1（02—04秒）：", "镜头2：", "镜头2（04—10秒）：").Replace(two)+"\n【光线】逆光。" {
		t.Errorf("a row from the first second:\n%s", got)
	}
}

// What the app sends along with a prompt (the material or the line of a shot
// that it leaves out) depends on whether the prompt tells seconds: such a
// plan goes out as it always did. Shots are listed only in words that can
// stand in a prompt, and under none that it numbers in a way of its own.
func TestWhatTheAppSendsAlongStaysAsItWas(t *testing.T) {
	const two = "海边，@图片1 的女主。\n镜头1：她从远处走近，裙摆被风带起。\n镜头2：她停在栏杆边，回头笑。"
	fields := func(plan map[string]any) string {
		plan["kind"], plan["light"] = "video", "逆光"
		return timedReply(plan)
	}
	for name, shots := range map[string][]map[string]string{
		"a material left out": {{"time": "0-4秒", "scene": "走近"}, {"time": "4-10秒", "scene": "回头", "asset": "图片2"}},
		"a line left out":     {{"time": "0-4秒", "scene": "走近", "line": "你来了"}, {"time": "4-10秒", "scene": "回头"}},
	} {
		if reply := fields(map[string]any{"prompt": two, "shots": shots}); timedOf(reply) != reply {
			t.Errorf("%s:\n%s", name, timedOf(reply))
		}
	}
	named := []map[string]string{{"time": "0-4秒", "scene": "走近", "asset": "@图片1", "line": "回头笑"}, {"time": "4-10秒", "scene": "回头"}}
	if got, _ := promptOf(t, timedOf(fields(map[string]any{"prompt": two, "shots": named}))); !strings.Contains(got, "镜头1（00—04秒）：") || !strings.HasSuffix(got, "\n【光线】逆光。") {
		t.Errorf("all of it in the prompt:\n%s", got)
	}
	// The shots listed under a prompt that numbers none.
	const walk = "傍晚的海边木栈道，女主从远处走近，海风吹起裙摆，她停在栏杆边回头笑。"
	for name, scene := range map[string]string{"seconds": "0-2秒黑场后她走近", "a material": "走路姿态同视频1", "ends in a material": "她举起手机拍视频", "a caption": "右下角花字：海边日落", "a shot's number": "承接镜头1的动作", "the length of a video": "停2秒后广告牌亮起"} {
		plan := map[string]any{"prompt": walk, "shots": []map[string]string{{"time": "0-3秒", "scene": scene}, {"time": "3-8秒", "scene": "回头笑"}}}
		if got, _ := promptOf(t, timedOf(fields(plan))); got != walk+"\n【光线】逆光。" {
			t.Errorf("a scene with %s:\n%s", name, got)
		}
	}
	for _, own := range []string{"第1镜：她走近栏杆。\n第2镜：她回头笑了。", "分镜1：她走近栏杆。\n分镜2：她回头笑了。", "Shot 1: 她走近栏杆。\nShot 2: 她回头笑了。", "1. 她走近栏杆，海风吹起裙摆。\n2. 她回头笑了。"} {
		plan := map[string]any{"prompt": own, "shots": []map[string]string{{"time": "0-3秒", "scene": "走近"}, {"time": "3-8秒", "scene": "回头"}}}
		if got, _ := promptOf(t, timedOf(fields(plan))); got != own+"\n【光线】逆光。" {
			t.Errorf("shots numbered in its own way:\n%s", got)
		}
	}
	// Rows that were folded are no longer the shots that the prompt numbers.
	many, rows := "", []map[string]string{}
	for i := range 12 {
		many += fmt.Sprintf("镜头%d：她往前走了一步，海风吹过。\n", i+1)
		rows = append(rows, map[string]string{"time": fmt.Sprintf("%d-%d秒", i, i+1), "scene": "走"})
	}
	many += "结尾：品牌定格三秒，画面渐暗。"
	rows = append(rows, map[string]string{"time": "12-15秒", "scene": "定格"})
	if got, _ := promptOf(t, timedOf(FoldShots(fields(map[string]any{"prompt": many, "shots": rows})))); got != many+"\n【光线】逆光。" {
		t.Errorf("folded rows:\n%s", got)
	}
}
