package provider

import (
	"doubo/server/internal/core"
	"encoding/json"
	"slices"
	"strings"
	"testing"
)

// An old release stored a corrected constraint and a stale subject on the
// same card. The old video stays as it is. A continuation must follow the
// user's mapping, reserving the extra picture strictly for the last frame.
func TestContinuedVideoUsesCorrectedRolesAfterAnOldTake(t *testing.T) {
	d := filmProjectOf(t)
	ctx := t.Context()
	d.put("assets", "newpic", "u", map[string]string{"type": "image/jpeg"})
	d.session.Assets = append(d.session.Assets, "newpic")
	row, err := d.Get(ctx, "agent_sessions", "proj")
	if err != nil {
		t.Fatal(err)
	}
	row.Data = core.Data(d.session)
	if _, err = d.Put(ctx, "agent_sessions", row, row.Version); err != nil {
		t.Fatal(err)
	}
	const old = "【约束】男主为@图片3，橘猫为@图片1、@图片2。\n【主体】男主（@图片1）穿雨衣，橘猫（@图片2、@图片3）趴在桌边。\n镜头1：男主拿起纸箱。"
	plot := core.Film{Title: "纸箱", Cast: []core.FilmRole{{Name: "男主", Image: "图片1"}, {Name: "橘猫", Image: "图片2"}}, Parts: []core.FilmPart{{Title: "窗边", Seconds: 15}, {Title: "下雨", Seconds: 15}}}
	chat := d.ask("图1和2用作橘猫，图3是人物")
	d.save(chat, filmPlan(map[string]any{"duration": 15, "part": 1, "film": plot, "prompt": old}))
	v := d.turn(old, "oldpic", "actor", "newpic")
	v.Input.Kind, v.Input.Purpose, v.Input.Duration, v.Input.Part, v.Input.Mode = "video", "", 15, 1, "omni_ref"
	d.finish(v, 15)
	next := filmTurn(ctx, d, d.ask("接着这条视频往下拍"), false)
	raw := filmPlan(map[string]any{"part": 2, "film": plot, "duration": 15, "prompt": strings.Replace(old, "拿起纸箱", "把纸箱放下", 1)})
	got := markedPlan(ctx, d, next, raw)
	var p struct {
		Prompt         string
		Duration, Part int
		Film           core.Film
	}
	b := planBlock.FindStringSubmatch(got)
	if len(b) < 3 || json.Unmarshal([]byte(b[2]), &p) != nil || len(p.Film.Cast) != 2 || p.Part != 2 || p.Duration != 15 {
		t.Fatal(got)
	}
	if p.Film.Cast[0].Image != "图片3" || p.Film.Cast[1].Image != "图片1" {
		t.Fatal(p.Film.Cast)
	}
	count := 0
	for _, line := range strings.Split(p.Prompt, "\n") {
		if strings.HasPrefix(line, "【约束】") || strings.HasPrefix(line, "【主体】") {
			count++
			if !slices.Equal(core.AgentReferencedNames(line, ""), []string{"图片3", "图片1", "图片2"}) {
				t.Error(line)
			}
		}
	}
	if count != 2 || strings.Count(p.Prompt, "@图片4") != 1 {
		t.Error(p.Prompt)
	}
}

func TestLocationEditKeepsGroupAndClosingSpeechThroughHistory(t *testing.T) {
	s := story(t)
	videoModel(t, s, "normal", 2000)
	ctx := t.Context()
	lines := []string{"展览明天开始吗？", "对，午后开放。", "我们都要来！", "大家先到右边排队。", "看完这段视频记得把时间告诉同学。"}
	roles := []string{"学生", "老师", "几位同学一起", "老师", "老师"}
	script := ""
	for i, speaker := range roles {
		if i == 4 {
			script += "\n" + lines[i]
		} else {
			script += speaker + "：" + lines[i]
		}
		script += "\n"
	}
	script += "以上是台词，做一条多镜头短片。"
	raw := func(empty bool) string {
		shots := []map[string]string{}
		prompt := ""
		for i, stamp := range []string{"0-3秒", "3-6秒", "6-9秒", "9-15秒", "15-20秒"} {
			text := "镜头" + string(rune('1'+i)) + "（" + stamp + "）：" + roles[i] + "看向展厅。"
			sh := map[string]string{"scene": "展厅", "time": stamp, "onCamera": roles[i]}
			if !empty {
				text += roles[i] + "开口说：“" + lines[i] + "”"
				sh["line"] = lines[i]
			}
			shots = append(shots, sh)
			prompt += text + "\n"
		}
		return filmPlan(map[string]any{"duration": 20, "prompt": prompt, "shots": shots})
	}
	first := s.turn(script)
	s.save(first, markedPlan(ctx, s, first, raw(false)))
	edited := s.turn("开头先拍大家进门，镜头转过去才是之前的对话，最后大家挥手。")
	got := markedPlan(ctx, s, edited, raw(true))
	text := savedPrompt(t, got)
	last := -1
	for _, line := range lines {
		at := strings.Index(text, line)
		if strings.Count(text, line) != 1 || at <= last {
			t.Errorf("lost a line or its place: %s", text)
		}
		last = at
	}
	if strings.Contains(text, "“最后大家挥手") || strings.Contains(text, "【衔接】") {
		t.Error(text)
	}
}
