package core

import (
	"strings"
	"testing"
)

// The app adds a line that its prompt does not have, behind all the shots and
// with nobody to say it. So each shot says the line of its own row.
func TestEachShotSaysTheLineOfItsRow(t *testing.T) {
	row := func(scene, line, who string) map[string]any {
		return map[string]any{"scene": scene, "line": line, "onCamera": who}
	}
	for _, tc := range []struct {
		name, prompt string
		rows         []map[string]any
		want         string
	}{
		{"told, not said", "镜头1：老板掀开锅盖，抬头说了一句。\n镜头2：客人低头喝汤。", []map[string]any{row("老板掀开锅盖", "趁热吃，小心烫。", "老板"), row("客人低头喝汤", "", "")},
			"1老板：趁热吃，小心烫。"},
		{"forgotten", "镜头1：老板掀开锅盖，热气升起。\n镜头2：客人低头喝汤，抬眼看他。", []map[string]any{row("老板掀开锅盖", "趁热吃，小心烫。", "老板"), row("客人低头喝汤", "这汤真鲜。", "客人")},
			"1老板：趁热吃，小心烫。|2客人：这汤真鲜。"},
		{"two in one row", "镜头1：老板端碗上桌，开口招呼；客人笑着接一句。\n镜头2：两人对坐。", []map[string]any{row("老板端碗上桌", "老板：“趁热吃，小心烫。”客人：“闻着就香！”", "老板"), row("两人对坐", "", "")},
			"1老板：趁热吃，小心烫。|1客人：闻着就香！"},
		{"with other marks", "镜头1：老板说：“趁热吃，小心烫！”\n镜头2：客人喝汤。", []map[string]any{row("老板掀开锅盖", "趁热吃，小心烫", "老板"), row("客人喝汤", "", "")},
			"1老板：趁热吃，小心烫！"},
		{"by a voice", "镜头1：清晨的老街，蒸汽升起。\n镜头2：老板端碗上桌。\n【声音】旁白为沉稳男声，贯穿全片。", []map[string]any{row("清晨的老街", "旁白：这家店开了三十年。", ""), row("老板端碗上桌", "旁白：汤是凌晨四点熬的。", "")},
			"1旁白：这家店开了三十年。|2旁白：汤是凌晨四点熬的。"},
		{"nobody yet", "镜头1：老板对着镜头开口介绍。\n镜头2：客人喝汤。", []map[string]any{row("老板开口", "【待填写口播】", "老板"), row("客人喝汤", "", "")}, ""},
	} {
		card := dialogueCard("@图片1为老板。\n"+tc.prompt, tc.rows...)
		got := PrepareAgentVideoPlan(card, "做个面馆的视频", map[string]bool{"图片1": true})
		p := dialoguePlan(t, got)
		if spokenIn(p.Prompt) != tc.want {
			t.Errorf("%s: %q\nin %s", tc.name, spokenIn(p.Prompt), p.Prompt)
		}
		for i, shot := range p.Shots {
			if !strings.Contains(p.Prompt, shot.Line) {
				t.Errorf("%s: the app would add row %d: %q", tc.name, i+1, shot.Line)
			}
		}
		if again := PrepareAgentVideoPlan(got, "做个面馆的视频", map[string]bool{"图片1": true}); again != got {
			t.Errorf("%s: changed the second time: %s", tc.name, dialoguePlan(t, again).Prompt)
		}
	}
}

// An earlier version put a line at the head of a shot that says it in parts.
func TestALineIsSaidOnce(t *testing.T) {
	prompt := "镜头1：老板在画面中开口说：“趁热吃，小心烫。”（嘴部可见，口型同步）。面馆里热气升起，老板端碗上桌，说：“趁热吃，”停一拍，“小心烫。”\n镜头2：客人喝汤。"
	p := dialoguePlan(t, PrepareAgentVideoPlan(dialogueCard(prompt), "做个面馆的视频", nil))
	if want := "镜头1：面馆里热气升起，老板端碗上桌，说：“趁热吃，”停一拍，“小心烫。”\n镜头2：客人喝汤。"; p.Prompt != want {
		t.Errorf("got  %s\nwant %s", p.Prompt, want)
	}
}

// Some quotes are heard, others only read or meant.
func TestWhichQuotesAreSaid(t *testing.T) {
	for _, tc := range [][2]string{
		{"女主说：“你好呀。”", "你好呀。"}, {"女主轻声念出“平安喜乐”", "平安喜乐"}, {"他说：“好。”停一拍，“走吧。”", "好。 走吧。"}, {"“人都到齐了没有？”老板数了数碗筷。", "人都到齐了没有？"},
		{"袋子上写着“平安喜乐”", ""}, {"门口挂着“今日特价”的招牌", ""}, {"镜头推到“核心成果”一行", ""}, {"她的眼神像在说“试试看”", ""}, {"屏幕弹出“支付成功”", ""},
		{"女主说：“趁热吃，小心烫。”说到“小心烫”时指了指碗", "趁热吃，小心烫。"},
	} {
		var got []string
		for _, q := range saidQuotes(tc[0]) {
			got = append(got, strings.Trim(tc[0][q[0]:q[1]], quoteMarks))
		}
		if strings.Join(got, " ") != tc[1] {
			t.Errorf("%s: %q, want %q", tc[0], got, tc[1])
		}
	}
}

// Who speaks is the one that the words before a line are on.
func TestWhoSpeaks(t *testing.T) {
	for _, tc := range [][2]string{
		{"女主笑着看他，说：", "女主"}, {"女儿把袋子举到父亲眼前，父亲低头看清上面的字，先愣一下，摇着头说：", "父亲"}, {"老板抬头看向门口的客人，招呼道：", "老板"},
		{"年轻女性指向桌上“免费领取”的立牌，问：", "年轻女性"}, {"镜头从女方肩后拍男方，他眼神一紧，开口说：", "他"}, {"她放下笔。林总拿起文件，说：", "林总"}, {"切到对面一位举杯的男性朋友，他压低声音说：", "他"},
		{"抬眼看向他，说：", ""}, {"风吹过街口，", ""},
	} {
		if got := speakerAt(tc[0]); got != tc[1] {
			t.Errorf("%s: %q, want %q", tc[0], got, tc[1])
		}
	}
}
