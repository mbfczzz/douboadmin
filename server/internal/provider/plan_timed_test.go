package provider

import (
	"doubo/server/internal/core"
	"doubo/server/internal/store"
	"encoding/json"
	"strconv"
	"strings"
	"testing"
	"time"
)

const catAd = "竖屏自然实拍，@图片2 仅用于锁定同一只猫。\n【约束】不出现包装、字幕和水印。\n镜头1，贴着碗沿的极近特写，一粒干粮敲在陶壁上。\n镜头2，切到侧面近景，猫耳转向声源。\n镜头3，沿桌面侧移，猫咬起一颗。"

// catPlan is the model's plan for it: the prompt without seconds, as it is
// told to write it, the shots of the card, and the four things apart.
func catPlan(prompt string, times ...string) string {
	shots := []map[string]string{}
	for i, time := range times {
		shots = append(shots, map[string]string{"time": time, "scene": []string{"碗沿极近特写，一粒干粮落下", "猫耳转向声源", "猫咬起一颗"}[i%3]})
	}
	return "推荐用一声落碗响开场。\n```plan\n" + string(core.Data(map[string]any{"kind": "video", "title": "猫粮", "prompt": prompt, "duration": 15, "ratio": "9:16", "shots": shots,
		"light": "右后方窗光掠过颗粒表面", "color": "暖棕与浅灰为主，橘白是唯一的亮色", "camera": "镜头1固定；镜头2静止；镜头3沿桌面侧移", "join": "落碗声带到镜头2，结尾停在碗上"})) + "\n```"
}

// videoModel puts a video model that takes prompts of up to limit characters
// (0: as long as any) on the shelf.
func videoModel(t *testing.T, s *projectStory, id string, limit int) {
	t.Helper()
	m := core.Model{ID: id, Kind: "video", Key: "private-" + id, Published: true, Available: true}
	m.Settings.MaxPromptChars = limit
	old, _ := s.Get(t.Context(), "models", id)
	if _, err := s.Put(t.Context(), "models", core.Record{ID: id, Data: core.Data(m)}, old.Version); err != nil {
		t.Fatal(err)
	}
}

// savedPrompt is the prompt of the plan that a reply is saved with.
func savedPrompt(t *testing.T, reply string) string {
	t.Helper()
	var plan struct{ Prompt string }
	if m := planBlock.FindStringSubmatch(reply); m == nil || json.Unmarshal([]byte(m[2]), &plan) != nil || plan.Prompt == "" {
		t.Fatalf("no plan in\n%s", reply)
	}
	return plan.Prompt
}

