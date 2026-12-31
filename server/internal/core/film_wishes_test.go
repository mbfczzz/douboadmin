package core

import (
	"strings"
	"testing"
)

// What a message changes of the drama's rows is told as it now is; the rest of
// them stays word for word.
func TestAWishChangesItsOwnPartOfARow(t *testing.T) {
	const rules = "【约束】只有一女一男，全程室内；没有第三个人；画面写实；林晚的长相、发型、黑裙严格沿用@图片1，不换装。"
	for _, c := range []struct {
		q, now, want string
		pictures     []string
	}{
		{"加一个闺蜜，三个人一起演", "【约束】两女一男，三个人都要出现，全程室内；画面偏暖。", "【约束】全程室内；画面写实；林晚的长相、发型、黑裙严格沿用@图片1，不换装；两女一男；三个人都要出现。", nil},
		{"换到海边拍", "【约束】只有一女一男，全程在海边；画面偏暖。", "【约束】只有一女一男；没有第三个人；画面写实；林晚的长相、发型、黑裙严格沿用@图片1，不换装；全程在海边。", nil},
		{"女主换成这张图片里的人", "【约束】只有一女一男，全程室内；林晚的长相、发型、服装严格沿用@图片3。", "【约束】只有一女一男，全程室内；没有第三个人；画面写实；林晚的长相、发型、服装严格沿用@图片3。", []string{"图片3"}},
		{"接着拍", "【约束】全程写实风格。", rules, nil},
		{"台词短一点", "【约束】全程写实风格。", rules, nil},
		{"画风改成动漫", "【约束】动漫风格。", "【约束】动漫风格。", nil},
	} {
		s := partTwo()
		s.Last.Prompt = rules + "\n【规格】9:16，30秒。\n雨夜，她站在路灯下。"
		m := filmMemory()
		m.Pictures = c.pictures
		got := theRow(m.sameRows(c.now+"\n【规格】9:16，15秒。\n她追到街角。", s, m.Film, c.q), ruledRow)
		if got != c.want {
			t.Errorf("%s:\n got %s\nwant %s", c.q, got, c.want)
		}
	}
}

// A row that names another in its words is still one row.
func TestARowGoesToItsEnd(t *testing.T) {
	const ruled = "【约束】仅一女一男；服装按【主体】定妆；台词逐字说完；最后一句落下即停。"
	for _, prompt := range []string{ruled + "\n【规格】9:16，30秒。\n【主体】林晚，短发。\n镜头1：她推门。", ruled + "【规格】9:16，30秒。【主体】林晚，短发。\n镜头1：她推门。"} {
		if got := theRow(prompt, ruledRow); got != ruled {
			t.Errorf("%q", got)
		}
		if got := theRow(prompt, bodyRow); got != "【主体】林晚，短发。" {
			t.Errorf("%q", got)
		}
		if got := sameSpec(prompt, "16:9", 15); !strings.Contains(got, "【规格】16:9，15秒。") || !strings.HasPrefix(got, ruled) {
			t.Errorf("%q", got)
		}
	}
	if got := theRow("服装按【主体】定妆", bodyRow); got != "" {
		t.Errorf("%q", got)
	}
}

// Someone's new picture is theirs from now on, in every row.
func TestANewPictureIsThatOfTheCast(t *testing.T) {
	m := filmMemory()
	m.Pictures = []string{"图片3"}
	film := m.Film.clone()
	name, old := film.Cast[0].Name, film.Cast[0].Image
	if old == "" || old == "图片3" {
		t.Fatalf("%+v", film.Cast)
	}
	prompt := "【约束】" + name + "的长相以@" + old + "为准。\n【主体】" + name + "（@图片3）：短发，红裙。"
	got, shots := m.goBy(film, prompt, `[{"asset":"@`+old+`"}]`, name+"换成这张图片里的人")
	if film.Cast[0].Image != "图片3" || strings.Contains(got+shots, old) {
		t.Errorf("%s %s %+v", got, shots, film.Cast)
	}
	// A picture of something else is not one of them.
	film = m.Film.clone()
	if m.goBy(film, "【主体】"+name+"（@"+old+"）穿@图片3的裙子。", "", "裙子用这张"); film.Cast[0].Image != old {
		t.Errorf("%+v", film.Cast)
	}
}

// A complaint is about the part just made, a wish or 接着拍 about the next.
func TestAComplaintIsAboutThePartMade(t *testing.T) {
	m := AgentMemory{}
	m.Film = &Film{Title: "x", Parts: []FilmPart{{Title: "一"}, {Title: "二"}, {Title: "三"}}}
	m.Takes = []FilmTake{{Part: 1, Video: "v1"}, {Part: 2, Video: "v2"}}
	for part, group := range map[int]string{
		2: "台词错了|太假了，不自然|你又搞乱了|这个视频没按我说的来|不对，女主衣服变了|结尾那张卡哪来的|为什么多了一张卡|剧情不激烈|脸变形了|太短了|台词漏了一句|重拍|怎么没有声音",
		3: "接着拍|很好，接着拍|不错，下一段|可以|继续|下一段剧情激烈一点|节奏太慢，接着拍的时候快一点|后面不要再出现卡|这个可以，但是下一段别太假|第3段激烈一点|这段很好|太好了|太棒了，继续",
	} {
		for _, q := range strings.Split(group, "|") {
			if got := m.NextPart(q); got != part {
				t.Errorf("%s: part %d, not %d", q, got, part)
			}
		}
	}
}

