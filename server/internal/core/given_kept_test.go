package core

import (
	"strings"
	"testing"
)

func bossLines(words ...string) Given {
	g := Given{Within: true, All: true}
	for i, w := range words {
		g.Lines = append(g.Lines, GivenLine{By: []string{"老板", "顾客"}[i%2], Words: w})
	}
	return g
}

func shotsSaying(words ...string) string {
	var out []string
	for i, w := range words {
		if w == "" {
			out = append(out, "镜头"+string(rune('1'+i))+"：老板低头切肉。")
			continue
		}
		out = append(out, "镜头"+string(rune('1'+i))+"："+[]string{"老板", "顾客"}[i%2]+"开口说：“"+w+"”")
	}
	return strings.Join(out, "\n")
}

// "台词不要改" keeps what the plan has people say, the lines it wrote itself too.
func TestToKeepTheLinesDeletesNone(t *testing.T) {
	m := AgentMemory{Given: Given{Lines: []GivenLine{{"老板", "红肠是我自己灌的。"}, {"老板", "随便尝，不好吃不要钱。"}, {"老板", "常来啊，给你留着。"}}, Within: true, All: true}}
	p := shotsSaying("红肠是我自己灌的。", "闻着就香。", "随便尝，不好吃不要钱。", "真香，给我装两斤。", "常来啊，给你留着。")
	m.Draft = MemoryWork{JobID: "d", Kind: "video", Prompt: p}
	for _, q := range []string{"台词不要改，背景换成夜晚", "台词一个字都不要改，光线暗一点", "台词不变，换个背景"} {
		if got := fitLines(p, q, m.given(facePlan{Prompt: p}, q)); got != p {
			t.Errorf("%s: %s", q, got)
		}
	}
}

// Words that a user finds too many are none of theirs, however exact they are.
func TestWordsTooManyDoNotStay(t *testing.T) {
	m := AgentMemory{Given: Given{Lines: []GivenLine{{"", "人这一辈子，要会两件事，等待和放手。"}, {"", "等待是给时间一个交代，放手是给自己一条路。"}}, Within: true, All: true}}
	p := "镜头1（0-4秒）：她本人开口说：“原封不动，不改动、不删减，人这一辈子，要会两件事，等待和放手。”\n镜头2（4-10秒）：她继续开口说：“等待是给时间一个交代，放手是给自己一条路。”"
	m.Draft = MemoryWork{JobID: "d", Kind: "video", Prompt: p}
	for _, q := range []string{"台词有点多了，从人这一辈子开始，前面都多了，原封不动", "开头那句多余，台词不要改", "多了一句台词，其他台词不变"} {
		if got := fitLines(p, q, m.given(facePlan{Prompt: p}, q)); strings.Contains(got, "原封不动") || !strings.Contains(got, "“人这一辈子，要会两件事") {
			t.Errorf("%s: %s", q, got)
		}
	}
	for _, q := range []string{"台词不要改，画面里多了一个人，去掉", "台词不变，时间多了两秒"} {
		if byTheirs.MatchString(q) {
			t.Errorf("%s: finds no words too many", q)
		}
	}
}

// A script for another film takes the place of the one before, whatever its length.
func TestTheFilmBeforeStaysAway(t *testing.T) {
	m := AgentMemory{}
	m.keepLines("台词：\n男：你昨天晚上到底去哪里了，电话也不接。\n女：我在公司加班到十二点，手机没电了。\n男：你同事说你六点就走了。", shotsSaying("你昨天晚上到底去哪里了，电话也不接。", "我在公司加班到十二点，手机没电了。", "你同事说你六点就走了。"))
	m.keepLines("图一是出镜人物，台词：\n今天来店里坐坐吧。", "镜头1：女主开口说：“今天来店里坐坐吧。”")
	if len(m.Given.Lines) != 1 {
		t.Errorf("%q", m.Given.Lines)
	}
	m = AgentMemory{Given: ReadLines("台词：\n男：你昨天晚上到底去哪里了，电话也不接。\n女：我在公司加班到十二点，手机没电了。\n男：你同事说你六点就走了。")}
	for _, keep := range []string{"以上台词一个字都不要改，出一个视频", "文案不要随意更改", "用我本人声音口播", "按我的来"} {
		got := m.given(facePlan{Prompt: shotsSaying("吃了吗？", "还没呢，等你。")}, "男：吃了吗？\n女：还没呢，等你。\n"+keep)
		if len(got.Lines) != 2 {
			t.Errorf("%s: %q", keep, got.Lines)
		}
	}
}

