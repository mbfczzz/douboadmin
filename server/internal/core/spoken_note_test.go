package core

import (
	"strings"
	"testing"
)

func TestClausesKeepASpokenLineWhole(t *testing.T) {
	for text, want := range map[string]string{
		"旁白：姐妹们看过来，今天只要99元，衣服不变":         "旁白：姐妹们看过来，今天只要99元|衣服不变",
		"旁白：大家好，欢迎来到直播间，背景换成海边，镜头推近":     "旁白：大家好，欢迎来到直播间|背景换成海边|镜头推近",
		"旁白：大家好，穿上这条裙子显瘦十斤，戴墨镜":          "旁白：大家好，穿上这条裙子显瘦十斤|戴墨镜",
		"旁白：姐妹们，裙子是纯棉的，不要199元，头发长一点，说英文": "旁白：姐妹们，裙子是纯棉的，不要199元|头发长一点|说英文",
		"旁白：大家好，久穿不变形，动作幅度大一点":           "旁白：大家好，久穿不变形|动作幅度大一点",
		"旁白：大家好，今天只要99元，清晰度1080P，用编辑模式":  "旁白：大家好，今天只要99元|清晰度1080P|用编辑模式",
		"女主说：这件外套太好看了，我要买两件。镜头推近":        "女主说：这件外套太好看了，我要买两件|镜头推近",
		"旁白：哇，画面太美了，这个动作真帅，背景绝了，快来打卡":    "旁白：哇，画面太美了，这个动作真帅，背景绝了，快来打卡",
		"旁白：你好，画面太暗了，背景真实一点":             "旁白：你好|画面太暗了|背景真实一点",
		"台词：“你好，欢迎。”，衣服不变,头发不变":          "台词：“你好，欢迎。”|衣服不变|头发不变",
		"口播：不沾杯，男主说：真的吗，女主笑":             "口播：不沾杯|男主说：真的吗|女主笑",
		"把招牌改成“欢迎光临，里面请”，说明：保留节奏，动作慢一点":  "把招牌改成“欢迎光临，里面请”|说明：保留节奏|动作慢一点",
	} {
		if got := strings.Join(clauses(text), "|"); got != want {
			t.Errorf("%s\n got %s\nwant %s", text, got, want)
		}
	}
}

// A line to be said is filed under 【声音】, whole and once, and no longer with
// "声音和台词沿用原片"; later turns keep it. The model may note it, put it
// among the shots, or forget it.
func TestSpokenLinesReachBothPrompts(t *testing.T) {
	have := map[string]bool{"视频1": true, "图片1": true}
	for _, tc := range []struct{ said, line, sound string }{
		{"旁白：“姐妹们看过来，今天只要99元”", "", "旁白：“姐妹们看过来，今天只要99元”。"},
		{"旁白：姐妹们看过来，喜欢同款的点左下角", "", "旁白：姐妹们看过来，喜欢同款的点左下角。"},
		{"旁白：“姐妹们看过来，今天只要99元”", "姐妹们看过来，今天只要99元", "旁白：“姐妹们看过来，今天只要99元”。"},
		{"女主说：“你好呀”", "", "女主说：“你好呀”。"},
		{"女主说：“你好呀”", "你好呀", "女主说：“你好呀”。"},
		{"台词：姐妹们看过来，喜欢同款的点左下角", "", "台词：姐妹们看过来，喜欢同款的点左下角。"},
		{"台词改成“你好呀”", "", "台词：“你好呀”"},
		{"台词改成“你好呀”", "你好呀", "台词：“你好呀”"},
	} {
		for _, noted := range []bool{true, false} {
			body := map[string]any{"kind": "video", "editVideo": "@视频1", "prompt": "编辑@视频1。女主换成@图片1。",
				"faceReplacement": faceReplacement{VideoMode: "motion", Faces: []faceReference{{Role: "女主", Image: "@图片1"}}}}
			if tc.line != "" {
				body["shots"] = []map[string]string{{"line": tc.line}}
			}
			want := tc.sound
			if noted {
				body["editNotes"] = tc.said + "。镜头推近"
			}
			reply := "```plan\n" + string(Data(body)) + "\n```"
			for _, q := range []string{"编辑@视频1，把女主换成@图片1，" + tc.said + "，头发不变" + editMark, "时长改成8秒" + editMark, "再来一条" + editMark} {
				reply = PrepareAgentVideoPlan(reply, q, have)
				ref, edit := personPlan(t, reply)
				for _, got := range []string{ref, edit} {
					if strings.Count(got, "\n【声音】"+want+"\n") != 1 || strings.Contains(got, RemakeOriginalAudio) || strings.Count(got, words(tc.said)[:9]) != 1 || !strings.Contains(got, "保留原片发型。") {
						t.Fatalf("noted=%v %s, then %s\n%s", noted, tc.said, q, got)
					}
				}
			}
		}
	}
}

func TestSaidLines(t *testing.T) {
	for want, notes := range map[bool]string{
		true:  "旁白：大家好|女主说：“你好”|女主说“你好”|让她喊“加油”|台词改成“你好”|女主说你好|让女主说英文|旁白是“大家好”|女主说“你好”并微笑",
		false: "女主说“你好”的时候镜头推近|女主说“你好”时镜头推近|说明：保留节奏|台词不变|保留原声|说话的女生换个姿势|我说的是女主|她说要换红色的|不要改台词|有人说太慢了",
	} {
		for _, note := range strings.Split(notes, "|") {
			if saidLine.MatchString(note) != want {
				t.Errorf("%s: said %v", note, !want)
			}
		}
	}
}
