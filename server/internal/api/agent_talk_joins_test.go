package api

import (
	"doubo/server/internal/core"
	"encoding/json"
	"strings"
	"testing"
	"time"
)

// Plans were once told how their shots join (【衔接】) as well. No new one is,
// whether it has one shot or more and whatever the model fills in. One saved
// with it is changed without it: the model reads it as it wrote it, also
// after a film was made from it.
func TestNoPlanTellsHowItsShotsJoin(t *testing.T) {
	const film = "海边，@图片1 的人物走到栏杆边。\n镜头1：她从远处走近。\n镜头2：她回头笑。"
	const rows = "\n【光线】逆光。\n【色彩】橙金。\n【运镜】固定。"
	const saved = "海边，@图片1 的人物走到栏杆边。\n镜头1（00—06秒）：她从远处走近。\n镜头2（06—10秒）：她回头笑。" + rows + "\n【衔接】风声贯穿两镜。"
	plan := func(prompt string, times ...string) string {
		shots := []map[string]string{}
		for _, at := range times {
			shots = append(shots, map[string]string{"time": at, "scene": "她走在海边"})
		}
		return "好的。\n```plan\n" + string(core.Data(map[string]any{"kind": "video", "title": "海边", "prompt": prompt, "duration": 10, "ratio": "9:16", "shots": shots,
			"light": "逆光", "color": "橙金", "camera": "固定", "join": "风声贯穿两镜"})) + "\n```"
	}
	prompt := func(reply string) string {
		t.Helper()
		var card struct{ Prompt string }
		if m := talkCard.FindStringSubmatch(reply); m == nil || json.Unmarshal([]byte(m[1]), &card) != nil {
			t.Fatalf("no plan in\n%s", reply)
		}
		return card.Prompt
	}
	for _, app := range []string{newestApp, releasedApp} {
		for _, made := range []bool{false, true} {
			u := newTalk(t)
			u.caps = app
			u.put("models", "film", core.Model{ID: "film", Key: "film", Name: "视频", Kind: "video", Published: true, Available: true, ReferenceTypes: []string{"image"}})
			photo := u.upload("p", "me", "image")
			u.answer = func(string) string { return plan("海边，@图片1 的人物慢慢回头笑。", "0-10秒") }
			if got := prompt(u.say("p", "用这张照片拍一条10秒的海边视频", photo)); got != "海边，@图片1 的人物慢慢回头笑。"+rows {
				t.Errorf("%s, one shot:\n%s", app, got)
			}
			old := core.NewJob("user-a", "saved-before", core.JobInput{Kind: "chat", Model: "ds", Purpose: "agent", Assets: []string{}, SessionID: "p", Prompt: "分两个镜头"})
			old.CreatedAt = time.Now()
			if _, err := u.a.Store.CreateJob(t.Context(), old); err != nil {
				t.Fatal(err)
			}
			u.run(old.ID, func(core.Job) (string, error) { return plan(saved, "0-6秒", "6-10秒"), nil })
			if made {
				u.generated("p", saved, photo)
			}
			u.answer = func(string) string { return plan(film, "0-4秒", "4-10秒") }
			got := prompt(u.say("p", "第一个镜头短一点"))
			if all := u.before + u.told; !strings.Contains(all, "她从远处走近") || strings.Contains(all, "【衔接】") || strings.Contains(all, "（00—06秒）") {
				t.Errorf("%s (made %v), the model read:\n%s", app, made, all)
			}
			if want := strings.NewReplacer("镜头1：", "镜头1（00—04秒）：", "镜头2：", "镜头2（04—10秒）：").Replace(film) + rows; got != want {
				t.Errorf("%s, a plan of before changed (made %v):\n%s", app, made, got)
			}
		}
	}
}
