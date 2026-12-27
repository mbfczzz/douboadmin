package core

import (
	"encoding/json"
	"strings"
	"testing"
)

// timedReply is a reply with a plan of these fields.
func timedReply(fields map[string]any) string {
	return "好的。\n```plan\n" + string(Data(fields)) + "\n```"
}

// timedOf is a reply told with its seconds and rows, as far as any plan may go.
func timedOf(reply string) string { return WithTimes(reply, nil) }

// promptOf is the prompt of a reply's plan, and its other fields.
func promptOf(t *testing.T, reply string) (string, map[string]any) {
	t.Helper()
	var fields map[string]any
	block := planFence.FindStringSubmatch(reply)
	if block == nil || json.Unmarshal([]byte(block[2]), &fields) != nil {
		t.Fatalf("no plan in\n%s", reply)
	}
	prompt, _ := fields["prompt"].(string)
	return prompt, fields
}

func shotsAt(times ...string) []map[string]string {
	rows := []map[string]string{}
	for i, time := range times {
		rows = append(rows, map[string]string{"time": time, "scene": []string{"干粮落碗", "猫耳转动", "咬起一颗", "碗停稳"}[i%4]})
	}
	return rows
}

// marked is catFilm with the seconds of its three shots.
func marked(prompt string) string {
	return strings.NewReplacer("镜头1，", "镜头1（00—02秒），", "镜头2：", "镜头2（02—05秒）：", "镜头3，", "镜头3（05—15秒），").Replace(prompt)
}

const catFilm = "竖屏自然实拍，@图片1 仅用于锁定同一只猫。\n【约束】不出现包装、字幕和水印。\n镜头1，贴着碗沿的极近特写。一粒干粮敲在陶壁上。\n\n镜头2：切到侧面近景，猫耳转向声源，承接镜头1的声音。\n镜头3，沿桌面侧移，猫咬起一颗。"

