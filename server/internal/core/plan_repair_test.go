package core

import (
	"encoding/json"
	"strings"
	"testing"
)

func planBody(t *testing.T, reply string) map[string]any {
	t.Helper()
	m := planFence.FindStringSubmatch(reply)
	var v map[string]any
	if m == nil || json.Unmarshal([]byte(strings.TrimSpace(m[2])), &v) != nil {
		t.Fatalf("not valid JSON: %s", reply)
	}
	return v
}

// The ways models break a plan's JSON (a user's 古装探店 plan showed
// 「方案没有完整输出」 every time): straight quotes in a value, a raw line
// break, a trailing comma. Each comes out valid, its words kept; a valid
// plan, prose, or a block beyond repair is left exactly as it was.
func TestABrokenPlanIsRepaired(t *testing.T) {
	broken := "前 3 秒抛出\"古装人出现在现代门店\"的钩子。\n```plan\n" +
		`{"kind":"video","title":"古装探店","duration":15,"prompt":"0-3秒 古装女子推门，说"欢迎光临"，镜头推近` + "\n" + `3-6秒 黑西装主角回头","shots":[{"time":"0-3秒","scene":"推门","asset":"图片1","line":""客官里边请""},],}` + "\n```"
	fixed := RepairPlan(broken)
	v := planBody(t, fixed)
	if v["prompt"] != "0-3秒 古装女子推门，说“欢迎光临”，镜头推近\n3-6秒 黑西装主角回头" || v["title"] != "古装探店" || v["duration"] != float64(15) {
		t.Fatalf("%v", v)
	}
	if line := v["shots"].([]any)[0].(map[string]any)["line"]; line != "“客官里边请”" {
		t.Fatal(line)
	}
	if !strings.HasPrefix(fixed, "前 3 秒抛出\"古装人出现在现代门店\"的钩子。\n```plan\n") {
		t.Fatal("the prose changed", fixed)
	}
	// A quote followed by an ASCII comma inside the text, then more text.
	odd := "```plan\n" + `{"title":"店","prompt":"他说"好", 然后离开"}` + "\n```"
	if v := planBody(t, RepairPlan(odd)); v["prompt"] != "他说“好”, 然后离开" {
		t.Fatal(v)
	}
	for _, same := range []string{
		"```plan\n{\"title\":\"店\",\"prompt\":\"推门\"}\n```", // already valid
		"只是回答问题，没有方案。",                                      // no block
		"```plan\n{\"title\":\"店\",\"prompt\":\"推门\"",       // cut off: no closing fence
		"```json\n{\"name\":\"not a plan\" \"x\"}\n```",     // a json block that is not a plan
		"```plan\n{\"title\":\"店\" \"prompt\": }\n```",      // beyond repair
		"```plan\n{\"title\":\"店\",\"prompt\":\"\"x}\n```",  // no prompt left
	} {
		if got := RepairPlan(same); got != same {
			t.Errorf("changed %q to %q", same, got)
		}
	}
}
