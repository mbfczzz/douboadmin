package provider

import (
	"testing"
)

// 继续生成, 下一个镜头… are said of the plan on the screen: it is no next part
// of a drama, and no video made before is watched or cut for it.
func TestAPlanOnTheScreenIsWhatIsGoneOnWith(t *testing.T) {
	for _, q := range []string{"只用图片，继续生成", "继续生成，时长改成10秒", "继续做，把猫换成狗", "下一个镜头改成特写", "下一个视频做什么好", "继续写", "接着写"} {
		d := filmProjectOf(t)
		first := d.make(0, "一只猫在窗台上看雨。")
		d.reads[first] = reading("")
		d.save(d.reelAsk("再做一条小狗在海边奔跑的视频"), "好的。\n"+memoryPlan("小狗在海边奔跑。"))
		if s := filmStep(projectTurn(t.Context(), d, d.reelAsk(q), true)); s != nil || len(d.cut)+len(d.seen) > 0 {
			t.Errorf("%s: %+v, cut %v, seen %v", q, s, d.cut, d.seen)
		}
	}
}

// Right after a video was made the same words go on from it; after talk of
// something else, or after a generation that failed, they do not reach back
// for an older one.
func TestOnlyAVideoJustMadeIsGoneOnFromByPlainWords(t *testing.T) {
	d := filmProjectOf(t)
	first := d.make(0, "一只猫在窗台上看雨。")
	d.reads[first] = reading("")
	if s := filmStep(projectTurn(t.Context(), d, d.reelAsk("继续生成"), true)); s == nil || s.Part != 2 || s.From != first {
		t.Fatalf("just made: %+v", s)
	}
	d = filmProjectOf(t)
	first = d.make(0, "一只猫在窗台上看雨。")
	d.reads[first] = reading("")
	d.save(d.reelAsk("这个模型一次最长能生成多少秒"), "最长 30 秒。")
	for _, q := range []string{"继续生成，时长改成10秒", "继续写", "继续"} {
		if s := filmStep(projectTurn(t.Context(), d, d.reelAsk(q), true)); s != nil || len(d.cut)+len(d.seen) > 0 {
			t.Errorf("after other talk, %s: %+v", q, s)
		}
	}
	d = filmProjectOf(t)
	first = d.make(0, "一只猫在窗台上看雨。")
	d.reads[first] = reading("")
	d.fails("小狗在海边奔跑。", "video")
	for _, q := range []string{"继续", "继续吧", "然后呢", "继续生成"} {
		if s := filmStep(projectTurn(t.Context(), d, d.reelAsk(q), true)); s != nil || len(d.cut)+len(d.seen) > 0 {
			t.Errorf("after one that failed, %s: %+v, cut %v, seen %v", q, s, d.cut, d.seen)
		}
	}
	// Named, the older one is still gone on from.
	if s := filmStep(projectTurn(t.Context(), d, d.reelAsk("接着刚才的视频拍"), true)); s == nil || s.From != first {
		t.Errorf("named: %+v", s)
	}
}