// The plan that a user reads tells in its prompt when each shot runs, as the
// card does, and its light, colours, camera work and joins in rows at the
// end; what the model wrote is all there, word for word. The model is told
// to give them apart, is shown its own plans as it wrote them, and the
// project remembers them so: the next version is told once again, by its
// own shots.
func TestAPlanIsSavedWithItsSecondsAndRows(t *testing.T) {
	s := story(t)
	turn := s.turn("用@图片2的猫拍一条15秒猫粮广告")
	system, _ := sessionSystem(t.Context(), s, turn, s.session)
	if !strings.Contains(system, core.TimedGuide) || !strings.Contains(system, "prompt 里不写「0–3秒」这类精确时间段") {
		t.Fatal("the model is not told to give them apart, or its rules were changed")
	}
	// Nothing is added that a model which takes the prompt now would refuse:
	// with no model to take it the prompt stays as written; one that takes
	// little more gets the seconds alone; one too short for the prompt itself
	// is lost already and holds nothing back.
	answer, size := catPlan(catAd, "0-2秒", "2-5秒", "5-15秒"), len([]rune(catAd))
	timed := strings.NewReplacer("镜头1，", "镜头1（00—02秒），", "镜头2，", "镜头2（02—05秒），", "镜头3，", "镜头3（05—15秒），").Replace(catAd)
	want := timed + "\n【光线】右后方窗光掠过颗粒表面。\n【色彩】暖棕与浅灰为主，橘白是唯一的亮色。\n【运镜】镜头1固定；镜头2静止；镜头3沿桌面侧移。\n【衔接】落碗声带到镜头2，结尾停在碗上。"
	if got := savedPrompt(t, markedPlan(t.Context(), s, turn, answer)); got != catAd {
		t.Fatalf("with no model to take it, saved as\n%s", got)
	}
	videoModel(t, s, "any", 0)
	videoModel(t, s, "short", size+30)
	if got := savedPrompt(t, markedPlan(t.Context(), s, turn, answer)); got != timed {
		t.Fatalf("a model takes %d characters, saved as\n%s", size+30, got)
	}
	videoModel(t, s, "short", size-1)
	saved := markedPlan(t.Context(), s, turn, answer)
	if got := savedPrompt(t, saved); got != want || !strings.HasPrefix(saved, "推荐用一声落碗响开场。") {
		t.Fatalf("saved as\n%s\nwant\n%s", got, want)
	}
	s.save(turn, saved)
	// The next turn: history and memory have the plan as the model wrote it.
	next := s.turn("镜头2再近一点")
	body := map[string]any{"messages": []any{map[string]any{"role": "user", "content": next.Input.Prompt}}}
	if err := chatHistory(t.Context(), s, next, body, nil); err != nil {
		t.Fatal(err)
	}
	shown := string(core.Data(body["messages"]))
	if strings.Contains(shown, "（00—02秒）") || strings.Contains(shown, "【光线】") || !strings.Contains(shown, "镜头1，贴着碗沿的极近特写") || !strings.Contains(shown, `\"light\":\"右后方窗光掠过颗粒表面\"`) {
		t.Errorf("the model is shown\n%s", shown)
	}
	if m := projectMemory(t.Context(), s, next, map[string]string{"old": "视频1", "oldpic": "图片1", "source": "视频2", "actor": "图片2", "music": "音频1"}); m.Draft.Prompt != catAd {
		t.Errorf("remembered as\n%s", m.Draft.Prompt)
	}
	// It answers with other shots, or copies the prompt as the user reads it:
	// told once, by the shots of this version.
	for _, prompt := range []string{catAd, want} {
		again := savedPrompt(t, markedPlan(t.Context(), s, next, catPlan(prompt, "0-3秒", "3-9秒", "9-15秒")))
		if !strings.Contains(again, "镜头1（00—03秒），") || !strings.Contains(again, "镜头3（09—15秒），") || strings.Count(again, "秒）") != 3 || strings.Count(again, "【光线】") != 1 || strings.Count(again, "【衔接】") != 1 {
			t.Errorf("the next version:\n%s", again)
		}
	}
	// A message that only sets something ("时长改成10秒"), answered with a plan
	// that cannot be made: the last plan is set so instead, as the model wrote
	// it, and told by the seconds it then has (not the old ones, refitted).
	s.save(next, markedPlan(t.Context(), s, next, catPlan(catAd, "0-3秒", "3-9秒", "9-15秒")))
	set := s.turn("时长改成10秒")
	shorter := savedPrompt(t, markedPlan(t.Context(), s, set, catPlan(strings.Replace(catAd, "@图片2", "@图片9", 1), "0-2秒", "2-5秒", "5-10秒")))
	if strings.Contains(shorter, "（0") && !strings.Contains(shorter, "（00—") || strings.Contains(shorter, "—15秒") || strings.Count(shorter, "秒）") != 3 || strings.Count(shorter, "【光线】") != 1 || !strings.Contains(shorter, "@图片2") {
		t.Errorf("set on the last plan:\n%s", shorter)
	}
	// Every skill has the guide but 一键复刻, whose plans are made after a video
	// and told nothing.
	for _, sk := range core.AgentSkills {
		of := s.turn("拍一条15秒的视频")
		of.Input.AgentTurn = &core.AgentTurn{Skills: []string{sk.ID}}
		session := s.session
		session.Skills = []string{sk.ID}
		if system, _ = sessionSystem(t.Context(), s, of, session); strings.Contains(system, core.TimedGuide) != (sk.ID != "remake") {
			t.Errorf("%s: told the guide %v", sk.ID, sk.ID == "remake")
		}
	}
	// A part of a drama is given no such guide: it has rules of its own.
	film := s.turn("做一个3分钟的短剧")
	film.Input.AgentTurn = &core.AgentTurn{Step: &core.FilmStep{Part: 1}}
	if system, _ = sessionSystem(t.Context(), s, film, s.session); strings.Contains(system, core.TimedGuide) {
		t.Error("a part of a drama is told the guide")
	}
}

