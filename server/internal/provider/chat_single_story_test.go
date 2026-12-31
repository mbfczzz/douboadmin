package provider

import (
	"doubo/server/internal/core"
	"encoding/json"
	"strings"
	"testing"
)

const smallStory = "图一是女主\n时长：30秒 | 风格：纪实\n时间\n画面\n台词/音效\n" +
	"00:00-00:05\u200b\n清晨，女主来到小店。\n女主：“我来取信。”\n" +
	"00:05-00:10\n老板拉开抽屉。\n老板：“是你等的那封吗？”\n" +
	"00:10-00:15\n女主看一眼信封。\n女主：“不是这个。”\n" +
	"00:15-00:20\n门外刮起一阵风。\n音效：风铃声\n" +
	"00:20-00:25\n老板在窗边找到了信。\n老板：“总算找到了。”\n" +
	"00:25-00:30\n女主挥手告别，背影远去。\n" +
	"💡 剧情关键拆解：\n让观众追第三集，为后续（第三集）埋下重要伏笔。\n评论区引导：“如果是你会拆信吗？”"

func firstInstallment() string {
	var parts []core.FilmPart
	for _, name := range []string{"进门", "问话", "拆信", "风声", "找到", "告别"} {
		parts = append(parts, core.FilmPart{Title: name, Seconds: 5, Story: "小店里，" + name + "。"})
	}
	return filmPlan(map[string]any{"title": "旧信·第一段", "kind": "video", "duration": 5, "part": 1, "prompt": "【约束】女主参考@图片1。\n镜头1：女主来到小店。",
		"film": core.Film{Title: "旧信", Parts: parts, Cast: []core.FilmRole{{Name: "阿青", Image: "图片1"}}}})
}

func TestCompleteScriptLeavesOutCommentary(t *testing.T) {
	for _, again := range []bool{false, true} {
		d := filmProjectOf(t)
		j := d.ask(smallStory, "oldpic")
		if again {
			d.save(j, firstInstallment())
			j = d.ask("出完整视频")
		}
		turn := projectTurn(t.Context(), d, j, false)
		if filmStep(turn) != nil {
			t.Errorf("split a single video again=%v", again)
		}
		got := markedPlan(t.Context(), d, turn, firstInstallment())
		var p struct {
			Duration, Part int
			Prompt         string
			Shots          []map[string]any
		}
		if b := planBlock.FindStringSubmatch(got); b == nil || json.Unmarshal([]byte(b[len(b)-1]), &p) != nil {
			t.Fatal(got)
		}
		if p.Duration != 30 || p.Part != 0 || len(p.Shots) != 6 || p.Shots[0]["line"] != "我来取信。" || !strings.Contains(p.Prompt, "@图片1") || strings.Contains(got, "会拆信吗") || strings.Contains(got, "伏笔") {
			t.Fatal(again, got)
		}
		for _, s := range []string{"我来取信", "是你等的那封吗", "不是这个", "总算找到了", "背影远去"} {
			if strings.Count(p.Prompt, s) != 1 {
				t.Fatal(again, s, p.Prompt)
			}
		}
	}
}
