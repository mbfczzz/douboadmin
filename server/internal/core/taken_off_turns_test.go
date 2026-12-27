package core

import (
	"strings"
	"testing"
)

// Each row: what was asked to go / what is said over that plan / the further
// directions of the next one. A thing asked to go again still goes, one that
// is to stay after all does, and that it is there still is no direction.
func TestWhatIsTakenOffOverTheTurns(t *testing.T) {
	for _, row := range strings.Split(strings.TrimSpace(`
去掉水印 / 水印去掉 / 去掉水印
去掉水印 / 把水印去掉 / 去掉水印
去掉水印 / 把水印删了 / 去掉水印
去掉水印 / 水印一定要去掉 / 去掉水印
去掉水印 / 右下角的水印去掉 / 去掉水印
去掉水印 / logo也去掉 / 去掉水印；logo也去掉
去掉水印 / 去掉水印和logo / 去掉水印；去掉水印和logo
去掉logo / logo删掉 / 去掉logo
去掉路人 / 把路人去掉 / 去掉路人
去掉眼镜 / 把眼镜去掉 / 去掉眼镜
去掉标题 / 标题去掉 / 去掉标题
去掉桌上的杯子和书 / 把书去掉 / 去掉桌上的杯子和书
去掉背景音乐 / 背景音乐去掉 / 去掉背景音乐
去掉原声 / 去掉背景音乐 / 去掉原声；去掉背景音乐
去掉水印 / 水印留着 /
去掉水印 / 水印还是留着吧 /
去掉水印 / 保留水印 /
去掉水印 / 水印不用去了 /
去掉水印 / 不去水印了 /
去掉水印 / 把水印加回来 /
去掉水印 / 水印能留着吗 /
去掉水印 / 能不能不去水印 /
去掉水印 / 我没让你去水印 /
去掉水印 / 水印要不要去掉 / 去掉水印
去掉原声 / 声音留着 /
去掉原声 / 把声音留着 /
去掉右下角的水印 / 水印留着 /
去掉视频里的水印 / 水印和字幕留着 /
去掉水印和logo / logo留着 / 去掉水印
去掉水印、logo和二维码 / logo留着，水印留着 / 去掉二维码
去掉水印、logo和二维码 / logo和水印留着 / 去掉二维码
去掉水印 / logo留着 / 去掉水印
去掉背景里的路人 / 背景留着 / 去掉背景里的路人
去掉背景里的路人 / 路人留着 /
去掉下面的字幕 / 字幕留着 /
去掉标题 / 标题不用去了 /
去掉眼镜 / 眼镜留着 /
去掉背景音乐 / 音乐留着 /
去掉水印 / 戴墨镜，水印留着 / 戴墨镜
去掉水印 / 水印还在 / 去掉水印
去掉水印 / 还是有水印 / 去掉水印
去掉水印 / 画面里还有水印 / 去掉水印
去掉水印 / 怎么还有水印 / 去掉水印
去掉水印 / 水印去不掉 / 去掉水印
去掉水印 / 水印没去干净 / 去掉水印
去掉路人 / 路人还在 / 去掉路人
去掉原声 / 原声还在 / 去掉原声
去掉原声 / 还是原来的声音 / 去掉原声
去掉原声 / 还是用原来的声音 /
戴墨镜 / 墨镜还在 / 戴墨镜
静音 / 声音还在 / 静音
静音 / 怎么还有声音 / 静音
静音 / 还是有声音 / 静音
静音 / 还有声音 / 静音
去掉字幕，还有水印 / 改成30秒 / 去掉水印
去掉水印 / 他还在跳舞 / 去掉水印；他还在跳舞`), "\n") {
		c := strings.SplitN(row, " /", 3)
		first, then, want := strings.TrimSpace(c[0]), strings.TrimSpace(c[1]), strings.TrimSpace(c[2])
		for _, noted := range []string{"", then} { // the model notes it word for word, or not at all
			var m AgentMemory
			soundTurn(t, &m, "女主换成@图片1，"+first, first, "")
			_, _, asked, reply := soundTurn(t, &m, then, noted, "")
			if got := strings.ReplaceAll(strings.TrimSuffix(askedRows(reply), "。"), "。", "；"); asked != "" || got != want {
				t.Errorf("%s, then %s, noted %q: %q, not %q %s", first, then, noted, got, want, asked)
			}
		}
	}
}

