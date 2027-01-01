package core

import (
	"strings"
	"testing"
)

func TestRequestedSignRepairsTheInscriptionOnly(t *testing.T) {
	const prompt = "门边招牌上写着“晴川书屋”四个大字。男生说：“这是晴川书屋。”镜头最后停在“晴川书屋”四个字上。"
	extra := map[string]any{"camera": "镜头缓慢推近到门边“晴川书屋”四个大字。", "shots": []map[string]string{{"scene": "牌子上写着“晴川书屋”四个字。", "line": "这是晴川书屋。", "time": "0-15秒"}}}
	for _, q := range []string{"最后，把清川书屋这四个大字放到画面上。", "门头写上「清川书屋」", "招牌写着“清川书屋”"} {
		got, f := composed(t, q, prompt, extra)
		rows := string(Data(f["shots"]))
		if !strings.Contains(got, "招牌上写着“清川书屋”") || !strings.Contains(got, "“这是晴川书屋。”") ||
			!strings.Contains(rows, "清川书屋") || !strings.Contains(rows, "这是晴川书屋。") || !strings.Contains(f["camera"].(string), "清川书屋") {
			t.Error(q, got, rows)
		}
	}
	for _, q := range []string{"她说：“把清川书屋这四个大字念出来。”", "不要写清川书屋这四个大字。", "把清川书屋这五个大字加上", "把清源旅店这四个大字写上", "招牌写着“清川书屋”，店名写着“清川书院”"} {
		got, _ := composed(t, q, prompt, extra)
		if strings.Contains(got, "清川书屋") || strings.Contains(got, "清源旅店") {
			t.Fatal(q, got)
		}
	}
}
