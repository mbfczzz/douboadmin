package core

import (
	"strings"
	"testing"
)

// The mark on the original ("某某舞蹈") is not said by anybody: a model tells what it
// reads there for a line, and the film had a voice say it.
func TestTheOriginalsMarkIsNotSaid(t *testing.T) {
	sound := func(q, note string) string {
		reply := "好的。\n```plan\n" + string(Data(map[string]any{"kind": "video", "duration": 10, "title": "x", "editVideo": "@视频1", "editNotes": note, "prompt": "参考@视频1，女主换成@图片1。", "shots": []any{},
			"faceReplacement": map[string]any{"videoMode": "motion", "faces": []any{map[string]any{"role": "女主", "image": "@图片1"}}}})) + "\n```"
		return planWork(Job{ID: "x", Result: PrepareAgentVideoPlan(reply, q, map[string]bool{"视频1": true, "图片1": true})}).Prompt
	}
	for _, q := range strings.Split("女主换成图片1|女主换成图片1，声音和原片一样|女主换成图片1，文案和动作都不变|女主换成图片1，去掉左下角的水印|女主换成图片1，字幕去掉", "|") {
		if got := sound(q, "台词：“晨光舞蹈”"); strings.Contains(got, "晨光舞蹈") {
			t.Errorf("%s: %s", q, got)
		}
	}
	for q, note := range map[string]string{
		"女主换成图片1，台词改成热情一点的": "台词：“欢迎欢迎，里面请”", "女主换成图片1，让她说一句欢迎词": "台词：“欢迎光临”",
		"女主换成图片1，加一句旁白": "旁白：“欢迎光临”", "女主换成图片1，台词：“欢迎光临”": "台词：“欢迎光临”",
	} {
		if got := sound(q, note); !strings.Contains(got, "欢迎") {
			t.Errorf("%s: not said: %s", q, got)
		}
	}
}

// A film with a set of pictures of its own takes none of the one before.
func TestAnotherFilmHasItsOwnPictures(t *testing.T) {
	m := AgentMemory{Files: map[string]string{}}
	for _, n := range strings.Split("1 2 3 4 5 6", " ") {
		m.Files["图片"+n] = "f" + n
	}
	m.Confirmed = MemoryWork{JobID: "a", Kind: "video", Title: "晨练", Prompt: "女主长相参考@图片1，外套参考@图片2。背景是@图片3的公园。\n镜头1：她压腿，硬切@图片4的石凳。\n镜头2：她起身。"}
	p := facePlan{Kind: "video", Prompt: "男主长相参考@图片5，背景是@图片6的厨房。\n镜头1：他切菜。"}
	if note := m.keepPictures(&p, "做一条厨房的", false); note != "" || strings.Contains(p.Prompt, "图片1") || strings.Contains(p.Prompt, "图片4") {
		t.Errorf("%q\n%s", note, p.Prompt)
	}
	// One of its own is no set: "人物用上一版的" lost the person.
	p = facePlan{Kind: "video", Prompt: "人物以@图片5为准：@图片5中的女性，@图片5的裙子。\n镜头1：她低头。"}
	if m.keepPictures(&p, "人物用上边生成的", false); !strings.Contains(p.Prompt, "女主长相参考@图片1") {
		t.Error(p.Prompt)
	}
	// One lost of the same film comes back, for what it was, not for what happens in a shot.
	p = facePlan{Kind: "video", Prompt: "女主长相参考@图片1。背景是@图片3的公园。\n镜头1：她压腿。\n镜头2：她起身。"}
	if m.keepPictures(&p, "动作慢一点", false); !strings.Contains(p.Prompt, "外套参考@图片2") || strings.Contains(p.Prompt, "\n硬切") {
		t.Error(p.Prompt)
	}
}

// A line the model noted is said where the message asks for something that is not seen,
// in any words. One that only the original's picture has is not.
func TestALineIsSaidForWhatIsNotSeen(t *testing.T) {
	for q, want := range map[string]bool{
		"，让大家来店里吃": true, "，结尾喊大家下单": true, "，跟粉丝互动一下": true, "，打个广告": true, "，告诉大家今天打八折": true, "，提醒大家早点来": true,
		"": false, "，背景换成海边": false, "，画质清晰一点": false, "，衣服不变": false, "，不要字幕": false, "，时长15秒": false,
	} {
		if got := strings.Contains(swapRow("把视频里的女主换成图片1"+q, "台词：“来店里吃吧”", "【声音】"), "来店里吃吧"); got != want {
			t.Errorf("%s: %v", q, got)
		}
	}
}
