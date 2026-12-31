package core

import (
	"strings"
	"testing"
)

// Who asks for pictures to be put into a film with a 文案 wants the film, and a
// script alone is made into one by a tap.
func TestAScriptForAFilmLeadsToTheFilm(t *testing.T) {
	for q, text := range map[string]bool{
		"图1是老板，把图2图3放到视频里，给我一条30秒带剧情的文案": false, "把图片2的沙发加到视频里，写个文案": false,
		"给图7图8的家具做宣传，给我一个30秒带剧情的文案": true, "给我写一段提示词，把图片1放到视频里": true, "给我三个标题": true,
	} {
		if AgentTextOnly(q) != text {
			t.Error(q)
		}
	}
	script := strings.Repeat("镜头一，老板走进展厅，指着沙发开口说话。", 8)
	for q, offers := range map[string]bool{"给图7图8的家具做宣传，给我一个30秒带剧情的文案": true, "帮我写一个探店的脚本": true, "给我写一条发布文案": false, "给我三个标题": false, "帮我写一个口播稿，先不生成视频": false, "做一条视频": false} {
		if got := OfferFilm(script, q); strings.HasSuffix(got, "接下来：按这个文案生成视频") != offers {
			t.Errorf("%s: %s", q, got[max(0, len(got)-60):])
		}
	}
	const own = "\n\n接下来：按这个生成一条｜改短一点"
	if got := OfferFilm(script+own, "帮我写一个探店的脚本"); got != script+own {
		t.Error("offered twice:", got[len(script):])
	}
	if got := OfferFilm(script+"\n\n接下来：改短一点｜换成方言", "帮我写一个探店的脚本"); !strings.HasSuffix(got, "接下来：按这个文案生成视频｜改短一点｜换成方言") {
		t.Error(got[len(script):])
	}
}

// An original copied as it is with the user's own people in it is a swap.
func TestACopyWithOnesOwnPeopleIsASwap(t *testing.T) {
	for q, want := range map[string]bool{
		"把视频1的内容原样做过来，男角色用图片1，女角色用图片2": true, "视频1一模一样照着来，主角是图片1": true, "原样复刻不做任何修改，人物用我的照片": true,
		"人物用图片2，服装用图片3，口播内容用视频10": false, "视频1的动作原样保留": false, "把视频1的内容原样做过来": false,
	} {
		if AgentFaceIntent(q, true) != want {
			t.Error(q)
		}
	}
}

// Slips of an input method.
func TestSlipsOfTypingAreReadAsMeant(t *testing.T) {
	for q, want := range map[string]string{"口型琢字对齐": "口型逐字对齐", "不要字目": "不要字幕", "不添加子幕，": "不添加字幕，", "今年数字目标完成": "今年数字目标完成", "加字目标题": "加字目标题", "雕琢字体": "雕琢字体"} {
		if got := wellTyped(q); got != want {
			t.Errorf("%s: %s", q, got)
		}
	}
}