// Captions of the user's own are more than the old ones left on.
func TestCaptionsOfTheirOwnBesideThoseTakenOff(t *testing.T) {
	const own = "加字幕“开业大吉”"
	var m AgentMemory
	soundTurn(t, &m, "女主换成@图片1，去掉下面的字幕", "", "")
	if _, _, _, reply := soundTurn(t, &m, own, own, ""); askedRows(reply) != "去掉下面的字幕；"+own+"。" {
		t.Errorf("%q\n%s", askedRows(reply), reply)
	}
}

// All sound off beside one that is asked for: that one is heard, and the
// original's is not, whether the model notes it or not, in one message as in
// two. A sound file of the user's is heard as well.
func TestSilenceBesideASoundThatIsAskedFor(t *testing.T) {
	for said, want := range map[string]string{
		"静音，配上轻快的音乐": "去掉原声；配上轻快的音乐", "不要声音，配上轻快的音乐": "去掉原声；配上轻快的音乐", "视频静音，加点音乐": "去掉原声；加点音乐", "静音，只要音乐": "去掉原声；只要音乐", "去掉声音，只留背景音乐": "去掉原声；只留背景音乐",
		"静音，配乐用轻快的": "去掉原声；配乐用轻快的", "静音，bgm用欢快的": "去掉原声；bgm用欢快的", "静音，来点音乐": "去掉原声；来点音乐", "不要声音，放点轻快的音乐": "去掉原声；放点轻快的音乐", "静音，加点雨声": noSource, "静音，加字幕": mute, "去掉声音，保留背景音乐": "去掉原声；保留背景音乐",
		"静音但是保留音效": "去掉原声；保留音效", "去掉声音只保留背景音乐": "去掉原声；只保留背景音乐", "去掉原声，保留背景音乐": "去掉原声；保留背景音乐", "去掉原声，静音": mute, "静音吧": mute, "把声音静音": mute, "全部静音": mute,
	} {
		for _, noted := range []string{"", said} {
			if row, _, asked := soundOf(t, &AgentMemory{}, "女主换成@图片1，"+said, noted, ""); row != want || asked != "" {
				t.Errorf("%s, noted %q: %q, not %q %s", said, noted, row, want, asked)
			}
		}
	}
	for said, asks := range map[string]bool{"去掉声音，保留人声": true, "去掉声音，保留原声": true, "只要背景音乐": true, "静音，声音不变": true, "声音不变": false, "取消静音": true} {
		if row, _, _, reply := soundTurn(t, &AgentMemory{}, "女主换成@图片1，"+said, "", ""); gone(row) || strings.Contains(reply, AskSound) != asks {
			t.Errorf("%s: %q\n%s", said, row, reply)
		}
	}
	// "声音留着" is on the original's where nothing else is to be heard, and on
	// what the plan has where another voice is.
	for _, said := range []string{"声音留着", "保留声音", "声音要保留", "声音还是要的", "把视频的声音留着"} {
		for first, back := range map[string]bool{noSource: true, mute: true, "改成男声": false, noSource + "，配上轻快的音乐": false} {
			for _, noted := range []string{"", said} {
				var m AgentMemory
				before, _, _, _ := soundTurn(t, &m, "女主换成@图片1，"+first, "", "山高路远，慢慢走。")
				if row, _, _, reply := soundTurn(t, &m, said, noted, "山高路远，慢慢走。"); gone(row) == back || !back && row != before {
					t.Errorf("%s, then %s, noted %q: %q after %q\n%s", first, said, noted, row, before, reply)
				}
			}
		}
	}
	body := map[string]any{"kind": "video", "editVideo": "@视频1", "prompt": "参考@视频1复刻。女主换成@图片1。配乐选用@音频1。", "faceReplacement": faceReplacement{VideoMode: "motion", Faces: []faceReference{{"女主", "@图片1"}}}}
	for _, said := range []string{"静音", "不要声音", "去掉原声", "静音，配乐用@音频1"} {
		reply := (AgentMemory{}).PrepareVideoPlan("```plan\n"+string(Data(body))+"\n```", "女主换成@图片1，"+said+editMark, map[string]bool{"视频1": true, "图片1": true, "音频1": true})
		if askedRows(reply) != "去掉原声；配乐选用@音频1。" {
			t.Errorf("%s with a sound file: %q\n%s", said, askedRows(reply), reply)
		}
	}
}
