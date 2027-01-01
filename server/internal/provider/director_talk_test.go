package provider

import (
	"fmt"
	"strings"
	"testing"

	"doubo/server/internal/core"
	"doubo/server/internal/director"
)

// The plan at hand is changed where it was asked, over several turns, and an
// earlier one can be taken up by its number.
func TestEditsBuildOnThePlanAtHand(t *testing.T) {
	d := directedOf(t, madeRight, `edit_plan {"set":{"duration":30},"reply":"改成 30 秒了。"}`, `edit_plan {"shots":[{"no":1,"lines":[{"who":"女孩","text":"起风了。"}]}],"reply":"换了一句。"}`, `edit_plan {"base":1,"set":{"ratio":"16:9"},"reply":"回到第一版，横屏。"}`, "可以，发给我就行。")
	first := d.say("女孩用图1，15秒放风筝", "oldpic")
	longer := d.say("变成30秒")
	if !strings.Contains(longer, `"duration":30`) || !strings.Contains(longer, "风停了。") || strings.Contains(longer, `"time":"0-7秒"`) {
		t.Fatal(longer)
	}
	line := d.say("第一句改成：起风了。")
	if strings.Contains(line, "风停了。") || !strings.Contains(line, `"duration":30`) || !strings.Contains(line, "起风了。") {
		t.Fatal(line)
	}
	if state := lastAsked(d.model); !strings.Contains(state, "#2") || !strings.Contains(state, `\"no\":1`) || !strings.Contains(state, "风停了。") {
		t.Fatal(state)
	}
	back := d.say("还是方案1好，改横屏")
	if core.PlanPrompt(back) != core.PlanPrompt(first) || !strings.Contains(back, `"ratio":"16:9"`) || !strings.Contains(back, `"duration":15`) {
		t.Fatal(back)
	}
	if got := d.say("我还有张照片"); got != "可以，发给我就行。" {
		t.Fatal(got)
	}
	// A text for the user to copy is part of the talk; the plans are not repeated there.
	talk := string(core.Data(d.model.asked[4]["messages"]))
	if strings.Contains(talk, "```plan") || !strings.Contains(talk, "（给出方案 #3《收线》）") || strings.Contains(talk, `"role":"assistant"`) {
		t.Fatal(talk)
	}
}

// A story in several videos begins here, with lengths that add up, and goes on
// in the Agent's own way for dramas, which reads the outline from the card.
func TestASeriesBeginsHereAndGoesOnThere(t *testing.T) {
	series := strings.Replace(madeRight, `"reply"`, `"series":{"title":"收线","total":45,"parts":[{"title":"起风","seconds":15,"story":"女孩放线。"},{"title":"断线","seconds":SEC,"story":"风筝飞走。"},{"title":"收线","seconds":15,"story":"她收起线轴。"}]},"reply"`, 1)
	d := directedOf(t, strings.Replace(series, "SEC", "30", 1), strings.Replace(series, "SEC", "15", 1), `edit_plan {"shots":[{"no":1,"camera":"缓慢推近"}],"reply":"第一镜推近。"}`,
		`hand_over {"to":"next_part"}`, "第二段。\n"+filmPlan(map[string]any{"prompt": "镜头1，女孩看着风筝飞走。", "part": 2, "duration": 15}), "{}") // what the old way looks over once more
	first := d.say("图1是女孩，三段短剧，每段15秒，总共45秒", "oldpic")
	if !strings.Contains(first, `"part":1`) || !strings.Contains(first, `"duration":15`) || strings.Count(first, `"seconds":15,"story"`) < 3 || !strings.Contains(first, `"image":"图片1"`) {
		t.Fatal(first)
	}
	if last := d.model.asked[1]["messages"].([]any); !strings.Contains(string(core.Data(last)), "加起来 60 秒，用户要的总长是 45 秒") {
		t.Fatal("the sum was not checked")
	}
	if again := d.say("第一镜推近一点"); !strings.Contains(again, `"part":1`) || !strings.Contains(again, "缓慢推近") || !strings.Contains(again, "她收起线轴") {
		t.Fatal(again)
	}
	d.make(1, core.PlanPrompt(first))
	if next := d.say("接着拍下一段"); !strings.Contains(next, `"part":2`) || !strings.Contains(next, `"duration":15`) || !strings.Contains(next, "她收起线轴") {
		t.Fatal(next)
	}
}