// Why something is in the plan is a complaint, with a plan without it as the
// answer; why the making of it is so is a question.
func TestWhyIsItInThere(t *testing.T) {
	for _, q := range strings.Split("为什么一定要突出手机呢|为什么最后还给个卡|为什么要突出手机|为什么乱加台词", "|") {
		if !findsFault(q) || adviceOnly(q) {
			t.Errorf("%s: a question", q)
		}
	}
	for _, q := range strings.Split("为什么要上传照片|为什么一定要登录|为什么生成失败|为什么要实名认证|为什么还要付费|为什么要这样拍", "|") {
		if findsFault(q) {
			t.Errorf("%s: a complaint", q)
		}
	}
	reply := "我把手机全去掉，改成这样：\n【约束】仅一女一男；不出现手机。\n镜头1（0-5秒）：她推开门，抬头看他一眼。\n镜头2（5-10秒）：他转过身。"
	m := AgentMemory{}
	m.Observe(Job{ID: "a", Status: "succeeded", Input: JobInput{Kind: "chat", Purpose: "agent", Prompt: "做一条10秒的短剧"}, Result: "```plan\n" + string(Data(map[string]any{"kind": "video", "duration": 10, "title": "x", "prompt": "镜头1：她捏着手机。"})) + "\n```"}, nil)
	m.Observe(Job{ID: "b", Status: "succeeded", Input: JobInput{Kind: "chat", Purpose: "agent", Prompt: "为什么一定要突出手机呢"}, Result: reply}, nil)
	if got := m.Active().Prompt; !strings.Contains(got, "不出现手机") {
		t.Errorf("可以 would go on from %q", got)
	}
}

// Nobody says the script's labels, or another one's line with them.
func TestAScriptsLabelsAreNotSaid(t *testing.T) {
	given := ReadLines("台词：\n男的愤怒说「我没钱你就跟别人啊」\n女冷漠讽刺的说:你怕我花你的钱\n，所以一遍又一遍的告诉我，你没钱\n男的无奈说「那你想怎么样」")
	for _, said := range []string{"男的愤怒说「我没钱你就跟别人啊」女冷漠讽刺的说:你怕我花你的钱，所以一遍又一遍的告诉我，你没钱", "女冷漠讽刺的说:你怕我花你的钱，所以一遍又一遍的告诉我，你没钱"} {
		got := fitLines("镜头1：男主坐在沙发上抬头。\n镜头2：女主俯身，语速不快地开口：“"+said+"”\n镜头3：男主说：“那你想怎么样”", "台词错", given)
		if strings.Contains(got, "的说") || strings.Contains(got, "愤怒说") || !strings.Contains(got, "语速不快地开口：“你怕我花你的钱，所以一遍又一遍的告诉我，你没钱”") ||
			strings.Index(got, "“我没钱你就跟别人啊”") < 0 || strings.Index(got, "“我没钱你就跟别人啊”") > strings.Index(got, "镜头2") {
			t.Error(got)
		}
	}
	if u := sentencesOf(ReadLines("台词：\n女：哼！我说句不好听的，你想得美。\n男：你再说一遍？").Lines); len(u) == 0 || !strings.HasPrefix(u[0].Words, "哼！") {
		t.Errorf("%+v", u)
	}
}

// The picture a part would go on from shows what the user refuses: the part
// opens anew, with the people as they are there.
func TestARefusedThingIsNotCarriedOver(t *testing.T) {
	m, s := filmMemory(), partTwo()
	s.Last.Prompt = "她把一张银行卡举到他眼前。"
	m.updateRules("不要出现银行卡")
	prompt, note := bound(t, m, s, "接着拍", map[string]any{"prompt": "【衔接】以@图片2为首帧，她松手，银行卡落下。\n她转身走开。", "duration": 15, "part": 2})
	_ = note
	first, rest, _ := strings.Cut(prompt, "\n")
	if !strings.HasPrefix(first, "【衔接】人物的长相、发型、服装和所在场景沿用@图片2，图里的银行卡不带入") || strings.Contains(first, "首帧") || strings.Contains(rest, "@图片2为首帧") {
		t.Errorf("%q", prompt)
	}
	if note := m.filmNote(s, filmInput("接着拍", s), nil); !strings.Contains(note, "这一段不从那一帧接着演") {
		t.Error(note)
	}
	// Wanted after all, it may be there.
	m.updateRules("银行卡可以留着")
	if left := m.leftInFrame(s, "接着拍"); len(left) > 0 {
		t.Errorf("%q", left)
	}
	if prompt, _ = bound(t, m, s, "接着拍", map[string]any{"prompt": "【衔接】以@图片2为首帧，她松手。\n她转身走开。", "duration": 15, "part": 2}); !strings.Contains(prompt, "以@图片2为首帧，她松手") {
		t.Errorf("%q", prompt)
	}
}

// What is said once for every version is remembered; thirty faults that nobody
// wants are not, and leave room for it.
func TestStandingWishesAreKept(t *testing.T) {
	m := AgentMemory{}
	for _, q := range []string{"每个分镜都要口播，全程出镜", "话说完就结束，不要留白", "没有手机，没有卡", "不要出现人脸崩坏，五官扭曲，肢体畸形，多指，画面穿帮，镜头跳变抖动，光影忽明忽暗，模糊，低画质，变形，口播读错字"} {
		m.updateRules(AsGiven(q))
	}
	if got := strings.Join(m.Rules, "|"); got != "每个分镜都要口播|全程出镜|话说完就结束|不要留白|不要出现手机|不要出现卡|口播不要读错字" {
		t.Error(got)
	}
	m.updateRules("桌上放一部手机")
	if got := strings.Join(m.Rules, "|"); strings.Contains(got, "手机") || !strings.Contains(got, "不要出现卡") {
		t.Error(got)
	}
}
