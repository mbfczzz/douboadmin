package core

import (
	"strings"
	"testing"
)

// The number of a line in a list is not spoken in the film, however it is typed;
// a price at the head of a row is no number of a list.
func TestTheNumbersOfAListAreNotSpoken(t *testing.T) {
	for q, want := range map[string]string{
		"台词：第一句“欢迎光临本店”，第二句“里面请坐”，第三句“慢慢看不着急”": "欢迎光临本店|里面请坐|慢慢看不着急",
		"台词顺序：一“欢迎光临本店”二“里面请坐”三“慢慢看不着急”，画面明亮":  "欢迎光临本店|里面请坐|慢慢看不着急",
		"台词按这个顺序：第1句：\"欢迎光临本店\"，第2句：\"里面请坐\"":  "欢迎光临本店|里面请坐",
		"口播：1、欢迎光临本店。2、里面请坐。3、慢慢看不着急。":         "欢迎光临本店。\n里面请坐。\n慢慢看不着急。",
		"台词：1.欢迎光临本店 2.里面请坐 3.慢慢看不着急":          "欢迎光临本店\n里面请坐\n慢慢看不着急",
		"台词：\n第一句：欢迎光临本店\n第二句：里面请坐，慢慢看不着急":     "欢迎光临本店\n里面请坐，慢慢看不着急",
		"台词：\n9.9元抢购，先到先得\n1.5升的大桶水":           "9.9元抢购，先到先得\n1.5升的大桶水",
		"口播内容：1、9.9元抢购，先到先得；2、下单还送一盒":          "9.9元抢购，先到先得；\n下单还送一盒",
		"台词：1.5升的大桶水，今天只要2.9元":                 "1.5升的大桶水，今天只要2.9元",
		"口播：一、二、三，茄子！大家看过来":                    "一、二、三，茄子！大家看过来",
		"口播：1分钟带你看懂，2步就能做好":                    "1分钟带你看懂，2步就能做好",
		"文案：一家三口都爱吃，二话不说就下单":                   "一家三口都爱吃，二话不说就下单",
	} {
		var got []string
		for _, l := range ReadLines(q).Lines {
			got = append(got, l.Words)
		}
		if strings.Join(got, "|") != want {
			t.Errorf("%s: %q", q, got)
		}
		if again := AsGiven(AsGiven(q)); again != AsGiven(q) {
			t.Errorf("%s: read twice %s", q, again)
		}
	}
	reply := "好的。\n```plan\n" + string(Data(map[string]any{"kind": "video", "title": "店", "duration": 15, "prompt": "镜头1：她在门口说：“欢迎光临本店。”\n镜头2：她引路说：“里面请坐。”"})) + "\n```"
	got := PrepareAgentVideoPlan(reply, "台词：第一句“欢迎光临本店”，第二句“里面请坐”", nil)
	if strings.Contains(got, "第一句") || strings.Contains(got, "第二句") || !strings.Contains(got, "欢迎光临本店") || !strings.Contains(got, "里面请坐") {
		t.Error(got)
	}
}
