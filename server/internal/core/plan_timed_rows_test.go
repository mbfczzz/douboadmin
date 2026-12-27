package core

import (
	"strings"
	"testing"
)

// The four rows: each is the plan's field in a sentence, with a label of its
// own taken off and nothing else; one that tells more than words is left
// out; and the reply around them stays as the model wrote it.
func TestTheRowsOfAPlan(t *testing.T) {
	const two = "海边，@图片1 的女主。\n镜头1：她从远处走近，裙摆被风带起。\n镜头2：她停在栏杆边，回头笑。"
	told := strings.NewReplacer("镜头1：", "镜头1（00—04秒）：", "镜头2：", "镜头2（04—10秒）：").Replace(two)
	row := func(field string, value any) string {
		plan := map[string]any{"kind": "video", "title": "猫&狗 <日常>", "prompt": two, "shots": []map[string]string{{"time": "0-4秒", "scene": "走近"}, {"time": "4-10秒", "scene": "回头"}}, field: value}
		reply := timedOf(strings.NewReplacer(`\u0026`, "&", `\u003c`, "<", `\u003e`, ">").Replace(timedReply(plan))) // as a model writes "&"
		if !strings.Contains(reply, `"title":"猫&狗 <日常>"`) || timedOf(reply) != reply {
			t.Errorf("%s %v: the reply is\n%s", field, value, reply)
		}
		got, _ := promptOf(t, reply)
		if back, _ := promptOf(t, WithoutTimes(reply)); back != two || !strings.HasPrefix(got, told) {
			t.Errorf("%s %v:\n%s", field, value, got)
		}
		return strings.TrimPrefix(got, told)
	}
	for _, c := range []struct {
		field string
		value any
		want  string
	}{
		{"light", "逆光，落日在她身后", "\n【光线】逆光，落日在她身后。"},
		{"light", "光线：窗边柔光！", "\n【光线】窗边柔光！"},
		{"light", "【光线】 窗边柔光", "\n【光线】窗边柔光。"},
		{"light", "【暖光】为主，窗边柔光", "\n【光线】【暖光】为主，窗边柔光。"},
		{"color", "视频一开始偏冷，结尾转暖", "\n【色彩】视频一开始偏冷，结尾转暖。"},
		{"color", "色调跟@图片1一致", "\n【色彩】色调跟@图片1一致。"},
		{"camera", []string{"镜头1：低机位跟拍；", "镜头2：固定近景"}, "\n【运镜】镜头1：低机位跟拍；镜头2：固定近景。"},
		{"camera", "0-4秒远景跟拍；4-10秒固定", "\n【运镜】0-4秒远景跟拍；4-10秒固定。"},
		{"join", "风声贯穿两镜，\n结尾停在笑脸上", "\n【衔接】风声贯穿两镜， 结尾停在笑脸上。"},
		// As the prompt skills have them told: a light by its source and shadow,
		// colours by what they lie on, each shot's move to where it stops, what
		// carries a cut over.
		{"light", "主光是左后方的落日，暖色硬光，明暗反差大，影子朝镜头拉长", "\n【光线】主光是左后方的落日，暖色硬光，明暗反差大，影子朝镜头拉长。"},
		{"color", "海面的灰蓝为主，木栈道的浅棕为辅，红裙是唯一的亮色，肤色自然", "\n【色彩】海面的灰蓝为主，木栈道的浅棕为辅，红裙是唯一的亮色，肤色自然。"},
		{"camera", "镜头1全景起，慢速跟拍，停在中景；镜头2近景固定", "\n【运镜】镜头1全景起，慢速跟拍，停在中景；镜头2近景固定。"},
		{"join", "镜头1迈步的动作切到镜头2停步，人物始终在画面左侧、面朝右，结尾停在笑脸上", "\n【衔接】镜头1迈步的动作切到镜头2停步，人物始终在画面左侧、面朝右，结尾停在笑脸上。"},
		// Longer than a row may be: cut where a phrase ends.
		{"camera", strings.Repeat("镜头慢慢推近，", 100), "\n【运镜】" + strings.Repeat("镜头慢慢推近，", 84) + "镜头慢慢推近。"},
		{"camera", strings.Repeat("镜头慢慢推近", 101), ""},
		// Seconds that are no length of a video to the create page, and some
		// that are: it would ask whether to make one so long.
		{"camera", "推到近景停1秒", "\n【运镜】推到近景停1秒。"}, {"light", "第3秒广告牌亮起", "\n【光线】第3秒广告牌亮起。"}, {"light", "0-4秒广告牌未亮", "\n【光线】0-4秒广告牌未亮。"},
		{"camera", "停2秒后切到广告牌", ""}, {"join", "最后做 3 秒定格", ""}, {"light", "全片时长约8秒，光线不变", ""},
		// More than words: a material that the prompt does not name, seconds
		// beyond the film, an original to edit, a first frame, a number.
		{"color", "色调跟@图片2一致", ""}, {"color", "编辑@图片1的色调，整体压暗", ""}, {"camera", "0-12秒一直手持", ""}, {"camera", "一镜到底手持跟拍", ""},
		{"join", "以@图片1为首帧接着演", ""}, {"join", "结尾定格在@图片1上", ""}, {"light", 3, ""}, {"light", map[string]string{"a": "逆光"}, ""}, {"light", "  ", ""},
	} {
		if got := row(c.field, c.value); got != c.want {
			t.Errorf("%s %v: %q", c.field, c.value, got)
		}
	}
	// A prompt that ends with a line break is told the same twice, and
	// comes off as it was written but for that break.
	plan := map[string]any{"kind": "video", "prompt": two + "\n\n", "shots": []map[string]string{{"time": "0-4秒", "scene": "走近"}, {"time": "4-10秒", "scene": "回头"}}, "light": "逆光"}
	once := timedOf(timedReply(plan))
	if got, _ := promptOf(t, once); got != told+"\n【光线】逆光。" || timedOf(once) != once {
		t.Errorf("a prompt that ends with a line break:\n%q", got)
	} else if back, _ := promptOf(t, WithoutTimes(once)); back != two {
		t.Errorf("…taken off:\n%q", back)
	}
	delete(plan, "light")
	plan["shots"] = nil
	if reply := timedReply(plan); timedOf(reply) != reply {
		t.Error("a prompt with nothing to tell was touched")
	}
}