// A video plan tells in its prompt when each shot runs, behind its 镜头N and
// as the card has it, and its light, colours, camera work in rows
// at the end. Not a word of what the model wrote is changed, telling it twice
// adds nothing twice, and it comes off again whole.
func TestAPlanTellsWhenEachShotRuns(t *testing.T) {
	plan := map[string]any{"kind": "video", "title": "猫粮", "duration": 15, "prompt": catFilm, "shots": shotsAt("0-2秒", "2–5 秒", "5-15s"),
		"light": "右后方窗光掠过颗粒表面，上午的柔光", "color": "色彩：暖棕与浅灰为主，橘白是唯一的亮色。", "camera": "镜头1固定极近特写；镜头2静止；\n镜头3沿桌面短距离侧移", "join": "【衔接】落碗声带到镜头2，结尾停在碗和颗粒上"}
	got, fields := promptOf(t, timedOf(timedReply(plan)))
	want := strings.NewReplacer("镜头1，", "镜头1（00—02秒），", "镜头2：", "镜头2（02—05秒）：", "镜头3，", "镜头3（05—15秒），").Replace(catFilm) +
		"\n【光线】右后方窗光掠过颗粒表面，上午的柔光。\n【色彩】暖棕与浅灰为主，橘白是唯一的亮色。\n【运镜】镜头1固定极近特写；镜头2静止； 镜头3沿桌面短距离侧移。"
	if got != want || fields["light"] != plan["light"] || fields["title"] != "猫粮" {
		t.Fatalf("got\n%s\nwant\n%s", got, want)
	}
	once := timedOf(timedReply(plan))
	if again := timedOf(once); again != once {
		t.Errorf("told twice:\n%s", again)
	}
	// One told before still has how its shots join: that comes off as well,
	// and is not told again.
	plan["prompt"] = want + "\n【衔接】落碗声带到镜头2，结尾停在碗和颗粒上。"
	if again, _ := promptOf(t, timedOf(timedReply(plan))); again != want {
		t.Errorf("told before with its join:\n%s", again)
	} else if back, _ := promptOf(t, WithoutTimes(timedReply(plan))); back != catFilm {
		t.Errorf("told before with its join, taken off:\n%s", back)
	}
	plan["prompt"] = catFilm
	if back, fields := promptOf(t, WithoutTimes(once)); back != catFilm || fields["camera"] != plan["camera"] {
		t.Errorf("taken off again:\n%s", back)
	}
	// The seconds in the prompt are those of the card's rows, so an app that
	// adds the shots a prompt leaves out (by their seconds) adds none.
	var told, card []string
	for _, at := range memoryRange.FindAllStringSubmatchIndex(got, -1) {
		from, to := rangeAt(got, at)
		told = append(told, clock(from)+"-"+clock(to))
	}
	for _, shot := range shotsAt("0-2秒", "2–5 秒", "5-15s") {
		from, to := rangeAt(shot["time"], memoryRange.FindStringSubmatchIndex(shot["time"]))
		card = append(card, clock(from)+"-"+clock(to))
	}
	if strings.Join(told, " ") != strings.Join(card, " ") {
		t.Errorf("prompt %v, card %v", told, card)
	}
	// The prompt comes back as it was told (the user pastes it, the model
	// copies it), with other seconds: still told once, from the card.
	copied := strings.NewReplacer("镜头1，", "镜头1（00—03秒），", "镜头2：", "镜头2（03—06秒）：", "镜头3，", "镜头3（06—15秒），").Replace(catFilm) + want[strings.Index(want, "\n【光线】"):]
	plan["prompt"] = copied
	if again, _ := promptOf(t, timedOf(timedReply(plan))); again != want {
		t.Errorf("copied from the last version:\n%s", again)
	}
	// Seconds that the model writes in a form of its own are the prompt's,
	// as they always were: none is taken off, none is added.
	own := strings.NewReplacer("镜头1，", "镜头1（0-2秒），", "镜头2：", "镜头2（2-5秒）：", "镜头3，", "镜头3（5-15秒），").Replace(catFilm)
	plan["prompt"] = own
	if again, _ := promptOf(t, timedOf(timedReply(plan))); !strings.HasPrefix(again, own+"\n【光线】") || strings.Contains(again, "（00—") {
		t.Errorf("seconds of the model's own:\n%s", again)
	} else if back, _ := promptOf(t, WithoutTimes(timedOf(timedReply(plan)))); back != own {
		t.Errorf("seconds of the model's own, taken off:\n%s", back)
	}
	// Rows at its end that are not what the plan's fields tell (rewritten, or
	// with no field at all) are the model's own words: they stay where they
	// stand, are told no second time, and come off with nothing.
	own = catFilm + "\n【光线】上一版的光线。\n【衔接】上一版的衔接。"
	for _, fields := range []bool{true, false} {
		if plan["prompt"] = own; !fields {
			delete(plan, "light")
			delete(plan, "join")
		}
		told := timedOf(timedReply(plan))
		if again, _ := promptOf(t, told); again != marked(own)+"\n【色彩】暖棕与浅灰为主，橘白是唯一的亮色。\n【运镜】镜头1固定极近特写；镜头2静止； 镜头3沿桌面短距离侧移。" {
			t.Errorf("rows of the model's own:\n%s", again)
		} else if back, _ := promptOf(t, WithoutTimes(told)); back != own {
			t.Errorf("rows of the model's own, taken off:\n%s", back)
		}
	}
	// A shot begins as prompts write it: a note in brackets before the colon,
	// a bar, behind the last shot's closing quote. One that is only spoken of
	// begins none.
	plan = map[string]any{"kind": "video", "prompt": "镜头1（茶室全景）：女主推杯，说：“先存命。”镜头2｜男主前倾，承接镜头1的视线。\n镜头3 俯拍礼盒，镜头1和镜头3同一机位。", "shots": shotsAt("0-4秒", "4-8秒", "8-12秒")}
	if got, _ := promptOf(t, timedOf(timedReply(plan))); got != "镜头1（00—04秒）（茶室全景）：女主推杯，说：“先存命。”镜头2（04—08秒）｜男主前倾，承接镜头1的视线。\n镜头3（08—12秒） 俯拍礼盒，镜头1和镜头3同一机位。" {
		t.Errorf("ways to begin a shot:\n%s", got)
	}
	for name, spoken := range map[string]string{
		"a list of shots before them": "竖屏实拍。\n镜头1、镜头2都在室内，光线不变。\n镜头1：猫从门口走进来，停在碗边。\n镜头2：猫抬头看向镜头，尾巴轻轻摆动。",
		"a shot named inside another": "镜头1：她抬头看向门口，画面预留给镜头2：门把手的位置。\n镜头2：门把手缓缓转动，特写。",
	} {
		plan = map[string]any{"kind": "video", "prompt": spoken, "shots": shotsAt("0-3秒", "3-8秒")}
		if got, _ := promptOf(t, timedOf(timedReply(plan))); strings.Count(got, "秒）") != 2 || !strings.Contains(got, "\n镜头1（00—03秒）：") && !strings.HasPrefix(got, "镜头1（00—03秒）：") || !strings.Contains(got, "\n镜头2（03—08秒）：") {
			t.Errorf("%s:\n%s", name, got)
		}
	}
	// No model that takes the prompt now is lost to what is added: the seconds
	// first, then each row, as far as they fit.
	plan = map[string]any{"kind": "video", "prompt": catFilm, "shots": shotsAt("0-2秒", "2-5秒", "5-15秒"), "light": "窗光", "color": strings.Repeat("暖棕", 30), "join": "停在碗上"}
	size := len([]rune(catFilm))
	lit := marked(catFilm) + "\n【光线】窗光。"
	for room, want := range map[int]string{size: catFilm, size + 7: catFilm, size + 8: catFilm + "\n【光线】窗光。", size + 23: catFilm + "\n【光线】窗光。",
		size + 24: marked(catFilm), size + 31: marked(catFilm), size + 32: lit, size + 42: lit} {
		got, _ := promptOf(t, WithTimes(timedReply(plan), func(n int) int {
			if n != size {
				t.Errorf("asked for the room of %d characters, the prompt has %d", n, size)
			}
			return room
		}))
		if got != want {
			t.Errorf("room for %d more:\n%s", room-size, got)
		}
	}
	// 镜头一 … in Chinese numbers.
	plan = map[string]any{"kind": "video", "prompt": "镜头一：推门进来。\n镜头二：坐下。", "shots": shotsAt("0-2秒", "2-5秒")}
	if got, _ := promptOf(t, timedOf(timedReply(plan))); got != "镜头一（00—02秒）：推门进来。\n镜头二（02—05秒）：坐下。" {
		t.Errorf("Chinese numbers:\n%s", got)
	}
}