// So do the words of another film, sent without a word on what they are.
func TestWordsOfAnotherFilmSentBare(t *testing.T) {
	first, next := "炉火烧得正旺，窗外落着小雨。忙了一整天，总该有一碗热汤等着你。慢慢喝，不着急。", "今天的早市真热闹！刚出锅的油条，三块钱两根。欢迎街坊们常来。"
	m := AgentMemory{}
	m.keepLines(first, "镜头1：旁白：“炉火烧得正旺，窗外落着小雨。”\n镜头2：旁白：“忙了一整天，总该有一碗热汤等着你。”\n镜头3：旁白：“慢慢喝，不着急。”", "镜头1：空镜，雨夜的小屋。")
	if len(m.Given.Lines) != 3 {
		t.Fatalf("%q", m.Given.Lines)
	}
	plan := "镜头1：大姐开口说：“今天的早市真热闹！”\n镜头2：大姐说：“刚出锅的油条，三块钱两根。”\n镜头3：大姐说：“欢迎街坊们常来。”"
	m.keepLines(next, plan, "镜头1：旁白：“炉火烧得正旺，窗外落着小雨。”")
	m.Draft = MemoryWork{JobID: "d", Kind: "video", Prompt: plan}
	if got := fitLines(plan, "每个分镜都要口播", m.given(facePlan{Prompt: plan}, "每个分镜都要口播")); got != plan || len(m.Given.Lines) != 3 {
		t.Errorf("%q\n%s", m.Given.Lines, got)
	}
	// a line more for the same film stays beside the ones before
	m = AgentMemory{}
	m.keepLines(first, "镜头1：旁白：“炉火烧得正旺，窗外落着小雨。”\n镜头2：旁白：“忙了一整天，总该有一碗热汤等着你。”\n镜头3：旁白：“慢慢喝，不着急。”", "镜头1：空镜，雨夜的小屋。")
	m.keepLines("最后老板端着碗出来，老板说锅里还有别客气", "镜头1：旁白：“炉火烧得正旺，窗外落着小雨。”\n镜头2：旁白：“忙了一整天，总该有一碗热汤等着你。”\n镜头3：旁白：“慢慢喝，不着急。”\n镜头4：老板说：“锅里还有别客气。”", "镜头1：旁白：“炉火烧得正旺，窗外落着小雨。”")
	if len(m.Given.Lines) != 4 {
		t.Errorf("%q", m.Given.Lines)
	}
}

// The next scene of a song has only the lines that it was pasted with, though the chorus
// had two more the last time; a word to the one who writes them is never a line.
func TestTheNextSceneOfASongHasItsOwnLines(t *testing.T) {
	m := AgentMemory{Given: Given{Within: true, All: true, Lines: []GivenLine{{"男主", "山顶的月亮，请听我唱一首歌，"}, {"他", "这半生的奔波只为给你一盏灯。"}, {"他", "缘分是我心里不灭的火，"}, {"他", "哪怕路再远，也要陪你走到最后。"}}}}
	scene := "【第6段】\n画面：" + strings.Repeat("清晨的街口，扫街的大爷停下来抬头听，热气从早点摊上冒出来；", 5) + "\n声音/画外歌词（仅音频）：\n缘分是我心里不灭的火，\n哪怕路再远，也要陪你走到最后。"
	plan := "镜头1：清晨老街，大爷停下扫帚。\n镜头2：早点摊冒着热气。\n【声音】画外音演唱“缘分是我心里不灭的火，”“哪怕路再远，也要陪你走到最后。”"
	if got := fitLines(plan, scene, m.given(facePlan{Prompt: plan}, scene)); got != plan {
		t.Error(got)
	}
	m = AgentMemory{Given: ReadLines("男：你昨天晚上到底去哪里了？\n女：我在公司加班到十二点。\n男：你同事说你六点就走了。")}
	m.keepLines("你给我弄的乱七八糟，重新出方案", "镜头1：女主开口说：“你给我弄的乱七八糟。”", "镜头1：两人对坐。")
	if len(m.Given.Lines) != 3 {
		t.Errorf("%q", m.Given.Lines)
	}
}

// What tells how the lines are to be is no line, nor is a word to the one who writes them.
func TestADirectionIsNoLine(t *testing.T) {
	for _, q := range []string{"台词说反了，应该是：女的先说，男的后说", "这句话说得不对，应该是：看着对方的眼睛慢慢说", "做一条红肠店的视频\n台词\n自由发挥吧", "最后一句台词\n大声说出来", "口播\n你来写就行", "台词\n重新写一下", "口播\n普通话就行",
		"哈喽，刚才那个不对，我要的是老人在田里干活，不是年轻人，还有天气要阴天，不要大太阳", "hello，这个人太老了，换年轻一点的，衣服也不好看，背景要在海边，天气要晴朗一些", "大家好，我想让你帮我做一个视频，内容是老人在田里干活，中午回家吃饭，天气是阴天"} {
		if got := ReadLines(q).Lines; len(got) > 0 {
			t.Errorf("%s: %q", q, got)
		}
	}
	for q, want := range map[string]string{
		"这句话说得不对，应该是：你怎么才来？":                    "你怎么才来？",
		"家人们，今天给大家带来一款好用的洗脸巾，一包三百抽，不要犹豫了，赶紧下单吧": "家人们，今天给大家带来一款好用的洗脸巾，一包三百抽，不要犹豫了，赶紧下单吧",
	} {
		if got := ReadLines(q).Lines; len(got) != 1 || got[0].Words != want {
			t.Errorf("%s: %q", q, got)
		}
	}
}

