package api

import (
	"encoding/json"
	"strings"
	"testing"
)

// What is to come off the video, or to stay on it after all, over a talk: a
// row is its messages, the first of them after the swap itself, then what the
// last plan has. "去掉视频上的水印" was read as "不要视频", and no plan came at
// all; "去掉字幕和水印" lost the second; "字幕留着" brought no captions back.
const talksOff = `
，去掉视频上的水印 / 改成30秒 / 水印去掉 => 去掉视频上的水印
 / 去掉视频上的水印 / 水印还在 => 去掉视频上的水印
，去掉@视频1的水印 / 改成30秒 => 去掉视频的水印
，去掉视频里的路人 / 路人留着 =>
，去掉视频音频 / 戴墨镜 => 戴墨镜；静音 无声
 / 去掉视频的音频 => 静音 无声
 / 去掉原视频的音频 => 去掉原声 无声
，静音 / 怎么还有声音 => 静音 无声
，静音，配上轻快的音乐 / 改成30秒 => 去掉原声；配上轻快的音乐 无声
，去掉声音，保留背景音乐 => 去掉原声；保留背景音乐 无声
，声音和字幕都去掉 / 戴墨镜 / 字幕还在 => 戴墨镜；静音 无声 去字幕
，去掉字幕、水印和声音 => 去掉水印；静音 无声 去字幕
，去掉字幕和水印 / 改成30秒 => 去掉水印 去字幕
，去掉字幕和水印 / 水印留着 => 去字幕
，去掉字幕和水印 / 字幕留着 => 保留字幕不变；去掉水印
，去掉水印和logo / logo留着 / 改成30秒 => 去掉水印
，去掉字幕 / 戴墨镜 / 把字幕加回来 => 保留字幕不变；戴墨镜
，去掉字幕 / 字幕还是留着吧 => 保留字幕不变
，字幕留着 / 去掉字幕 / 改成30秒 => 去字幕
，水印要不要去掉 / 去掉水印 => 去掉水印
，去掉水印 / 水印要不要去掉 => 去掉水印
，去掉水印 / 我没让你去水印 =>
，去掉原声 / 声音留着 =>
，去掉声音和字幕 / 声音和字幕都留着 => 保留字幕不变
，去掉原声，配上轻快的音乐 / 声音留着 => 去掉原声；配上轻快的音乐 无声
，改成男声 / 保留声音 => 去掉原声；改成男声。台词：“山高路远，慢慢走。” 无声
，不要视频了 => 没有方案
 / 不要视频了 => 没有方案`

func TestWhatComesOffTheVideoOverATalk(t *testing.T) {
	for _, row := range strings.Split(strings.TrimPrefix(talksOff, "\n"), "\n") {
		talk, want, _ := strings.Cut(row, " =>")
		for _, app := range []string{newestApp, releasedApp} {
			u := voiceTalk(t, app)
			video, photo := u.upload("p", "talk", "video"), u.upload("p", "man", "image")
			reply, files := "", []string{video, photo}
			for i, said := range strings.Split(talk, " / ") {
				message, noted := said, "" // with one app the model notes each message, with the other none
				if i == 0 {
					message = "把视频里的女主换成图片1" + said
				}
				if app == newestApp {
					noted = strings.TrimPrefix(said, "，")
				}
				u.answer = voicePlan(noted, oneLine)
				reply, files = u.say("p", message, files...), nil
			}
			if got := u.besideSwap(reply, video, photo); got != strings.TrimSpace(want) {
				t.Errorf("%s: %q, not %q\n%s", talk, got, strings.TrimSpace(want), reply)
			}
		}
	}
}

// besideSwap is what the plan of a reply has besides the swap: its further
// directions, 无声 where the original is sent without its sound, 去字幕 where
// the captions go. An edit of the original is told the same.
func (u *agentTalk) besideSwap(reply string, files ...string) string {
	u.t.Helper()
	m := talkCard.FindStringSubmatch(reply)
	if m == nil {
		return "没有方案"
	}
	prompt, silent := u.card(reply, files...)
	var plan struct{ EditPrompt string }
	if json.Unmarshal([]byte(m[1]), &plan) != nil || plan.EditPrompt == "" {
		u.t.Fatalf("no edit in\n%s", reply)
	}
	var told []string
	for _, line := range strings.Split(prompt, "\n") {
		_, said, ok := strings.Cut(line, "【修改】")
		if !ok {
			_, said, ok = strings.Cut(line, "【声音】")
		}
		if _, kept, constraints := strings.Cut(line, "人物结构自然无变形。"); constraints {
			said, _, ok = strings.Cut(kept, "不要新增水印和平台标识。")
		}
		if said = strings.TrimSuffix(said, "。"); ok && said != "" {
			told = append(told, said)
		}
	}
	for _, said := range told {
		if !strings.Contains(plan.EditPrompt, said) {
			u.t.Errorf("the edit is not told %q:\n%s", said, plan.EditPrompt)
		}
	}
	all := strings.Join(told, "；")
	if silent {
		all += " 无声"
	}
	if strings.Contains(prompt, "移除原片叠加字幕") {
		all += " 去字幕"
	}
	return strings.TrimSpace(all)
}
