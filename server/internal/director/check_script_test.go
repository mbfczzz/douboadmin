package director

import (
	"strings"
	"testing"
)

// homework is a script and the plan that has it right.
func homework() Plan {
	return film("妈妈=图片1 儿子=图片2", say("妈妈推开房门。", "妈妈：作业写完了吗？"), say("儿子头也不抬。", "儿子：写完了。"),
		say("妈妈举起空白的本子。", "妈妈：那这是什么？"), say("儿子缩着脖子。", "儿子：这是明天的。"))
}

// told of a script in the message: nothing where the plan has it right, however
// it is laid out.
func TestAScriptIsReadAsItIsLaidOut(t *testing.T) {
	for name, script := range map[string]string{
		"names and colons":       "妈妈：作业写完了吗？\n儿子：写完了。\n妈妈：那这是什么？\n儿子：这是明天的。",
		"shots, then who":        "镜头1：端着水果进来，妈妈：作业写完了吗？\n镜头2：儿子：写完了。\n镜头3：举着本子，妈妈：那这是什么？\n镜头4：儿子：这是明天的。",
		"clocks":                 "00:00-00:04 端着水果，妈妈：作业写完了吗？\n00:04-00:08 头也不抬，儿子：写完了。\n00:08-00:12 举着本子，妈妈：那这是什么？\n00:12-00:15 小声，儿子：这是明天的。",
		"what they do, in signs": "妈妈：【推门】作业写完了吗？\n儿子：*头也不抬*写完了。\n妈妈[举着本子]：那这是什么？\n**儿子**：（缩脖子）这是明天的。",
		"names in their own row": "妈妈：\n作业写完了吗？\n儿子（头也不抬）\n写完了。\n妈妈\n那这是什么？\n儿子\n这是明天的。",
		"no colons":              "妈妈 作业写完了吗？\n儿子 写完了。\n妈妈“那这是什么？”\n儿子“这是明天的。”",
		"two in a row":           "妈妈：作业写完了吗？ 儿子：写完了。\n妈妈：那这是什么？ 儿子：这是明天的。",
		"all in one":             "妈妈：作业写完了吗？儿子：写完了。妈妈：那这是什么？儿子：这是明天的。",
	} {
		facts := func() Facts {
			f := storyFacts(script)
			_, f.Rows = Numbered(script)
			return f
		}
		if got := told(facts().Check(homework(), Plan{}, nil, nil)); got != "" {
			t.Errorf("%s: asked about a right plan: %s", name, got)
		}
		for wrong, c := range map[string]struct {
			change func(*Plan)
			want   string
		}{
			"a question that its answer repeats is gone": {func(p *Plan) { p.Shots[0].Lines = nil }, "作业写完了吗"},
			"the last line is gone":                      {func(p *Plan) { p.Shots[3].Lines = nil }, "这是明天的"},
			"two lines changed places":                   {func(p *Plan) { p.Shots[0].Lines, p.Shots[1].Lines = p.Shots[1].Lines, p.Shots[0].Lines }, "先后跟用户写的不一样"},
			"somebody else says it":                      {func(p *Plan) { p.Shots[2].Lines = []Line{{Who: "儿子", Text: "那这是什么？"}} }, "方案给了「儿子」"},
		} {
			p := homework()
			c.change(&p)
			if got := told(facts().Check(p, Plan{}, nil, nil)); !strings.Contains(got, c.want) {
				t.Errorf("%s, %s: %q", name, wrong, got)
			}
		}
	}
}

// Lines that are told by where they are said may be told in any order.
func TestWhereItIsSaidIsNoOrder(t *testing.T) {
	const later = "图1妈妈 图2儿子\n妈妈：作业写完了吗？\n儿子：写完了。\n妈妈：那这是什么？\n儿子：这是明天的。\n哈哈行 但是写完了那句后面再加一句 我：真的假的？"
	h := homework()
	h.Shots[1].Lines = append(h.Shots[1].Lines, Line{Who: "妈妈", Text: "真的假的？"})
	g := storyFacts(later)
	if _, g.Rows = Numbered(later); told(g.Check(h, Plan{}, []int{1}, nil)) != "" {
		t.Fatal(told(g.Check(h, Plan{}, []int{1}, nil)))
	}
	const message = "早餐店的15秒视频，图1老板\n结尾说：来尝尝\n开头说：凌晨四点的豆浆\n老板自己讲"
	p := film("老板=图片1", say("老板揭开锅盖。", "老板：凌晨四点的豆浆"), say("老板递出一碗。", "老板：来尝尝"))
	f := storyFacts(message)
	_, f.Rows = Numbered(message)
	if got := told(f.Check(p, Plan{}, []int{1, 4}, nil)); got != "" {
		t.Fatal(got)
	}
}

