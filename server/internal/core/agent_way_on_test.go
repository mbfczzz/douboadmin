package core

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Every reason a plan is held back for comes with what to say next. The words
// each is told by are looked up in the code that says it, so a reason put
// another way is noticed here.
func TestEveryReasonHasItsWayOn(t *testing.T) {
	code := ""
	for _, dir := range []string{".", "../provider"} {
		files, _ := filepath.Glob(filepath.Join(dir, "*.go"))
		for _, name := range files {
			if body, err := os.ReadFile(name); err == nil && !strings.HasSuffix(name, "_test.go") {
				code += string(body)
			}
		}
	}
	pictures, videos := []string{"图片2", "图片1", "图片3"}, []string{"视频2"}
	for _, x := range []struct{ reason, told, card, before string }{ // before: for a client that cannot pick a file
		{"要改的是哪一段视频？说一下编号就行，比如「视频2」。", "要改的是哪一段视频？", "就用@视频2｜上传要用的视频", "就用@视频2"},
		{"要参考的是哪一段视频？说一下编号就行，比如「视频2」。", "要参考的是哪一段视频？", "就用@视频2｜上传要用的视频", "就用@视频2"},
		{"图片3给谁用：女主还是男主？", "给谁用：", "女主换成@图片3｜男主换成@图片3", ""},
		{"你这次只发了图片2，方案里却还用到了图片1。只用这一张，还是两张都用？", "你这次只发了", "只用@图片2，重新出方案｜两张图都用上", ""},
		{"@图片1 是一张人物照片，方案却把它当成了奶茶。请补充奶茶的图片，或告诉我这张照片的用途，我再重新出方案。", " 是一张人物照片，方案却把它当成了", "@图片1就是奶茶｜用@图片1里的人出镜", ""},
		{"@图片1 是一张商品图，方案却把它当成了人物。请补充人物照片，或告诉我这张图的用途，我再重新出方案。", " 是一张商品图，方案却把它当成了人物。", "@图片1里就是要出镜的人｜把@图片1当商品用", ""},
		{"@图片1 看起来是商品图，方案却把它当成了「女主」。这张图用在哪里？", "，方案却把它当成了「", "@图片1就是女主｜重新安排@图片1的用途", ""},
		{"@图片1 没法当配乐用。要用在哪里？", " 没法当", "重新安排@图片1的用途｜不用@图片1了", ""},
		{swapOrStay("男主").Error(), "要换成照片里的人，又说了保留原样。", "把男主换掉，重新出方案｜男主不换，重新出方案", ""},
		{"你说要换的是「男主」，现在换的却是「女主」。", "你说要换的是「", "只换男主，重新出方案", ""},
		{"你说只换「店员、顾客」，现在换的人却对不上。", "你说只换「", "只换店员、顾客，重新出方案", ""},
		{"按你说的顺序，「男主」该用@图片3，现在用的却不是。", "按你说的顺序，「", "男主换成@图片3，重新出方案", ""},
		{"还差「男主」的照片。用哪一张？", "」的照片。用哪一张？", "男主换成@图片2｜男主换成@图片1｜上传一张正脸照", "男主换成@图片2｜男主换成@图片1"},
		{"「店员」对上了两张不同的照片。用哪一张？", "」对上了两张不同的照片。", "店员换成@图片2｜店员换成@图片1｜上传一张正脸照", "店员换成@图片2｜店员换成@图片1"},
		{otherPhoto, "你说的照片和现在用的不是同一张。用哪一张？", "女主换成@图片2｜女主换成@图片1｜上传一张正脸照", "女主换成@图片2｜女主换成@图片1"},
		{"没看清要换的是谁。说一下「谁换成哪张图」就行，比如「女主换成@图片1」。", "没看清要换的是谁。", "女主换成@图片2｜女主换成@图片1｜上传一张正脸照", "女主换成@图片2｜女主换成@图片1"},
		{"上次没换成功，这版还带着原片，做出来可能又是原来的人。改成只用人物照片和文字分镜重拍，还是继续用原视频做？", "上次没换成功，这版还带着原片", "按纯文字分镜重写｜还是用原视频做", ""},
		{"@图片1你说是给女主用的，方案里却当成了场景。按哪个来？", "你说是给", "@图片1就是女主，重新出方案｜@图片1改用作场景", ""},
		{"女主本来用的是图片2，这版却用了图片1。用哪个？", "本来用的是", "女主用@图片2｜女主改用@图片1", ""},
		{"你选了图片1，这版方案却没用上，需要补上。", "你选了", "把@图片1用上，重新出方案", ""},
		{"@图片1 只在台词或文字里提到了。要把它当参考素材用，还是只当文字？", " 只在台词或文字里提到了。", "当参考素材用｜只保留文字", ""},
		{"你说过不用视频1，这版却还用着，需要去掉。", "你说过不用", "去掉它，重新出方案｜还是用@视频1", ""},
		{"你说过不用这类素材，这版却还用了视频1，需要去掉。", "你说过不用这类素材，这版却还用了", "去掉它，重新出方案｜还是用@视频1", ""},
		{"上一版的音频1还没说清用途：是配乐、口播，还是声音参考？", "还没说清用途：是配乐、口播，还是声音参考？", "@音频1继续用作配乐｜不用@音频1了", ""},
		{"你说了只用文字分镜，这版却还带着原视频，需要重写一版。", "你说了只用文字分镜", "按纯文字分镜重写｜还是用原视频做", ""},
		{planTooLong, "方案太长了", "精简一下，重新出方案", ""},
		{"这版换掉了上一版用的图片。要沿用上一版的，还是用新的？", "这版换掉了上一版用的图片。", "沿用上一版的图片，重新出方案｜就用新的图片", ""},
		{"这版用错了素材，需要照上一版的重新出。", "需要照上一版的重新出。", "沿用上一版的素材重新出方案", ""},
		{missingPortrait, "还差一张要换上去的人的清晰正脸照", "女主换成@图片2｜女主换成@图片1｜上传一张正脸照", "女主换成@图片2｜女主换成@图片1"},
		{"还差一步：要把视频里的谁换成哪张照片？比如「女主换成@图片1」。照片用清晰的正脸效果最好。", "要把视频里的谁换成哪张照片？", "女主换成@图片2｜女主换成@图片1｜上传一张正脸照", "女主换成@图片2｜女主换成@图片1"},
		{"你要的是「不要旁白」，这版却写了「旁白说」。按哪个来？", "你要的是「", "按我要求的来，重新出方案｜这样写也行，重新出方案", ""},
		{"「女主」用错了图，应该是@图片2，需要重新出一版。", "」用错了图，应该是@", planAnew, ""},
		{"项目里没有图片9，需要换成现有的素材重新出一版。", "项目里没有", "用现有的素材重新出方案", ""},
		{"这版方案没写完整，需要重新出一版。", "这版方案没写完整", planAnew, ""},
	} {
		if !strings.Contains(code, x.told) {
			t.Errorf("no longer said: %s", x.told)
		}
		if x.before == "" {
			x.before = x.card
		}
		for card, next := range map[bool]string{true: x.card, false: x.before} {
			if got := WayOn(x.reason, "把视频里的女主换掉", pictures, videos, card); got != x.reason+"\n\n接下来："+next {
				t.Errorf("card %v\n got %s\nwant …接下来：%s", card, got, next)
			}
		}
	}
	// With no file to name, only one that can pick it has a button.
	for _, reason := range []string{missingPortrait, "要改的是哪一段视频？" + sayNumber, noOriginal} {
		if got := WayOn(reason, "换人", nil, nil, false); got != reason {
			t.Error(got)
		}
		if got := WayOn(reason, "换人", nil, nil, true); !strings.Contains(got, "\n\n接下来：上传") {
			t.Error(got)
		}
	}
	if own := "要换谁？\n接下来：换女主｜换男主"; WayOn(own, "换人", pictures, videos, true) != own {
		t.Error("a second line of buttons")
	}
}