// A project with many videos tells of those at hand in full, of the others in short.
func TestManyVideosAreToldInShort(t *testing.T) {
	d := &desk{facts: director.Facts{Files: map[string]director.File{"图片1": {Kind: "image"}}, Attached: []string{"视频2", "图片1"}}}
	for i := 1; i <= 9; i++ {
		d.facts.Files[fmt.Sprintf("视频%d", i)] = director.File{Kind: "video", Note: strings.Repeat("雨", 1500)}
	}
	if got := strings.Join(d.toldWhole(), " "); got != "视频2 视频9 视频8 视频7" {
		t.Fatal(got)
	}
}

func TestACopiedTextStaysInTheTalk(t *testing.T) {
	if got := withoutPlan("口播词：\n```\n买菜就拎它。\n```\n```plan\n{\"prompt\":\"x\"}\n```\n```\n{\"prompt\":\"y\"}\n```"); got != "口播词：\n```\n买菜就拎它。\n```" {
		t.Fatal(got)
	}
}

// What the loop is not for, or cannot do, goes on as it always did.
func TestOtherTurnsGoTheirOldWay(t *testing.T) {
	old := "好的。\n" + memoryPlan("女孩在海边放风筝。")
	for name, answers := range map[string][]string{"handed over": {`hand_over {"to":"finished_video"}`, old}, "no tools here": {"400 refused", old}} {
		d := directedOf(t, answers...)
		got := d.say("做一条放风筝的视频")
		if core.PlanKind(got) != "video" || strings.Contains(got, `"draft"`) || len(d.model.asked) != 2 || d.model.asked[1]["tools"] != nil {
			t.Error(name, got, len(d.model.asked))
		}
	}
	d := directedOf(t, old) // not switched on
	j := d.ask("做一条放风筝的视频")
	j.Input.Model, j.Input.AgentTurn = "chat", &core.AgentTurn{Card: true}
	if got, err := d.chat.Generate(t.Context(), j); err != nil || d.model.asked[0]["tools"] != nil || d.model.asked[0]["thinking"].(map[string]any)["type"] != "disabled" {
		t.Fatal(got, err)
	}
	d = directedOf(t, "下一段接着写。") // a long drama is under way, whatever was drawn in between
	d.save(d.ask("做一个三段的短剧"), filmPlan(map[string]any{"prompt": "林晚推门走进雨里。", "part": 1, "film": rainFilm}))
	d.save(d.ask("先给林晚做一张定妆照"), filmPlan(map[string]any{"kind": "image", "prompt": "林晚半身像。"}))
	if d.say("接着拍下一段"); d.model.asked[0]["tools"] != nil {
		t.Fatal("a drama left its own way")
	}
}

// What was done to a finished video is told too: to change that, the turn is for
// the way that made the card.
func TestWorkOnAFinishedVideoIsTold(t *testing.T) {
	card := "好，字幕按原话识别。\n\n```plan\n{\"kind\":\"post\",\"title\":\"深蹲字幕版\",\"clips\":[{\"video\":\"视频1\"}],\"steps\":[\"加字幕\",\"去杂音\"]}\n```"
	if got, _ := talkOf([]core.Job{{Input: core.JobInput{Prompt: "加字幕"}, Result: card, Progress: 1}}, nil, nil); got != "用户：加字幕\n你：好，字幕按原话识别。（给出后期方案 #1《深蹲字幕版》：加字幕、去杂音）" {
		t.Fatal(got)
	}
}

// The text that the user speaks of is there to its end, an older one by both of
// its ends; and as the talk outgrows its room, what was sent stays as it was.
func TestTheTalkIsToldForTheTurnsToCome(t *testing.T) {
	long := strings.Builder{}
	for i := 1; i <= 200; i++ {
		fmt.Fprintf(&long, "第%d条：今天的风往海那边吹，线要放长一点再收。\n", i)
	}
	turns := []core.Job{{Input: core.JobInput{Prompt: "写两百条"}, Result: long.String()}}
	if got, _ := talkOf(turns, nil, nil); !strings.Contains(got, "第190条") || !strings.Contains(got, "第130条") {
		t.Fatal(got)
	}
	turns = append(turns, core.Job{Input: core.JobInput{Prompt: "好"}, Result: "好。"})
	if got, _ := talkOf(turns, nil, nil); strings.Contains(got, "第130条") || !strings.Contains(got, "第60条") || !strings.Contains(got, "第200条") {
		t.Fatal(got)
	}
	turns = nil
	was, moved := "", 0
	for i := range 60 {
		turns = append(turns, core.Job{Input: core.JobInput{Prompt: fmt.Sprintf("第 %d 句：", i) + strings.Repeat("风", 1000)}, Result: strings.Repeat("雨", 900)})
		got, said := talkOf(turns, nil, nil)
		if n := len([]rune(got)); n > directorHistory+2000 || len(said) != i+1 {
			t.Fatal(n, len(said))
		}
		if !strings.HasPrefix(got, was[:min(len(was), 3000)]) {
			moved++
		}
		was = got
	}
	if moved > 9 {
		t.Fatal("the beginning of the talk changed in", moved, "of 60 turns")
	}
}

