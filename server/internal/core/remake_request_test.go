package core

import (
	"slices"
	"strings"
	"testing"
)

// A 一键复刻 request is read as the Agent reads one: the switches set, the
// swaps' own bindings left to the swaps, each direction under its row.
func TestRemakeRequestFilesEachDirection(t *testing.T) {
	e := EditInstructions{Source: "视频1"}
	e.AddPerson("女生", "图片1")
	e.Request("一键复刻@视频1，把女主换成@图片1，只换脸，保留原发型，背景换成海边，男主保持原样。保留原声，去掉字幕；台词改成“你好，欢迎”")
	if !e.KeepBody || !e.KeepOutfit || !e.KeepHair || !e.NoCaptions || !slices.Equal(e.Notes, []string{"背景换成海边", "男主保持原样", "保留原声", "台词改成“你好，欢迎”"}) {
		t.Fatal(e.KeepBody, e.KeepOutfit, e.KeepHair, e.NoCaptions, e.Notes)
	}
	ref, _ := e.PersonPrompt(true, 0)
	for _, want := range []string{"男主保持原样。", "\n【修改】背景换成海边。", "\n【声音】保留原声；台词改成“你好，欢迎”。", "\n" + removeCaptionLine, "不参考其中被替换人物的长相"} {
		if strings.Count(ref, want) != 1 {
			t.Fatal(want, ref)
		}
	}
	if !strings.HasSuffix(ref, removeCaptionLine) || strings.Contains(ref, "女主换成") || strings.Contains(ref, "一键复刻") {
		t.Fatal(ref)
	}
	// Nothing asked: nothing changes; a product edit takes the rows too.
	plain := EditInstructions{Source: "视频1", Changes: []string{"将杯子替换为@图片1中的商品"}}
	before, _ := plain.Prompt(2000)
	plain.Request("  ")
	if after, _ := plain.Prompt(2000); after != before {
		t.Fatal(after)
	}
	plain.Request("把杯子换成@图片1，男主保持原样，静音，镜头推近")
	got, _ := plain.Prompt(2000)
	if !strings.Contains(got, "【修改】将杯子替换为@图片1中的商品；镜头推近。") || !strings.Contains(got, "时长不变；男主保持原样。") || !strings.Contains(got, "\n【声音】静音。") || strings.Contains(got, "保留原声") {
		t.Fatal(got)
	}
}