// A line that tells what others say is said whole.
func TestARetoldWordIsOfItsLine(t *testing.T) {
	for _, want := range []string{"开店三十年，大家都说，就认这个味。", "别哭，说，谁欺负你了？", "妈妈笑着说，慢点吃，锅里还有。", "大夫说，这病得养。"} {
		if got := ReadLines("女：" + want + "\n男：给我来一碗。\n以上是台词，一个字都不要改").Lines; len(got) != 2 || got[0].Words != want {
			t.Errorf("%q", got)
		}
	}
	mono := "那年冬天特别冷，爸爸把棉袄披在我身上。他说：“没事，爸不冷。”\n后来我才知道，他的手都冻裂了。\n临走的时候他只说了一句话：\n“好好的，别想家。”\n这几个字，我记了二十年。\n以上是台词，给我出一个感人的视频"
	if got := ReadLines(mono); len(got.Lines) == 0 || !strings.Contains(got.Lines[0].Words, "后来我才知道") {
		t.Errorf("%q", got.Lines)
	}
}

// A word in a line hides neither it nor the rest.
func TestAWordInALineHidesNothing(t *testing.T) {
	for _, first := range []string{"三十岁的女人，最怕将就。", "善良的人没有套路。", "不需要，但还是想要。"} {
		if got := ReadLines("女：" + first + "\n男：那你打算怎么办？\n女：先把自己过好。\n以上是台词").Lines; len(got) != 3 || got[0].Words != first {
			t.Errorf("%s: %q", first, got)
		}
	}
	if got := ReadLines("台词：\n你给我搞清楚，这个家是谁撑起来的。从今天起，我只为自己活。").Lines; len(got) != 1 {
		t.Errorf("%q", got)
	}
}

// "所有台词都精简一下" is a change of them all.
func TestAllLinesAnew(t *testing.T) {
	for _, q := range []string{"所有台词都精简一下", "全部台词重新写", "每句台词都太长了，缩短"} {
		if changes, _ := onItsLines(q); !changes {
			t.Error(q)
		}
	}
	for _, q := range []string{"每个镜头都要有台词", "所有分镜都要口播"} {
		if changes, _ := onItsLines(q); changes {
			t.Error(q)
		}
	}
}

// A shot that is to be silent stays so.
func TestAShotMadeSilentStaysSilent(t *testing.T) {
	m := AgentMemory{Given: bossLines("红肠是我自己灌的。", "闻着就香，能尝一块吗？", "随便尝，不好吃不要钱。", "给我装两斤带走。")}
	p := shotsSaying("红肠是我自己灌的。", "闻着就香，能尝一块吗？", "", "给我装两斤带走。")
	m.Draft = MemoryWork{JobID: "d", Kind: "video", Prompt: shotsSaying("红肠是我自己灌的。", "闻着就香，能尝一块吗？", "随便尝，不好吃不要钱。", "给我装两斤带走。")}
	for _, q := range []string{"第3镜静音，只拍切肉", "老板在第3镜里不说话，只切肉", "第三个镜头纯画面", "镜头3不要说话"} {
		if got := fitLines(p, q, m.given(facePlan{Prompt: p}, q)); got != p {
			t.Errorf("%s: %s", q, got)
		}
	}
}

// Said of a line or of a shot, "一口气" and "不要分段" end no drama.
func TestOneBreathEndsNoDrama(t *testing.T) {
	for _, q := range []string{"最后一句要一口气说出来", "这句话别分段念", "镜头不要分段，一镜到底", "台词一口气说完"} {
		if AsksInOne(q) {
			t.Error(q)
		}
	}
	for _, q := range []string{"不要分段，做成一个视频", "一口气拍完，别分段", "不用分段"} {
		if !AsksInOne(q) {
			t.Error("not read:", q)
		}
	}
}

