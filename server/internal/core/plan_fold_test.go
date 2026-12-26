package core

import (
	"fmt"
	"strings"
	"testing"
)

// The app shows twelve shots: a plan of more has neighbours in one row, so that
// it is as long as it was and says as much.
func TestPlansOfManyShotsAreFolded(t *testing.T) {
	prompt, rows := "【约束】同一间厨房。", []map[string]any{}
	for i := range 14 {
		line := fmt.Sprintf("第%d句话说给你听。", i+1)
		prompt += fmt.Sprintf("\n镜头%d：她开口说：“%s”", i+1, line)
		rows = append(rows, map[string]any{"time": fmt.Sprintf("%d-%d秒", i*2, i*2+2), "scene": fmt.Sprint("动作", i+1), "line": line, "asset": "@图片1"})
	}
	reply := dialogueCard(prompt, rows...)
	got := FoldShots(reply)
	p := dialoguePlan(t, got)
	if len(p.Shots) != shownShots || p.Prompt != prompt || !strings.HasPrefix(p.Shots[0].Time, "0-") || !strings.HasSuffix(p.Shots[11].Time, "-28秒") {
		t.Fatalf("%d rows: %+v", len(p.Shots), p.Shots)
	}
	scenes := ""
	for _, shot := range p.Shots {
		if scenes += shot.Scene + "；"; !strings.Contains(prompt, shot.Line) { // which the app would add to it
			t.Error(shot.Line)
		}
	}
	for i := range 14 {
		if !strings.Contains(scenes, fmt.Sprint("动作", i+1, "；")) {
			t.Error("lost", i+1, scenes)
		}
	}
	if again := FoldShots(got); again != got {
		t.Error("folded twice")
	}
	for _, same := range []string{dialogueCard(prompt, rows[:12]...), strings.Replace(reply, `"kind":"video"`, `"kind":"image"`, 1), "只是一句话"} {
		if FoldShots(same) != same {
			t.Error(same)
		}
	}
	// A line that only its row tells is kept beside the other one.
	rows[0]["line"], rows[1]["line"] = "只在这里的话。", "这句也只在这里。"
	for i := range rows {
		rows[i]["time"] = fmt.Sprintf("%d-%d秒", i*3, i*3+3)
	}
	rows[0]["time"], rows[1]["time"] = "0-1秒", "1-2秒"
	if p := dialoguePlan(t, FoldShots(dialogueCard(prompt, rows...))); p.Shots[0].Line != "只在这里的话。这句也只在这里。" {
		t.Error(p.Shots[0].Line)
	}
}
