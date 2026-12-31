package core

import (
	"slices"
	"strings"
	"testing"
)

// A picture of one shot goes with what that shot was changed to; one that a
// plan forgot is back in its shot. No half sentence stands behind the prompt.
func TestAPictureGoesWithItsShot(t *testing.T) {
	const last = "【主体】老王（@图片2）：黑色厨师长服。\n镜头1：老王站在吧台前拱手。\n镜头2：硬切@图片5的金属漏盆，鸡块滑落。\n镜头3：老王把鸡端上圆桌。"
	have := func(prompt string) AgentMemory {
		return AgentMemory{Draft: MemoryWork{JobID: "d", Kind: "video", Prompt: prompt}, Files: map[string]string{"图片2": "a", "图片5": "b"}}
	}
	for q, want := range map[string]string{
		"把4-9秒改成宣传一排柴火炉灶里炖着鸡，文案也跟着改": "【主体】老王（@图片2）：黑色厨师长服。\n镜头1：老王站在吧台前拱手。\n镜头2：一排柴火炉灶并排燃着。\n镜头3：老王把鸡端上圆桌。",
		"节奏紧凑一点": "【主体】老王（@图片2）：黑色厨师长服。\n镜头1：老王站在吧台前拱手。\n镜头2：一排柴火炉灶并排燃着。画面参考@图片5。\n镜头3：老王把鸡端上圆桌。",
	} {
		p := facePlan{Prompt: "【主体】老王（@图片2）：黑色厨师长服。\n镜头1：老王站在吧台前拱手。\n镜头2：一排柴火炉灶并排燃着。\n镜头3：老王把鸡端上圆桌。"}
		if issue := have(last).keepPictures(&p, q, true); issue != "" || p.Prompt != want {
			t.Errorf("%s: %s\n%s", q, issue, p.Prompt)
		}
	}
	// In each of its shots, and a word on the captions or the length takes none away.
	const twice = "@图片2为主播。\n镜头1：主播走进店里。\n镜头2：她手里拿着@图片5的洗脸巾。\n镜头3：最后举起@图片5的包装。"
	for _, q := range []string{"节奏快一点", "不要字幕", "改成10秒", "不要口播"} {
		p := facePlan{Prompt: "@图片2为主播。\n镜头1：主播走进店里。\n镜头2：主播拿着洗脸巾。\n镜头3：主播举起包装。"}
		if have(twice).keepPictures(&p, q, true); strings.Count(p.Prompt, "画面参考@图片5。") != 2 {
			t.Errorf("%s: %s", q, p.Prompt)
		}
	}
	// A new opening moves the shots: it goes where the same is seen.
	moved := facePlan{Prompt: "@图片2为主播。\n镜头1：清晨的街口，门头亮灯。\n镜头2：主播走进店里。\n镜头3：她手里拿着洗脸巾。\n镜头4：主播挥手。"}
	if have("@图片2为主播。\n镜头1：主播走进店里。\n镜头2：她手里拿着@图片5的洗脸巾。\n镜头3：主播挥手。").keepPictures(&moved, "加一个开场", true); !strings.Contains(moved.Prompt, "她手里拿着洗脸巾。画面参考@图片5。") {
		t.Error(moved.Prompt)
	}
	// All others now: a word on the pace leaves the product in the film, a new script does not.
	other := "@图片2为主播。\n镜头1：清晨的街口，门头亮灯。\n镜头2：雨后的屋檐滴水。\n镜头3：主播撑伞走过。\n镜头4：猫跳上窗台。"
	for q, back := range map[string]bool{"节奏快一点": true, "换成下面这个脚本\n女：你怎么才来？\n男：路上堵车了，等很久了吧？\n以上是台词": false} {
		p := facePlan{Prompt: other}
		if have(twice).keepPictures(&p, q, true); strings.Contains(p.Prompt, "用到@图片5的洗脸巾。") != back || !back && p.Prompt != other {
			t.Errorf("%s: %s", q, p.Prompt)
		}
	}
	// Whose a picture is in a list of several is said by name, and pictures of a
	// new set, by whatever name the user has them, bring none of the old back.
	both := "老板（@图片2）、员工（@图片5）一起出镜。\n镜头1：两人站在门口。\n镜头2：两人坐下。"
	p := facePlan{Prompt: "老板和员工一起出镜。\n镜头1：两人站在门口。\n镜头2：两人坐下。"}
	if have(both).keepPictures(&p, "节奏紧凑一点", true); !strings.HasSuffix(p.Prompt, "老板参考@图片2。\n员工参考@图片5。") {
		t.Error(p.Prompt)
	}
	p = facePlan{Prompt: "老板（@图片13）和员工（@图片14）出镜。"}
	if issue := have(both).keepPictures(&p, "图13的人物是老板，图14是员工，做一条30秒的宣传片", true); issue != "" || strings.Contains(p.Prompt, "@图片2") {
		t.Error(issue, p.Prompt)
	}
}

