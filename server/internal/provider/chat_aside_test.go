package provider

import (
	"doubo/server/internal/core"
	"slices"
	"strings"
	"testing"
)

// Between two parts of a drama the user makes something else in the project.

func (d *drama) swapAsk(q string, assets ...string) core.Job {
	j := d.reelAsk(q, assets...)
	j.Input.AgentTurn.Editors, j.Input.AgentTurn.EditVideos = []string{"Seedance 编辑"}, []string{"视频1", "视频2"}
	return j
}

// waiting is a drama whose second part's plan is on the screen.
func waitingPart(t *testing.T) (*drama, string) {
	d := filmProjectOf(t)
	first := d.begin()
	d.reads[first] = reading("")
	ask := d.reelAsk("接着拍")
	d.save(ask, markedPlan(t.Context(), d, projectTurn(t.Context(), d, ask, true), filmPlan(map[string]any{"title": "追赶", "prompt": "她冲进雨里，追上出租车。"})))
	return d, first
}

const swapAnswer = "好的。\n```plan\n" + `{"kind":"video","title":"换女主","prompt":"参考@视频2，女主主体替换为@图片2。镜头1，0-4秒她走进咖啡店；镜头2，4-10秒坐下。","shots":[{"time":"0-4秒","scene":"走进咖啡店"},{"time":"4-10秒","scene":"坐下"}],"editVideo":"@视频2","faceReplacement":{"videoMode":"motion","faces":[{"role":"女主","image":"@图片2"}]},"duration":10,"ratio":"16:9","resolution":"720p"}` + "\n```"

// What a finished video's card says is of that video, whichever plan waits.
func TestACardsWordsAreOfItsVideo(t *testing.T) {
	d, first := waitingPart(t)
	for _, q := range []string{"看完这条视频，写一段贴合画面的旁白，配音并加上字幕", "看完这条视频，把重点用几处花字打在画面上", "把这条视频剪短一点，去掉拖沓、停顿和重复的地方", "看完这条视频，帮我精修成可以直接发布的成片"} {
		j := d.reelAsk(q)
		j.Input.About = first
		j = projectTurn(t.Context(), d, j, true)
		if r := reelOf(j); filmStep(j) != nil || r == nil || !r.Told || r.About != "成片1" {
			t.Errorf("%s: %+v %+v", q, filmStep(j), r)
		}
	}
	// Typed, they change the plan that waits; and 接着拍 goes on from the one tapped.
	if j := projectTurn(t.Context(), d, d.reelAsk("节奏再快一点"), true); filmStep(j) == nil || reelOf(j) != nil {
		t.Errorf("%+v", reelOf(j))
	}
	j := d.reelAsk("接着这条视频往下拍")
	j.Input.About = first
	if s := filmStep(projectTurn(t.Context(), d, j, true)); s == nil || s.Part != 2 || s.From != first {
		t.Errorf("%+v", s)
	}
}