// Where the prompt numbers no shots and the card has several, they are
// listed under it with their seconds. A prompt that cannot be matched to the
// card is left alone: a single take, seconds of its own, another count of
// shots, a card without seconds.
func TestShotsOfAPromptThatNumbersNone(t *testing.T) {
	const walk = "傍晚的海边木栈道，女主从远处走近，停在栏杆边回头笑。"
	plan := map[string]any{"kind": "video", "prompt": walk, "shots": shotsAt("0-3秒", "3-8秒"), "light": "逆光"}
	if got, _ := promptOf(t, timedOf(timedReply(plan))); got != walk+"\n【时间轴】\n00—03秒｜干粮落碗\n03—08秒｜猫耳转动\n【光线】逆光。" {
		t.Errorf("listed under it:\n%s", got)
	}
	if once := timedOf(timedReply(plan)); timedOf(once) != once {
		t.Error("told twice")
	} else if back, _ := promptOf(t, WithoutTimes(once)); back != walk {
		t.Errorf("taken off again:\n%s", back)
	}
	for name, plan := range map[string]map[string]any{
		"a single take":              {"kind": "video", "prompt": "一镜到底：" + walk, "shots": shotsAt("0-3秒", "3-8秒")},
		"one shot":                   {"kind": "video", "prompt": walk, "shots": shotsAt("0-8秒")},
		"seconds of its own":         {"kind": "video", "prompt": "0-3秒：走近。\n3-8秒：回头笑。", "shots": shotsAt("0-3秒", "3-8秒")},
		"fewer shots than the card":  {"kind": "video", "prompt": "镜头1：走近。\n镜头2：回头笑。", "shots": shotsAt("0-3秒", "3-5秒", "5-8秒")},
		"more shots than the card":   {"kind": "video", "prompt": "镜头1：走近。\n镜头2：停下。\n镜头3：回头笑。", "shots": shotsAt("0-3秒", "3-8秒")},
		"a shot is skipped":          {"kind": "video", "prompt": "镜头1：走近。\n镜头3：回头笑。", "shots": shotsAt("0-3秒", "3-8秒")},
		"shots told in its own way":  {"kind": "video", "prompt": "先是镜头1走近，随后镜头2回头笑。", "shots": shotsAt("0-3秒", "3-8秒")},
		"a card without seconds":     {"kind": "video", "prompt": "镜头1：走近。\n镜头2：回头笑。", "shots": shotsAt("开场", "结尾")},
		"seconds that run backwards": {"kind": "video", "prompt": "镜头1：走近。\n镜头2：回头笑。", "shots": shotsAt("3-8秒", "0-3秒")},
		"no shots at all":            {"kind": "video", "prompt": walk},
		"a shot that tells nothing":  {"kind": "video", "prompt": walk, "shots": []map[string]string{{"time": "0-3秒", "scene": "走近"}, {"time": "3-8秒", "scene": " "}}},
	} {
		reply := timedReply(plan)
		if got := timedOf(reply); got != reply {
			t.Errorf("%s:\n%s", name, got)
		}
	}
}