func TestWhatOnlySetsThePlan(t *testing.T) {
	for q, want := range map[string]bool{
		"换成480p": true, "竖屏，不要字幕": true, "就这样出方案": true, "时长改成8秒": true, "好的，直接生成": true, "只要横屏": true, "1080p，竖屏": true,
		"台词短一点": false, "换成480p，背景换到海边": false, "把女主换成图片2": false, "太长了": false, "": false,
	} {
		if OnlySets(q) != want {
			t.Errorf("%q: %v", q, !want)
		}
	}
}

func TestTheLineOfNextSteps(t *testing.T) {
	const reply = "换好了。\n\n接下来：换个背景｜换个发型｜换张脸"
	if said, next := CutNext(reply); said != "换好了。" || next != "\n\n接下来：换个背景｜换个发型｜换张脸" {
		t.Errorf("%q %q", said, next)
	}
	if said, next := CutNext("换好了。"); said != "换好了。" || next != "" {
		t.Errorf("%q %q", said, next)
	}
	for from, want := range map[string]string{
		reply:  "换好了。\n\n接下来：用编辑模式重试｜换个背景｜换个发型",
		"换好了。": "换好了。\n\n接下来：用编辑模式重试",
		"换好了。\n接下来：用编辑模式重试吧": "换好了。\n\n接下来：用编辑模式重试",
	} {
		if got := WithNext(from, "用编辑模式重试"); got != want {
			t.Errorf("%q", got)
		}
	}
}

func TestAPlanTakesAnothersPlace(t *testing.T) {
	plan := func(body string) string { return "```plan\n" + body + "\n```" }
	if got := WithPlan("好的。\n"+plan(`{"prompt":"新"}`)+"\n看看", "上一版\n"+plan(`{"prompt":"旧"}`)); got != "好的。\n"+plan(`{"prompt":"旧"}`)+"\n看看" {
		t.Errorf("%q", got)
	}
	for _, x := range [][2]string{{"没有方案", plan(`{"prompt":"旧"}`)}, {plan(`{"prompt":"新"}`), "没有方案"}, {plan(`{"prompt":"新"}`), plan(`{"prompt":`)}} {
		if got := WithPlan(x[0], x[1]); got != "" {
			t.Errorf("%q", got)
		}
	}
	if got := WithPrefer("好的。\n"+plan(`{"prompt":"新","prefer":"ask"}`), "ref"); !strings.Contains(got, `"prefer":"ref"`) || strings.Contains(got, "ask") {
		t.Errorf("%q", got)
	}
	for _, reply := range []string{"没有方案", plan(`{"prompt":`)} {
		if got := WithPrefer(reply, "ref"); got != reply {
			t.Errorf("%q", got)
		}
	}
}

// With no video at all there is none to choose: it is asked for.
func TestAnEditWithoutAVideo(t *testing.T) {
	for have, want := range map[string]string{"图片1": noOriginal, "视频1": "@视频1中的女主主体替换为@图片1"} {
		got := AgentMemory{Pictures: []string{"图片1"}}.PrepareVideoPlan("```plan\n"+`{"kind":"video","prompt":"她走进咖啡店。"}`+"\n```", "把视频里的女主换成@图片1"+editMark, map[string]bool{"图片1": true, have: true})
		if !strings.Contains(got, want) {
			t.Errorf("with %s: %s", have, got)
		}
	}
}