func TestAVideoOfTheUsersBesideADrama(t *testing.T) {
	d, first := waitingPart(t)
	ask := d.swapAsk("我想把@视频2 的女主替换为@图片2", "source", "actor")
	j := projectTurn(t.Context(), d, ask, true)
	if system, note := d.told(j); filmStep(j) != nil || strings.Contains(system, "【连续剧情】") || strings.Contains(note, "本轮是第") || !strings.Contains(system, "【本轮") {
		t.Fatal(system, note)
	}
	body := map[string]any{"messages": []any{map[string]any{"role": "user", "content": "q"}}}
	if err := chatHistory(t.Context(), d, j, body, nil); err != nil || len(body["messages"].([]any)) != 2 {
		t.Fatal("the drama's turns are none of this work's", err)
	}
	d.save(ask, "图片2 不是人物照，请重新上传一张正脸照。告诉我是替换哪位？\n\n接下来：女主是深色长发的那个｜还是替换别人")
	for _, q := range []string{"女主是深色长发的那个", "用图片1 里她的正脸试试", "下一步", "继续", "就这样出方案", "可以", "换成图片1", "时长8秒就行"} {
		j := projectTurn(t.Context(), d, d.swapAsk(q), true)
		if _, note := d.told(j); filmStep(j) != nil || strings.Contains(note, "本轮是第") || !strings.Contains(note, "接着拍") {
			t.Errorf("%s: %+v %s", q, filmStep(j), note)
		}
	}
	// Its plan keeps its own length and shape, not the drama's 30 seconds.
	ask = d.swapAsk("将@视频2 中的女主替换为@图片2 这张图", "source", "actor")
	answer := markedPlan(t.Context(), d, projectTurn(t.Context(), d, ask, true), swapAnswer)
	for _, want := range []string{`"duration":10`, `"ratio":"16:9"`, `"editMode":true`, "@视频2中的女主主体替换为@图片2中的人物"} {
		if !strings.Contains(answer, want) {
			t.Errorf("no %s: %s", want, answer)
		}
	}
	if strings.Contains(answer, `"part"`) || strings.Contains(answer, `"film"`) {
		t.Error(answer)
	}
	d.save(ask, answer)
	d.save(d.swapAsk("戴墨镜"), answer)
	for _, q := range []string{"接着拍", "第2段台词改短一点", "回到短剧"} {
		j := projectTurn(t.Context(), d, d.swapAsk(q), true)
		if s := filmStep(j); s == nil || s.Part != 2 || s.From != first || !strings.Contains(d.request(j), "雨夜来电") {
			t.Errorf("%s: %+v", q, s)
		}
	}
	// The drama goes on as if nothing had been between.
	ask = d.swapAsk("接着拍")
	answer = markedPlan(t.Context(), d, projectTurn(t.Context(), d, ask, true), filmPlan(map[string]any{"title": "追赶", "prompt": "她冲进雨里，追上出租车。"}))
	if !strings.Contains(answer, `"part":2`) || !strings.Contains(answer, `"ratio":"9:16"`) || strings.Contains(answer, "视频2") {
		t.Fatal(answer)
	}
}

// An advertisement asked for while a part waits is planned as one, though
// the model was told of the drama; so is one it takes for the next part's.
func TestAPlanOfItsOwnBesideADrama(t *testing.T) {
	d, _ := waitingPart(t)
	advert := strings.Replace(memoryPlan("一杯奶茶在桌上，镜头缓缓推近。"), `"duration":15`, `"duration":5`, 1)
	ask := d.reelAsk("改成给奶茶做一条广告")
	answer := markedPlan(t.Context(), d, projectTurn(t.Context(), d, ask, true), "好的。\n"+strings.Replace(advert, `"title":"猫吃粮"`, `"title":"奶茶广告"`, 1))
	if !planBlock.MatchString(answer) {
		t.Fatal(answer)
	}
	// The outline model answered with a part of the drama after all.
	d.save(d.reelAsk("另做一条奶茶广告"), "好的。\n"+advert)
	part := filmPlan(map[string]any{"title": "追赶", "prompt": "她冲进雨里，追上出租车。", "part": 2})
	ask = d.reelAsk("节奏快一点")
	if answer = markedPlan(t.Context(), d, projectTurn(t.Context(), d, ask, true), part); !strings.Contains(answer, `"part":2`) || !strings.Contains(answer, "【衔接】") {
		t.Fatal(answer)
	}
}

// A mini-program that knows no drama has the project as it always had.
func TestAnOlderClientBesideADrama(t *testing.T) {
	d, _ := waitingPart(t)
	for _, q := range []string{"我想把@视频2 的女主替换为@图片2", "继续", "不要字幕"} {
		j := d.turn(q)
		if j = projectTurn(t.Context(), d, j, true); j.Input.AgentTurn != nil || strings.Contains(d.request(j), "接着拍") && q != "继续" {
			t.Errorf("%s: %s", q, d.request(j))
		}
	}
	if !slices.Contains(d.session.Assets, "source") {
		t.Fatal(d.session.Assets)
	}
}