// Three new pictures were named with their use, the answer brought no plan, and the next
// one has the place described but not its picture: it is there by the use it was given,
// and nothing of the film before comes back.
func TestANewSetHasAllOfItsPictures(t *testing.T) {
	names := map[string]string{"a": "图片1", "b": "图片2", "c": "图片3", "d": "图片4", "e": "图片5"}
	chat := func(id, prompt, reply string, assets ...string) Job {
		return Job{ID: id, Status: "succeeded", Input: JobInput{Kind: "chat", Purpose: "agent", Prompt: prompt, Assets: assets}, Result: reply}
	}
	plan := func(prompt string) string {
		return "好的。\n```plan\n" + string(Data(map[string]any{"kind": "video", "title": "连问", "prompt": prompt, "duration": 15})) + "\n```"
	}
	var m AgentMemory
	m.Observe(chat("1", "图片1的头像穿图片2的衣服，说：“改天请你吃饭。”", plan("长相参考@图片1，衣服参考@图片2。\n镜头1：她说：“改天请你吃饭。”"), "a", "b"), names)
	m.Observe(chat("2", "图片3的头像穿图片4的衣服在图片5的场景，说：“改天请你吃饭。”", "这次换成图片3的脸、图片4的衣服和图片5的林间小路。", "c", "d", "e"), names)
	have := map[string]bool{"图片1": true, "图片2": true, "图片3": true, "图片4": true, "图片5": true}
	in := JobInput{Kind: "chat", Purpose: "agent", Prompt: "帮我生成视频"}
	turn := m.ForTurn(in, names)
	got := turn.PrepareVideoPlan(turn.RestorePlan(plan("长相参考@图片3，衣服参考@图片4，她站在林间小路上。\n镜头1：她说：“改天请你吃饭。”"), in, in.Prompt), in.Prompt, have)
	if !strings.Contains(got, "场景以@图片5为准。") || strings.Contains(got, "@图片1") || strings.Contains(got, "@图片2") {
		t.Error(got)
	}
	for said, want := range map[string]string{"在@图片5的场景里": "场景以@图片5为准。", "@图片5是门头": "门头参考@图片5。", "用@图片5里的衣服": "服装参考@图片5。", "@图片5的头": "人物长相参考@图片5。", "@图片5怎么样": ""} {
		if got := (AgentMemory{Wish: RecastWish{Said: said}}).takenFor("图片5"); got != strings.Replace(want, "服装", "衣服", 1) {
			t.Errorf("%s: %q", said, got)
		}
	}
}

// What a revision forgot is never dropped without a word: a row that has several goes
// back whole, and a picture of which nobody said what it shows is in the film all the same.
func TestAForgottenPictureComesBack(t *testing.T) {
	files := map[string]string{"图片1": "a", "图片2": "b", "图片3": "c", "图片4": "d"}
	for last, want := range map[string]string{
		"主理人的长相以@图片1、@图片2为准，酒瓶和礼盒以@图片3、@图片4为准。\n镜头1：主理人举起酒瓶。\n镜头2：礼盒特写。": "主理人的长相以@图片1、@图片2为准。\n酒瓶和礼盒以@图片3、@图片4为准。",
		"主理人（@图片1、@图片2），酒瓶@图片3和礼盒@图片4。\n镜头1：主理人举起酒瓶。\n镜头2：礼盒特写。":         "@图片2",
	} {
		m := AgentMemory{Draft: MemoryWork{JobID: "d", Kind: "video", Prompt: last}, Files: files}
		for _, q := range []string{"节奏快一点", "改成10秒"} {
			p := facePlan{Prompt: "镜头1：主理人举起酒瓶。\n镜头2：礼盒特写。"}
			if issue := m.keepPictures(&p, q, false); issue != "" || !strings.Contains(p.Prompt, want) || len(slices.Compact(slices.Sorted(slices.Values(pictureRefs(p.Prompt))))) != 4 {
				t.Errorf("%s: %s", q, p.Prompt)
			}
		}
	}
	// by what it was a reference for, not as "用到", and none twice
	last := "镜头1：柜子立在白底前，机柜外观严格参照@图片4。\n镜头2：充电宝滑出，产品正面严格参照@图片3。\n镜头3：手机页面严格参照@图片1 和 @图片2。"
	p := facePlan{Prompt: "镜头1：清晨的街口，行人匆匆。\n镜头2：她低头看了一眼时间。"}
	m := AgentMemory{Draft: MemoryWork{JobID: "d", Kind: "video", Prompt: last}, Files: files}
	if m.keepPictures(&p, "再高级一点", false); !strings.Contains(p.Prompt, "机柜外观严格参照@图片4。") || !strings.Contains(p.Prompt, "产品正面严格参照@图片3。") || strings.Count(p.Prompt, "@图片2") != 1 || strings.Count(p.Prompt, "@图片1") != 1 {
		t.Error(p.Prompt)
	}
}
