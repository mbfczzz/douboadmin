package core

import (
	"strings"
	"testing"
)

// Each of these came from a user's project: the card could not be shown, and
// they were charged again for every 「重新输出」.
func TestAPlanWithWrongBracketsIsMended(t *testing.T) {
	const head = `{"kind":"video","title":"湿手找纸","duration":15,"prompt":"镜头1：湿手找纸。镜头2：单手抽纸。`
	const rows = `{"time":"0-4秒","scene":"湿手找纸","line":""},{"time":"4-15秒","scene":"单手抽纸","line":"单手就能抽。"}`
	for name, body := range map[string]string{
		"closed before its shots":        head + `"}` + "\n" + `,"shots":[` + rows + `]}`,
		"shots in an object of its own":  head + `"}` + "\n" + `{"shots":[` + rows + `]}`,
		"the list never opened":          head + `"},` + rows + `]}`,
		"rows after it":                  head + `"}` + "\n" + strings.ReplaceAll(rows, "},{", "}\n{"),
		"one bracket too many":           head + `","shots":[` + rows + `]}}`,
		"no bracket at the end":          head + `","shots":[` + rows + `]`,
		"a row that lost its opening":    head + `","shots":[` + strings.Replace(rows, "},{", "},", 1) + `]}`,
		"a key that lost its quote":      head + `" shots":[` + rows + `]}`,
		"a member without a name":        head + `","shots":[` + strings.Replace(rows, `"line":""}`, `"line":"",""}`, 1) + `]}`,
		"a bracket after the prompt":     head + `"],"shots":[` + rows + `]}`,
		"a row that was not closed":      head + `","shots":[` + strings.TrimSuffix(rows, "}") + `]}`,
		"a word without quotes":          strings.Replace(head, `15`, `15,"resolution":720p`, 1) + `","shots":[` + rows + `]}`,
		"words after it, in the block":   head + `","shots":[` + rows + "]}\n\n---\n\n如果想换主体，说一句就行。",
		"a closing tag instead of a row": head + `","shots":[` + rows + `]}</plan>`,
	} {
		got := RepairPlan("好的。\n\n```plan\n" + body + "\n```")
		v := planBody(t, got)
		shots, _ := v["shots"].([]any)
		if len(shots) != 2 || v["title"] != "湿手找纸" || !strings.HasSuffix(v["prompt"].(string), "单手抽纸。") ||
			shots[0].(map[string]any)["time"] != "0-4秒" || shots[1].(map[string]any)["line"] != "单手就能抽。" || strings.Contains(got, "</plan>") {
			t.Errorf("%s: %s", name, got)
		}
		if strings.Contains(body, "如果想换") && !strings.HasSuffix(got, "```\n\n如果想换主体，说一句就行。") {
			t.Error("the words after it were lost", got)
		}
		if again := RepairPlan(got); again != got {
			t.Error("not settled", name, again)
		}
	}
}

func TestAWholePlanThatWasNeverClosed(t *testing.T) {
	plan := `{"title":"海边","prompt":"他沿着海边走。","shots":[{"time":"0-5秒","scene":"海边"}]}`
	for tail, words := range map[string]string{"": "", "</plan>": "", "\n\n---\n台词照原片。": "台词照原片。"} {
		got := RepairPlan("好的。\n\n```plan\n" + plan + tail)
		if v := planBody(t, got); v["title"] != "海边" || !strings.HasSuffix(got, "```"+map[bool]string{true: "\n\n" + words}[words != ""]) {
			t.Error(got)
		}
	}
	for _, cut := range []string{
		"```plan\n" + `{"title":"海边","prompt":"他沿着海边走。","shots":[{"time":"0-5秒","scene":"海`,
		"```plan\n" + `{"title":"海边","prompt":"他沿着海边走。"`,
		"代码如下：```go\nfmt.Println()",
	} {
		if got := RepairPlan(cut); got != cut {
			t.Error("a cut reply was taken for a whole one", got)
		}
	}
}

func TestTwoFilmsInOneReply(t *testing.T) {
	first, second := `{"title":"上集","kind":"video","prompt":"她被嘲笑。","duration":30}`, `{"title":"下集","kind":"video","prompt":"她走上台。","duration":18}`
	next := "\n\n接下来：先做 30 秒那条｜改成横屏｜换配乐"
	for _, reply := range []string{
		"分两条拍。\n\n```plan\n" + first + "\n\n" + second + "\n```\n\n接缝处加叠化。" + next,
		"分两条拍。\n\n```plan\n" + first + "\n```\n\n```plan\n" + second + "\n```\n\n接缝处加叠化。" + next,
	} {
		got := FirstClip(OnePlan(RepairPlan(reply)))
		blocks := planFence.FindAllStringSubmatch(got, -1)
		if len(blocks) != 2 || !strings.Contains(blocks[0][2], "下集") || !strings.Contains(blocks[1][2], "上集") || planWork(Job{ID: "x", Result: got}).Title != "上集" ||
			!strings.Contains(got, "一共 2 条，先给你第 1 条「上集」的方案") || !strings.HasSuffix(got, "接下来：出第 2 条｜先做 30 秒那条｜改成横屏") {
			t.Error(got)
		}
	}
	for _, same := range []string{
		"```plan\n" + first + "\n```\n```plan\n" + strings.Replace(second, "下集", "上集", 1) + "\n```", // written again
		"```plan\n" + first + "\n```",
		"```plan\n" + first + "\n```\n```plan\n" + strings.Replace(second, `"title"`, `"part":2,"title"`, 1) + "\n```",
		"没有方案。",
	} {
		if got := FirstClip(same); got != same {
			t.Error(got)
		}
	}
}
