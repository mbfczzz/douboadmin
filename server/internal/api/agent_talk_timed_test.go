package api

import (
	"doubo/server/internal/core"
	"encoding/json"
	"strings"
	"testing"
)

// A user asks for a video and reads its plan: the prompt tells when each shot
// runs and, in rows of their own, its light, colours, camera work and joins;
// the card's shots are the same seconds. Asked to change it, the next plan
// tells its own. On the newest mini-program and on the one most users have.
func TestTheUserReadsSecondsAndRowsInThePlan(t *testing.T) {
	const film = "海边木栈道，傍晚，@图片1 的人物一路走到栏杆边。\n【约束】全片同一人，衣着不变。\n镜头1：她从远处走近，裙摆被风带起。\n镜头2：她停在栏杆边，回头笑。"
	plan := func(prompt string, times ...string) func(string) string {
		return func(string) string {
			shots := []map[string]string{}
			for i, time := range times {
				shots = append(shots, map[string]string{"time": time, "scene": []string{"她从远处走近", "她停在栏杆边回头笑"}[i%2]})
			}
			return "好的，按这个来。\n```plan\n" + string(core.Data(map[string]any{"kind": "video", "title": "海边", "prompt": prompt, "duration": 10, "ratio": "9:16", "shots": shots,
				"light": "逆光，落日在她身后", "color": "橙金与海蓝", "camera": "镜头1远景跟拍；镜头2中近景固定", "join": "风声贯穿两镜，结尾停在笑脸上"})) + "\n```"
		}
	}
	read := func(u *agentTalk, reply string) (prompt string, shots []struct{ Time string }) {
		u.t.Helper()
		var card struct {
			Prompt string
			Shots  []struct{ Time string }
		}
		if m := talkCard.FindStringSubmatch(reply); m == nil || json.Unmarshal([]byte(m[1]), &card) != nil || card.Prompt == "" {
			u.t.Fatalf("no plan in\n%s", reply)
		}
		return card.Prompt, card.Shots
	}
	for _, app := range []string{newestApp, releasedApp} {
		u := newTalk(t)
		u.caps = app
		photo := u.upload("p", "me", "image")
		u.answer = plan(film, "0-6秒", "6-10秒")
		// Nothing is added while no model could take it.
		if prompt, _ := read(u, u.say("p", "用这张照片拍一条10秒的海边视频", photo)); prompt != film {
			t.Fatalf("%s, with no video model:\n%s", app, prompt)
		}
		u.put("models", "film", core.Model{ID: "film", Key: "film", Name: "视频", Kind: "video", Published: true, Available: true, ReferenceTypes: []string{"image"}})
		reply := u.say("p", "再出一版")
		u.knows("a new video", "【时间与四行】")
		prompt, shots := read(u, reply)
		want := strings.NewReplacer("镜头1：", "镜头1（00—06秒）：", "镜头2：", "镜头2（06—10秒）：").Replace(film) +
			"\n【光线】逆光，落日在她身后。\n【色彩】橙金与海蓝。\n【运镜】镜头1远景跟拍；镜头2中近景固定。\n【衔接】风声贯穿两镜，结尾停在笑脸上。"
		if prompt != want || len(shots) != 2 || shots[0].Time != "0-6秒" || shots[1].Time != "6-10秒" {
			t.Fatalf("%s:\n%s", app, prompt)
		}
		// Asked to change it: nothing of the last version's seconds or rows is
		// told to the model as its own words, and the next plan tells its own.
		u.answer = plan(film, "0-4秒", "4-10秒")
		prompt, _ = read(u, u.say("p", "第一个镜头短一点"))
		u.knows("第一个镜头短一点", "!（00—06秒）", "!【光线】逆光")
		if !strings.Contains(prompt, "镜头1（00—04秒）：") || !strings.Contains(prompt, "镜头2（04—10秒）：") || strings.Count(prompt, "秒）") != 2 || strings.Count(prompt, "【衔接】") != 1 {
			t.Errorf("%s, changed:\n%s", app, prompt)
		}
		// The plan is made as the user read it: what the project remembers of
		// the work, and tells the model on the next turn, is the prompt as the
		// model wrote it; pasted back, the prompt is told once again.
		made := u.generated("p", prompt, photo)
		u.answer = plan(film, "0-5秒", "5-10秒")
		prompt, _ = read(u, u.say("p", "再出一版，节奏快一点"))
		u.knows("再出一版", "!（00—04秒）", "!【光线】逆光", "她从远处走近，裙摆被风带起")
		if !strings.Contains(prompt, "镜头1（00—05秒）：") || strings.Count(prompt, "秒）") != 2 || strings.Count(prompt, "【光线】") != 1 || made == "" {
			t.Errorf("%s, after it was made:\n%s", app, prompt)
		}
		u.answer = plan(prompt, "0-3秒", "3-10秒") // the model copies what was pasted
		if pasted, _ := read(u, u.say("p", "把这段提示词的第一个镜头再缩短：\n"+prompt)); !strings.Contains(pasted, "镜头1（00—03秒）：") || strings.Count(pasted, "秒）") != 2 || strings.Count(pasted, "【光线】") != 1 || strings.Count(pasted, "【衔接】") != 1 {
			t.Errorf("%s, pasted back:\n%s", app, pasted)
		}
		// Half a second is told as the card has it, and pasted back it is no
		// wish for a film of 5 seconds ("04.5秒").
		u.answer = plan(film, "0-4.5秒", "4.5-10秒")
		halves, _ := read(u, u.say("p", "第一个镜头长一点点"))
		u.answer = plan(halves, "0-4.5秒", "4.5-10秒")
		reply = u.say("p", "就按这段提示词出方案：\n"+halves)
		if pasted, _ := read(u, reply); pasted != halves || !strings.Contains(halves, "镜头1（00—04.5秒）：") || !strings.Contains(reply, `"duration":10`) {
			t.Errorf("%s, half a second:\n%s", app, reply)
		}
		// A person replaced in a video is planned by other rules: as it always was.
		video := u.upload("p", "talk", "video")
		u.answer = swapPlan("视频1", "", map[string]string{"女主": "图片1"})
		if swap, _ := read(u, u.say("p", "把视频里的女主换成图片1", video)); strings.Contains(swap, "秒）") || strings.Contains(swap, "【光线】") || strings.Contains(swap, "【运镜】") {
			t.Errorf("%s, a swap:\n%s", app, swap)
		}
	}
}
