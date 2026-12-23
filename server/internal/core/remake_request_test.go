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

// The swap once more, the go-ahead, and how the video is to be made say
// nothing of what it shows: among the changes they would be for all of it.
func TestOnlyTheSwapAndHowToMakeIt(t *testing.T) {
	e := EditInstructions{Source: "视频1", people: people("女主1")}
	everyday(t, "no more than the swap", e.swapsOnly,
		"他全身都换|从头到脚都换|全程换|每个镜头都要换|全片都要换|整条视频都换|从头到尾都换|所有镜头都换掉|脸一定要换掉|跟图片1一模一样|再来一次|帮我生成|好的|"+
			"用编辑模式|改成编辑模式|切换到编辑模式|不要编辑模式|用参考模式生成|改成参考原片重拍|换一张参考图再试|换张图|换个模型|用便宜的模型|模型用Seedance|用HappyWan生成|少花点积分|生成两条|多出几版|快一点生成",
		"每个镜头换一个背景|全程微笑|全片加滤镜|从头到尾不要停|把杯子换成汽车模型|桌上放一个模型|换张桌子|换张海报|多出现几次|生成两只猫|动作快一点|参考图片2的背景|背景换成图片2|来两个人")
	for _, wish := range strings.Split("用编辑模式|换一张参考图再试|每个镜头都要换", "|") {
		for route, texts := range swapRoutes(t, wish) {
			for _, text := range texts {
				if asks := asksFor(text); len(asks) > 0 {
					t.Error(route, wish, asks)
				}
			}
		}
	}
}