// A plan of more shots than the card shows has rows joined, and a mark of it,
// for they are no longer its prompt's shots. The model is not shown the mark:
// copied into the next plan, it would keep the seconds of that one away.
func TestTheMarkOfJoinedRowsIsNotShown(t *testing.T) {
	s := story(t)
	videoModel(t, s, "any", 0)
	prompt, times := "@图片2 的猫。", []string{}
	for i := range 13 {
		prompt += "\n镜头" + strconv.Itoa(i+1) + "，猫沿着桌边走过去，回头看了一眼窗外的雨，又低头去闻碗里的干粮。"
		times = append(times, strconv.Itoa(i)+"-"+strconv.Itoa(i+1)+"秒")
	}
	turn := s.turn("用@图片2的猫拍一条15秒猫粮广告")
	saved := markedPlan(t.Context(), s, turn, catPlan(prompt, times...))
	if !strings.Contains(saved, `"folded":true`) || strings.Contains(savedPrompt(t, saved), "秒）") {
		t.Fatalf("saved as\n%s", saved)
	}
	s.save(turn, saved)
	next := s.turn("少几个镜头")
	body := map[string]any{"messages": []any{map[string]any{"role": "user", "content": next.Input.Prompt}}}
	if err := chatHistory(t.Context(), s, next, body, nil); err != nil {
		t.Fatal(err)
	}
	if shown := string(core.Data(body["messages"])); strings.Contains(shown, "folded") || !strings.Contains(shown, "镜头13，猫沿着桌边走过去") {
		t.Errorf("the model is shown\n%s", shown)
	}
}

// The music of a finished video is written from what its prompt shows, its
// shots among it: the seconds that these were told with are not in it.
func TestTheSecondsOfShotsAreNoMusic(t *testing.T) {
	for prompt, want := range map[string]string{
		"傍晚的海边，她从远处走近，停在栏杆边回头笑。\n【约束】不出现字幕。\n【时间轴】\n00—03秒｜走近\n03—08秒｜回头笑\n【光线】逆光。\n【运镜】慢速跟拍。": "傍晚的海边，她从远处走近，停在栏杆边回头笑。 镜头1：走近 镜头2：回头笑 逆光。",
		"镜头1（00—02秒）：雨夜街口。\n镜头2（02—05秒），她跑过积水。":                                                "镜头1：雨夜街口。 镜头2，她跑过积水。",
	} {
		s := store.NewMemory()
		made := core.NewJob("u", core.NewID(), core.JobInput{Kind: "video", Prompt: prompt})
		made.Status = "succeeded"
		if _, err := s.CreateJob(t.Context(), made); err != nil {
			t.Fatal(err)
		}
		j := core.NewJob("u", core.NewID(), core.JobInput{Kind: "mix", Assets: []string{core.ResultID(made.ID)}, Mix: &core.MixInput{AIMusic: true}})
		j.CreatedAt = made.CreatedAt.Add(time.Minute)
		if got := (&Mix{Store: s}).moodOf(t.Context(), j); got != want {
			t.Errorf("%s\nis told as %s", prompt, got)
		}
	}
}