// 我 is who says all the others of these lines; thoughts are not said aloud.
func TestWhoAndHowFollowTheScript(t *testing.T) {
	const script = "我：咋的了大兄弟？\n小刘：我对象跟我分了。\n我：因为啥啊？\n小刘（内心）：她说没滋味。\n我：那你整一碗。"
	p := film("老板娘=图片1 小刘=图片2", say("老板娘抬头。", "老板娘：咋的了大兄弟？"), say("小刘站在柜台前。", "小刘：我对象跟我分了。"), say("老板娘擦着柜台。", "老板娘：因为啥啊？"), say("小刘低头。", "小刘：她说没滋味。"), say("老板娘端起碗。", "老板娘：那你整一碗。"))
	p.Shots[3].Lines[0].Voice = "内心独白"
	f := storyFacts(script)
	_, f.Rows = Numbered(script)
	if got := told(f.Check(p, Plan{}, nil, nil)); got != "" {
		t.Fatal(got)
	}
	p.Shots[3].Lines[0].Voice = ""
	if got := told(f.Check(p, Plan{}, nil, nil)); !strings.Contains(got, "旁白或心里话") {
		t.Fatal(got)
	}
	p.Shots[3].Lines[0].Voice, p.Shots[2].Lines[0].Who, p.Shots[2].Picture = "内心独白", "小刘", "小刘看着老板娘擦柜台。"
	if got := told(f.Check(p, Plan{}, nil, nil)); !strings.Contains(got, "「我」说的，方案给了「小刘」") {
		t.Fatal(got)
	}
}

// Of a passage in quotes all is said, and what the later videos of a series say
// has its place in their stories.
func TestNothingGivenToSayIsLeftOut(t *testing.T) {
	shop := film("老板=图片1", say("老板摆手。", "老板：哎呀，你莫管它辣不辣，巴适得很！"), say("特写，毛肚在红油里上下涮。"))
	const passage = "火锅店老板口播，用四川话说：“哎呀，你莫管它辣不辣，巴适得很！毛肚七上八下，数到十五刚刚好。” 15秒，人用图1"
	if got := told(storyFacts(passage).Check(shop, Plan{}, nil, nil)); !strings.Contains(got, "少了「毛肚七上八下，数到十五刚刚好。」") {
		t.Fatal(got)
	}
	shop.Shots[1].Lines = []Line{{Who: "老板", Text: "毛肚七上八下，数到十五刚刚好。"}}
	if got := told(storyFacts(passage).Check(shop, Plan{}, nil, nil)); got != "" {
		t.Fatal(got)
	}
	const episodes = "分两集，每集15秒\n第一集\n小哥：姐，第九个了。\n老板娘：放那吧。\n第二集\n小哥：姐，这些你都不拆？\n老板娘：好。"
	p := film("老板娘=图片1 小哥=图片2", say("小哥抱着盒子进门。", "小哥：姐，第九个了。"), say("老板娘踩缝纫机。", "老板娘：放那吧。"))
	p.Series = &Series{Parts: []Part{{Seconds: 15, Story: "小哥：姐，第九个了。老板娘：放那吧。"}, {Seconds: 15, Story: "小哥：姐，这些你都不拆？老板娘：好。"}}}
	f := storyFacts(episodes)
	_, f.Rows = Numbered(episodes)
	if got := told(f.Check(p, Plan{}, []int{1, 2, 5}, nil)); got != "" {
		t.Fatal(got)
	}
	p.Series.Parts[1].Story = "小哥问她为什么不拆。"
	if got := told(f.Check(p, Plan{}, []int{1, 2, 5}, nil)); !strings.Contains(got, "第 6 行") {
		t.Fatal(got)
	}
}