// A plan that edits an original, or replaces somebody in it, is written by
// rules of its own, and a picture has no shots: none is touched, whatever
// fields the model filled.
func TestOnlyANewVideoIsToldSo(t *testing.T) {
	const swap = "参考@视频1的场景、镜头顺序、运镜、构图与节奏复刻成片。\n【主体】将@视频1中的女主主体替换为@图片1中的人物。人脸必须优先替换，不能只换衣服。\n【重申】女主全片每次出镜均与人物图一致。"
	extra := func(plan map[string]any) map[string]any {
		plan["shots"], plan["light"], plan["color"], plan["camera"], plan["join"] = shotsAt("0-3秒", "3-8秒"), "逆光", "暖色", "推近", "停在笑脸"
		return plan
	}
	for name, plan := range map[string]map[string]any{
		"a person replaced":       extra(map[string]any{"kind": "video", "prompt": swap, "editVideo": "@视频1", "editPrompt": "编辑@视频1，主体替换。", "faceReplacement": map[string]any{"videoMode": "motion"}}),
		"the template by itself":  extra(map[string]any{"kind": "video", "prompt": swap}),
		"an edit of the original": extra(map[string]any{"kind": "video", "prompt": "编辑@视频1，把杯子换成@图片2。\n镜头1：桌面。\n镜头2：特写。", "editVideo": "@视频1", "editMode": true}),
		"an edit by its words":    extra(map[string]any{"kind": "video", "prompt": "编辑 @视频1：镜头1：桌面。\n镜头2：特写。"}),
		"a picture":               extra(map[string]any{"kind": "image", "prompt": "镜头1：一张海报。\n镜头2：另一张。"}),
	} {
		reply := timedReply(plan)
		if got := timedOf(reply); got != reply || WithoutTimes(reply) != reply {
			t.Errorf("%s:\n%s", name, got)
		}
	}
	// A part of a drama begins with a 【衔接】 of its own, and a prompt may have
	// a row of these names further up: both stay where they are, once.
	const part = "【衔接】以@图片5为首帧，她转身。\n【约束】全片同一人。\n【光线】雨夜路灯。\n镜头1：她转身。\n镜头2：她跑进雨里。"
	film := extra(map[string]any{"kind": "video", "part": 2, "prompt": part})
	if got, _ := promptOf(t, timedOf(timedReply(film))); got != strings.NewReplacer("镜头1：", "镜头1（00—03秒）：", "镜头2：", "镜头2（03—08秒）：").Replace(part)+"\n【色彩】暖色。\n【运镜】推近。" {
		t.Errorf("a part of a drama:\n%s", got)
	}
	if got, _ := promptOf(t, timedOf(timedReply(map[string]any{"kind": "video", "part": 2, "prompt": "【衔接】以@图片5为首帧，她转身。", "join": "停在笑脸"}))); got != "【衔接】以@图片5为首帧，她转身。" {
		t.Errorf("a part that is only its join:\n%s", got)
	}
	// A prompt that has such rows in its own words ("光线：…") gets none twice.
	pasted := extra(map[string]any{"kind": "video", "prompt": "海边。\n光线：上午的明亮日光。\n色彩: 麦金与晴空蓝。\n镜头1：桌面。\n镜头2：特写。"})
	if got, _ := promptOf(t, timedOf(timedReply(pasted))); strings.Contains(got, "【光线】") || strings.Contains(got, "【色彩】") || !strings.HasSuffix(got, "\n【运镜】推近。") {
		t.Errorf("rows in its own words:\n%s", got)
	}
	// A row at the end that the model wrote in words of its own is the
	// prompt's, however the plan's field tells it: whole, once, and not taken off.
	for _, own := range []string{"【衔接】" + strings.Repeat("风声贯穿两镜", 80), "【衔接】风声贯穿两镜，结尾停在笑脸上。", "【衔接】停在笑脸"} {
		long := "海边。\n镜头1：她走到桌边，放下手里的杯子。\n镜头2：手部特写，杯口还冒着热气。\n" + own
		told := timedOf(timedReply(extra(map[string]any{"kind": "video", "prompt": long})))
		if got, _ := promptOf(t, told); !strings.HasSuffix(got, own+"\n【光线】逆光。\n【色彩】暖色。\n【运镜】推近。") || strings.Count(got, "【衔接】") != 1 || !strings.Contains(got, "镜头2（03—08秒）：") {
			t.Errorf("a row of its own:\n%s", got)
		} else if back, _ := promptOf(t, WithoutTimes(told)); back != long {
			t.Errorf("a row of its own, taken off:\n%s", back)
		}
	}
	// A plan made after a video is that video's shots, and the app may send
	// it as an edit of it: as it was.
	for _, after := range []string{"参考@视频1的镜头顺序和节奏。\n镜头1：桌面。\n镜头2：特写。", "镜头1：桌面，动作照着@视频2。\n镜头2：特写。"} {
		if reply := timedReply(extra(map[string]any{"kind": "video", "prompt": after})); timedOf(reply) != reply {
			t.Errorf("made after a video:\n%s", timedOf(reply))
		}
	}
}