// A card that the old way has changed since is read as what it says: its fields
// are those of the plan before. And the old way is never shown them.
func TestACardChangedByAnotherHandIsNotTakenForItsFields(t *testing.T) {
	d := directedOf(t, madeRight)
	card := d.say("女孩用图1，15秒放风筝", "oldpic")
	if got := plansOf([]core.Job{{Result: card}}); len(got) != 1 || !got[0].known {
		t.Fatal(got)
	}
	for old, new := range map[string]string{"女孩开口说：“风停了。”": "女孩开口说：“起风了。”", `"duration":15,"kind"`: `"duration":10,"kind"`, `"ratio":"9:16","resolution":"720p","shots"`: `"ratio":"16:9","resolution":"720p","shots"`} {
		changed := strings.Replace(card, old, new, 1)
		if got := plansOf([]core.Job{{Result: changed}}); changed == card || len(got) != 1 || got[0].known || len(got[0].plan.Lines()) != 1 {
			t.Fatal(old, got)
		}
	}
	if got := asWritten(card); strings.Contains(got, "draft") || core.PlanPrompt(got) != core.PlanPrompt(card) || !strings.Contains(got, `"ratio":"9:16"`) {
		t.Fatal(got)
	}
	if plain := "好。\n" + memoryPlan("女孩放风筝。"); withoutDraft(plain) != plain {
		t.Fatal("a card of the old way was touched")
	}
}

// What a provider refuses for the way it is asked is asked the old way; the
// key, the balance or what is said would be refused there too.
func TestWhatTheOldWayIsTriedFor(t *testing.T) {
	for status, old := range map[string]bool{"400": true, "404": true, "422": true, "501": true, "401": false, "402": false, "429": false, "500": false} {
		answers := []string{status + " refused"}
		if old {
			answers = append(answers, "好的。\n"+memoryPlan("女孩在海边放风筝。"))
		}
		d := directedOf(t, answers...)
		if got := d.say("做一条放风筝的视频"); strings.HasPrefix(got, "ERR ") == old {
			t.Error(status, got)
		}
	}
}

// The model hears of a work that the server brought along for the user, which
// it is not asked about when it has no use for it, and of the way that an
// original was last made in.
func TestWhatWasMadeIsTold(t *testing.T) {
	d := directedOf(t, madeRight)
	swap := d.turn("x")
	swap.Input.Kind, swap.Input.Purpose, swap.Input.Mode, swap.Input.RecastMode, swap.Input.Prompt = "video", "", core.VideoEdit, core.RecastSwap, "编辑@视频1，主体替换。"
	d.finish(swap, 10)
	j := d.ask("照刚才那张图放风筝，15秒", "oldpic", "actor")
	j.Input.Model, j.Input.AgentTurn = "chat", &core.AgentTurn{Card: true, Director: true, Made: "用户说的图就是这个项目里刚做好的 @图片2。系统已自动加进项目素材，不用让用户上传。"}
	got, err := d.chat.Generate(t.Context(), j)
	if err != nil || core.PlanKind(got) != "video" || len(d.model.asked) != 1 {
		t.Fatal(got, err, len(d.model.asked))
	}
	if told := lastAsked(d.model); !strings.Contains(told, "最近一次改原片用的是复刻模式（已完成）") || !strings.Contains(told, "图片2（用户说的就是它）") || !strings.Contains(told, "刚做好的 @图片2") {
		t.Fatal(told)
	}
	d = directedOf(t, "好的，接着拍。") // tapped on a finished work
	j = d.ask("接着拍")
	j.Input.Model, j.Input.About, j.Input.AgentTurn = "chat", "oldvideo", &core.AgentTurn{Card: true, Director: true}
	if _, err := d.chat.Generate(t.Context(), j); d.model.asked[0]["tools"] != nil {
		t.Fatal("not left to the way that knows it", err)
	}
}
