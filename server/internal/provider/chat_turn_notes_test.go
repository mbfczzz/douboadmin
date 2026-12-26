package provider

import (
	"context"
	"doubo/server/internal/core"
	"doubo/server/internal/store"
	"strings"
	"testing"
)

const shopScript = "按台词做一条20秒的视频。\n老板：“锅里的汤刚刚好。”\n客人：“那先来一大碗。”\n老板：“小心烫，慢慢喝。”"

// shopPlan is a plan that tells those lines, in three shots.
func shopPlan() string {
	rows := []map[string]string{
		{"time": "0-7秒", "scene": "老板掀开锅盖", "line": "锅里的汤刚刚好。"},
		{"time": "7-13秒", "scene": "客人搓着手坐下", "line": "那先来一大碗。"},
		{"time": "13-20秒", "scene": "老板端碗上桌", "line": "小心烫，慢慢喝。"},
	}
	prompt := "镜头1（0-7秒）：老板掀开锅盖，老板说：“锅里的汤刚刚好。”\n镜头2（7-13秒）：客人搓着手坐下，客人说：“那先来一大碗。”\n镜头3（13-20秒）：老板端碗上桌，老板说：“小心烫，慢慢喝。”\n【约束】同一家店，画面无字幕。"
	return "方案好了。\n```plan\n" + string(core.Data(map[string]any{"kind": "video", "title": "面馆", "prompt": prompt, "duration": 20, "ratio": "9:16", "shots": rows})) + "\n```"
}

// told fails unless a turn is told of what it wants, and of nothing it bars.
func (s *projectStory) told(prompt string, assets []string, wants, bars []string) {
	s.t.Helper()
	note := s.request(s.turn(prompt, assets...))
	for _, want := range wants {
		if !strings.Contains(note, want) {
			s.t.Errorf("%q is not told %q:\n%s", prompt, want, note)
		}
	}
	for _, bar := range bars {
		if strings.Contains(note, bar) {
			s.t.Errorf("%q is told %q:\n%s", prompt, bar, note)
		}
	}
}

// A user's own lines hold on the turn that gives them and on those after it,
// told again in full once the messages with them are too far back.
func TestTheModelIsHeldToTheGivenLines(t *testing.T) {
	const given, still = "【台词照用】用户这次给了台词", "【台词照用】用户前面给过的台词仍要"
	s := story(t)
	s.told(shopScript, nil, []string{given, "一字不改、一句不漏", "共 3 句"}, []string{still})
	s.save(s.turn(shopScript), shopPlan())
	s.told("改成横屏", nil, []string{still, "共 3 句"}, []string{given, "原话："})
	s.told("你把我的台词改了，照我的原话来", nil, []string{still}, []string{given})
	s.told("台词你帮我重新写一版", nil, nil, []string{"【台词照用】"})
	s.told("按台词做一条10秒的视频。\n店员：“欢迎光临。”\n顾客：“随便看看。”", nil, []string{given, "共 2 句"}, []string{still}) // short as it is
	for range 12 {
		s.save(s.turn("画面再亮一点"), shopPlan())
	}
	s.told("改成横屏", nil, []string{still, "原话：老板：“锅里的汤刚刚好。”客人：“那先来一大碗。”老板：“小心烫，慢慢喝。”"}, []string{given})
}

// Shots that are to go are named with what is in them, so that nothing of them
// is kept or made up again.
func TestTheModelIsToldWhatIsCut(t *testing.T) {
	s := story(t)
	s.save(s.turn(shopScript), shopPlan())
	s.told("最后一个镜头不要", nil, []string{"【本轮删减】", "13-20秒「老板端碗上桌」（台词“小心烫，慢慢喝。”）"}, []string{"「老板掀开锅盖」"})
	s.told("最后一个镜头不要字幕", nil, nil, []string{"【本轮删减】"})
}

// "图一" is the first picture this user sent for the film, whatever its number
// in the project.
func TestTheModelIsToldWhichPictureIsMeant(t *testing.T) {
	s := story(t)
	for range 2 { // as its first message, and later on
		s.told("图一是老板，做一条面馆视频", []string{"actor"}, []string{"【图片对应】用户说的图一是@图片2"}, nil)
		s.told("图一是老板，做一条面馆视频", []string{"oldpic"}, nil, []string{"【图片对应】"})
		s.save(s.turn("你好"), "你好，想做什么视频？")
	}
}

// A song that is asked for by its name cannot be played: that is said first,
// unless the user has sent the song.
func TestANamedSongIsToldOf(t *testing.T) {
	const asked, told = "做一条面馆视频，背景音乐用《月光小巷》", "【指定歌曲】"
	s, _ := projectTurns(t, 1)
	quiet := &projectStory{t: t, Memory: s, now: story(t).now}
	quiet.told(asked, nil, []string{told}, nil)
	quiet.told("做一条面馆视频，背景音乐欢快一点", nil, nil, []string{told})
	story(t).told(asked, nil, nil, []string{told})
}

// A plan that is only written out gets the card it is made from; one that was
// to be words only does not.
func TestAWrittenPlanIsMadeACard(t *testing.T) {
	const body = "镜头1：清晨的面馆，老板掀开锅盖，说：“趁热吃。”\n\n镜头2：客人低头喝汤，抬眼笑了。\n\n【约束】同一间面馆，画面无字幕。"
	s := story(t)
	got := markedPlan(t.Context(), s, s.turn("做一条20秒的面馆视频，竖屏"), "这版按20秒做。\n\n"+body)
	for _, want := range []string{"```plan", `"duration":20`, `"ratio":"9:16"`, "趁热吃。"} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %s:\n%s", want, got)
		}
	}
	if got := markedPlan(t.Context(), s, s.turn("只要提示词，不要生成"), body); strings.Contains(got, "```plan") {
		t.Error(got)
	}
	outside := s.turn("做一条20秒的面馆视频，竖屏")
	if outside.Input.SessionID = ""; strings.Contains(markedPlan(t.Context(), s, outside, body), "```plan") {
		t.Error("a card where there is no project")
	}
}

// faultyStore breaks down when the project is looked up.
type faultyStore struct{ *store.Memory }

func (faultyStore) Get(context.Context, string, string) (core.Record, error) { panic("out of range") }

// A fault while a reply is checked costs nobody the reply.
func TestAReplyOutlivesAFaultInItsCheck(t *testing.T) {
	s := story(t)
	turn := s.turn("做一条面馆视频")
	if got := markedPlan(t.Context(), faultyStore{s.Memory}, turn, shopPlan()); got != shopPlan() {
		t.Error(got)
	}
}

// A line that quotes somebody else is an ordinary one. It once brought the whole
// server down.
func TestALineMayQuoteSomebody(t *testing.T) {
	for _, line := range []string{"女主说：“我妈常说：早点回家”", "台词：“老话说：早睡早起”", "旁白：“广告说：买一送一”", "口播：“老板说：全场五折”"} {
		for _, asks := range []string{"做个视频，%s", "把视频2里的女主换成图片2，%s，背景换成海边", "%s"} {
			s := story(t)
			turn := s.turn(strings.Replace(asks, "%s", line, 1), "source", "actor")
			if got := s.request(turn); !strings.Contains(got, line) {
				t.Errorf("the model is not given %s", line)
			}
			plan := memoryPlan("参考@视频2，女主主体替换为@图片2中的人物。" + line)
			if got := checkedPlan(t.Context(), s, turn, plan, nil); !strings.Contains(got, line[strings.Index(line, "“"):]) {
				t.Errorf("%s: gone from\n%s", line, got)
			}
		}
	}
}