// In a drama a line changed in its part stays changed, and the rest of a part is
// that of the part alone.
func TestALineChangedInAPart(t *testing.T) {
	m := AgentMemory{}
	m.keepLines("分三段拍这个剧本\n"+strings.Join(partScript, "\n"), "")
	m.Film = readFilm(partPlan(1, "").Film)
	m.Confirmed = MemoryWork{JobID: "made", Kind: "video", Part: 1, Prompt: partPlan(1, "", 1, 2, 3).Prompt}
	two := partPlan(2, "", 4, 5, 6)
	two.Duration = Data(30)
	if got := fitLines(two.Prompt, "台词不完整", m.given(two, "台词不完整")); strings.Contains(got, "你昨天去哪了") || !strings.Contains(got, "接我的司机") {
		t.Error(got)
	}
	q := "把“那是我爸派来接我的司机。”改成“那是我舅舅的车，你想多了。”"
	new := strings.ReplaceAll(two.Prompt, "那是我爸派来接我的司机。", "那是我舅舅的车，你想多了。")
	plan := two
	plan.Prompt = new
	if got := fitLines(new, q, m.given(plan, q)); got != new {
		t.Errorf("at once: %s", got)
	}
	m.keepLines(q, new, two.Prompt)
	if got := fitLines(new, "背景换成夜晚", m.given(plan, "背景换成夜晚")); got != new {
		t.Errorf("at the next message: %s", got)
	}
}

// The number of the next row is not said, a cell may quote a word, and a line quoted
// to complain of it is not given.
func TestWhatStandsAroundALine(t *testing.T) {
	got := ReadLines("1. 男：你昨天去哪了？\n2. 女：我在公司加班到十二点。\n3. 男：你同事说你六点就走了。\n以上是台词").Lines
	if len(got) != 3 || got[0].Words != "你昨天去哪了？" || got[1].Words != "我在公司加班到十二点。" {
		t.Errorf("%q", got)
	}
	got = ReadLines("时间\t画面\t旁白\n0-5s\t孩子点头\t孩子说“我会了”，下次照样错\n5-10s\t爷爷摇头\t爷爷不会辅导，爸妈顾不上").Lines
	if len(got) != 2 || !strings.Contains(got[0].Words, "下次照样错") {
		t.Errorf("%q", got)
	}
	for _, q := range []string{"“为了叫你更安心，所以我给你留了铺子和账本。”这句说得太生硬了，换个自然点的说法", "“今天给大家推荐这款洗脸巾，一抽一张特别方便。”太长了，背景也不对，换个简单的"} {
		if got := ReadLines(q).Lines; len(got) > 0 {
			t.Errorf("%s: %q", q, got)
		}
	}
	const row = "镜头1：老板说：“随便尝，不好吃不要钱，口播：常来啊，给你留着。”"
	if got := quotesPut(facePlan{Shots: []planShot{{Line: "常来啊，给你留着。"}}}, row); got != row {
		t.Error(got)
	}
}

// What was asked for is no surprise.
func TestNothingIsSaidOfALineChangedAsAsked(t *testing.T) {
	was := "你好，欢迎光临本店。|这一瓶只要九十九块。|喜欢就下单吧。|我是主持人小王，下期再见。"
	rows := func(lines string) (prompt string, shots []map[string]string) {
		for i, line := range strings.Split(lines, "|") {
			prompt += "镜头" + string(rune('1'+i)) + "：女主说：“" + line + "”\n"
			shots = append(shots, map[string]string{"time": "", "scene": "女主说话", "line": line})
		}
		return prompt, shots
	}
	p, s := rows(was)
	m := AgentMemory{Draft: planWork(Job{ID: "d", Result: "```plan\n" + string(Data(map[string]any{"kind": "video", "duration": 20, "prompt": p, "shots": s})) + "\n```"})}
	reply := func(lines string) string {
		p, s := rows(lines)
		return "好的。\n```plan\n" + string(Data(map[string]any{"kind": "video", "duration": 20, "prompt": p, "shots": s})) + "\n```"
	}
	for q, now := range map[string]string{
		"不要提价格":   "你好，欢迎光临本店。|这一瓶真的很好用。|喜欢就下单吧。|我是主持人小王，下期再见。",
		"有违禁词，改掉": "你好，欢迎光临本店。|这一瓶真的很好用。|喜欢就下单吧。|我是主持人小王，下期再见。",
		"现在卖一百二":  "你好，欢迎光临本店。|这一瓶现在一百二十块。|喜欢就下单吧。|我是主持人小王，下期再见。",
		"去掉主持人":   "你好，欢迎光临本店。|这一瓶只要九十九块。|喜欢就下单吧。|感谢观看，我们明天见。",
	} {
		if r := reply(now); m.SayChanged(r, q) != r {
			t.Errorf("%s: %s", q, m.SayChanged(r, q))
		}
	}
	if r := reply("你好，欢迎光临本店。|这一瓶真的很好用。|喜欢就下单吧。|我是主持人小王，下期再见。"); m.SayChanged(r, "背景换成海边") == r {
		t.Error("a line changed for no reason is not told of")
	}
}
