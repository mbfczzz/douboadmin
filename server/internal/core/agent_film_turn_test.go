package core

import "testing"

func TestFilmSeconds(t *testing.T) {
	for q, want := range map[string]int{
		"帮我做一个3分钟的短剧":      180,
		"我要做一个三分钟的，先生成30s": 180,
		"做一分半的剧情片":         90,
		"1分30秒的故事":         90,
		"两分钟短片":            120,
		"半分钟就行":            30,
		"做个90秒的视频":         90,
		"分6段，每段30秒":        180,
		"6集，每集15秒":         90,
		"做一条15秒的广告":        15,
		"女主说：“三分钟后见”，做一条15秒的视频": 15,
		"拍一个悬疑长剧":  0,
		"2.5分钟":    150,
		"第3段改成20秒": 20,
	} {
		if got := FilmSeconds(q); got != want {
			t.Errorf("%s: %d, want %d", q, got, want)
		}
	}
}

// How long a video is, or is to be cut to, asks for no long one.
func TestLengthsOfAVideoThatIsThere(t *testing.T) {
	for _, q := range []string{"把这条3分钟的视频剪成1分钟", "帮我把这条60秒的视频配上字幕", "给这个2分钟的视频加背景音乐", "这条视频有3分钟，剪到60秒以内", "我上传了一条2分钟的视频，加字幕", "把我发的3分钟视频缩短到1分半", "剪个30秒的预告", "压缩成45秒"} {
		if WantsFilm(q, 15) || FilmSeconds(q) != 0 {
			t.Errorf("%s: %d", q, FilmSeconds(q))
		}
	}
	for q, want := range map[string]int{"这个故事要3分钟": 180, "把这个3分钟的短剧拍出来": 180, "视频时长3分钟，讲外卖员": 180, "把剧本拍成3分钟的视频": 180, "用这张图做一条60秒的视频": 60} {
		if got := FilmSeconds(q); got != want || !WantsFilm(q, 15) {
			t.Errorf("%s: %d, want %d", q, got, want)
		}
	}
}

func TestWantsFilm(t *testing.T) {
	for q, want := range map[string]bool{
		"帮我做一个3分钟的短剧，讲外卖员救人": true,
		"我想做长剧":                   true,
		"拍一个连续剧，古装宫斗":             true,
		"分成4段拍，讲一对情侣重逢":           true,
		"每段30秒，一段一段生成":            true,
		"做一个60秒的产品故事":             true, // longer than one video
		"先拍第一集":                   true,
		"做一条15秒的短剧":               false,
		"做一条30秒的广告":               false, // one video can last that long
		"帮我做一条咖啡广告":               false,
		"女主说：“我等了你三分钟”，做一条15秒的视频": false,
		"生成一个视频，讲三个人的故事":          false,
		"按这个生成":                   false,
		"把第二个镜头改短":                false,
		"每个镜头5秒，做一条15秒的":          false,
		"三段式穿搭，一条视频15秒":           false,
		"做一条30秒的视频，分三段：开场、过程、结尾":  false,
		"保温杯能保温12小时，做个带货视频":       false,
		"做一条15秒视频，展示这段舞蹈":         false,
		"把视频剪短一点，3分钟太长了，做成15秒":    true, // unclear: the model decides
		"帮我写一个5分钟的演讲稿":            true, // no plan comes of it
		"30秒以内讲清楚这款杯子，分三个卖点":      false,
		"帮我做4条带货视频，每条15秒":         false, // four works, not parts of one
		"生成3个不同的奶茶广告视频，每个10秒":     false,
		"做5段不同的奶茶广告":              false,
		"做4个视频，每个30秒，连起来讲一个故事":    true,
		"生成一张海报，分三段文字":            false,
		"做一个3分钟的短剧，先出一张海报":        true,
		"视频时长1分钟以内":               false,
		"做个3分钟以内的短剧":              true,
	} {
		if got := WantsFilm(q, 30); got != want {
			t.Errorf("%s: %v, want %v", q, got, want)
		}
	}
}

func TestGoesOn(t *testing.T) {
	yes := []string{
		"接着拍第2段", "接着拍", "继续往下拍30秒", "下一段", "再生成一个30s的", "再来30秒", "再来一段", "拍第二集",
		"接上一段，女主推门出去", "用上一个视频的最后一帧继续", "后面的剧情也拍出来", "剩下的剧情接着拍", "续拍15秒", "往下演",
		"把这个视频延长15秒", "继续生成下一个30秒", "然后再生成一个30s的跟上一段连起来", "接着刚才的视频拍", "继续生成下一段",
		"接下来拍第3段", "第2段", "续集", "以上一段的尾帧为首帧", "接着上一个视频，女主走进电梯", "再接一段打斗的", "继续这个剧情，写第3段",
		"再生成一个30秒的，和上一个衔接", "下个视频接着演", "好的，拍下一集",
		"第二段拍他们在咖啡馆见面", "第2段：女主走进咖啡馆", "好的，第三段他们和好", "让故事继续", "剧情往下走", "延续刚才的剧情", "人物不变，继续下一个场景", "用刚才视频的尾帧作为首帧",
		"下一个视频女主去医院", "用尾帧做下一条", "给我拍个大结局", "最后一段拍大结局", "给这个故事加个结局", "接着拍图书馆里的一幕", "继续讲广告公司的故事", "接着拍一个女主回家的镜头",
		"接着做剩下的", "接着做后面的", "继续做我的视频", "接着做她回家的", "接着做一条30秒的", "接着拍一条女主哭的", "继续生成完整的", "接着拍雨夜的", "接下来做结局的",
	}
	no := []string{
		"下一个视频做洗面奶的广告", "下个视频拍口红，换个主角", "下一个视频做一条洗面奶广告", "接着拍新产品", "接着做一条口红的", "接下来做防晒霜的", "接着做下一个产品", "下一个视频做洗面奶的", "继续做下一款",
		"再来一条", "再做一个15秒的版本", "继续优化提示词", "接着上次的方案改一下", "继续修改", "下一步怎么做", "第二段台词太长，改短",
		"再做一条15秒的奶茶广告", "再加一段旁白", "再加一段背景音乐", "换个风格再来一条30秒的", "重新生成", "这段视频讲了什么",
		"帮我做一条咖啡广告", "把上一条的字幕去掉", "女主说：“接着拍吧”", "继续", "下一个问题", "生成一个30秒的视频", "接着给我讲讲怎么用",
		"接下来做一个奶茶广告", "接着做个新的视频，主题是健身", "继续做一个产品视频", "接下来生成一张海报", "接着生成一张图", "继续做，换个主题，讲环保", "第二段要去掉字幕", "做一条30秒短剧，加个结局", "接下来女主发现了真相",
	}
	for _, q := range yes {
		if !GoesOn(q, false) {
			t.Errorf("%s: not seen to go on", q)
		}
	}
	// With nothing after them these name no video or part: the next part only right after a video was made,
	// else the plan on the screen, or a reply that was cut off, is what is gone on with.
	for _, q := range []string{"只用图片，继续生成", "继续生成，时长改成10秒", "继续做，把猫换成狗", "继续写", "接着写", "好的，继续生成吧", "接着做"} {
		if GoesOn(q, false) || !GoesOn(q, true) {
			t.Errorf("%s: %v with no video just made, %v right after one", q, GoesOn(q, false), GoesOn(q, true))
		}
	}
	for _, q := range no {
		if GoesOn(q, false) {
			t.Errorf("%s: taken to go on", q)
		}
	}
	for q, want := range map[string]bool{"继续": true, "好的，继续吧": true, "接着来": true, "然后呢": true, "可以": false, "继续优化一下提示词": false,
		"接下来女主发现了真相": true, "后面让男主道歉": true, "下一条": true, "视频太短了，再长一点": true, "加长一点": true, "把刚才的视频延长到60秒": true,
		"然后女主的衣服换成红色": false, "旁白再长一点": false, "然后加字幕": false, "接下来做一个奶茶广告": false} {
		if got := GoesOn(q, true); got != want {
			t.Errorf("%s after a video: %v, want %v", q, got, want)
		}
	}
}

func TestFilmAsides(t *testing.T) {
	for q, want := range map[string]bool{
		"接着拍第2段": true, "第二段女主去医院": true, "台词改短一点": true, "女主推开门，看见妈妈": true,
		"给这部剧写三个标题": false, "帮我写发布文案": false, "只要提示词，不要出方案": false,
	} {
		if got := AsksFilm(q); got != want {
			t.Errorf("%s asks for the drama: %v, want %v", q, got, want)
		}
	}
	for q, want := range map[string]bool{
		"第二段不用接上一段": true, "这段重新开场": true, "接着拍，不要用尾帧": true, "接着拍，不要参考图": true,
		"接着拍": false, "用上一段的尾帧接着拍": false, "不要重复上一段的动作": false,
	} {
		if got := StandsApart(q); got != want {
			t.Errorf("%s stands apart: %v, want %v", q, got, want)
		}
	}
	for q, want := range map[string]bool{
		"从这张图接着拍": true, "接着这张往下拍": true, "这张图做首帧，拍第二段": true, "用它作为下一段的首帧": true,
		"第二段用这张图做背景": false, "接着拍，女主换成这张照片的衣服": false,
	} {
		if got := StartsFrom(q, false); got != want {
			t.Errorf("%s starts from the picture: %v, want %v", q, got, want)
		}
	}
	for q, want := range map[string]bool{ // sent with a 截帧
		"接着拍": true, "接着拍第2段，女主跑出去": true, "接着拍，用这张图做背景": false, "第二段的场景参考这张图": false, "下一段女主穿这张图里的衣服": false, "做一张海报": false,
	} {
		if got := StartsFrom(q, true); got != want {
			t.Errorf("%s starts from the frame: %v, want %v", q, got, want)
		}
	}
	for q, want := range map[string]bool{ // a video came with it
		"接着这个视频往下拍": true, "把@视频1延长15秒": true, "从 @视频 1 的结尾接着拍": true, "这个视频继续往下拍": true,
		"接着拍，运镜参考@视频1": false, "接着拍第2段，动作模仿这个视频": false, "这条视频讲了什么": false,
	} {
		if got := GoesOnFrom(q, true); got != want {
			t.Errorf("%s goes on from the video: %v, want %v", q, got, want)
		}
	}
	if !GoesOnFrom("接着拍30秒", false) || GoesOnFrom("分析这个视频", false) {
		t.Error("the only video there is")
	}
}

func TestWhatNeedsNoPart(t *testing.T) {
	for q, want := range map[string]bool{"谢谢": true, "太棒了！": true, "好的，谢谢你": true, "不错": true, "好的，继续": false, "不错，接着拍": false, "好看吗": false, "可以，下一个": false, "行李箱换成红色": false} {
		if got := SmallTalk(q); got != want {
			t.Errorf("%s: %v, want %v", q, got, want)
		}
	}
	for q, want := range map[string]bool{"第3段和第2段接不上": true, "重新生成第一段，女主换个发型": true, "删掉第3段": true, "分成4段拍，讲一对情侣重逢": false, "做一个6段的故事": false, "拍第一集": false, "分6段，每段30秒": false} {
		if got := OfParts(q); got != want {
			t.Errorf("%s speaks of parts there are: %v, want %v", q, got, want)
		}
	}
}

func TestNextPart(t *testing.T) {
	made := func(parts ...int) AgentMemory {
		m := AgentMemory{FilmState: FilmState{Film: &Film{Parts: make([]FilmPart, 6)}}}
		for _, p := range parts {
			m.take(p, "video"+string(rune('0'+p)), FilmStart{})
		}
		return m
	}
	draft := func(m AgentMemory, part int, from string) AgentMemory {
		m.Draft = MemoryWork{JobID: "chat", Kind: "video", Part: part, FilmStart: FilmStart{From: from}}
		return m
	}
	for _, c := range []struct {
		name string
		m    AgentMemory
		q    string
		want int
	}{
		{"nothing made", made(), "开始吧", 1},
		{"after the first", made(1), "接着拍", 2},
		{"named", made(1, 2), "第一段重新写", 1},
		{"no such part", made(1, 2), "拍第20241224段", 7},
		{"further than there is", made(1, 2), "拍第20段", 7},
		{"named second", made(1, 2, 3), "第2段重拍", 2},
		{"on from the first", made(1), "接着第一段拍下一段", 2},
		{"on from an earlier one", made(1, 2, 3), "接着第2段往下拍", 3},
		{"both named", made(1, 2, 3), "接着第2段拍第3段", 3},
		{"the next one by its number", made(1, 2), "接着第3段拍", 3},
		{"from one part on", made(1, 2, 3), "从第2段接着往下演", 3},
		{"again from one part on", made(1, 2, 3), "从第2段开始重拍", 2},
		{"the first again: the second goes on from it anew", made(2, 1), "接着拍", 2},
		{"the last one again", made(1, 2), "不满意，重拍", 2},
		{"the last one once more", made(1, 2), "再来一版", 2},
		{"the first again, not made yet", made(), "重新写", 1},
		{"again, then on", made(1, 2), "重新想一下，接着拍下一段", 3},
		{"a pending plan is changed", draft(made(1), 2, "video1"), "台词改短一点", 2},
		{"past a pending plan", draft(made(1), 2, "video1"), "接着拍下一段", 3},
		{"past the first plan, not made", draft(made(), 1, ""), "接着拍", 2},
		{"a plan written before its picture could be had", draft(made(1), 2, ""), "接着拍", 2},
		{"a plan that starts from an older take", draft(made(2, 1), 2, "older"), "接着拍", 2},
	} {
		if got := c.m.NextPart(c.q); got != c.want {
			t.Errorf("%s (%s): part %d, want %d", c.name, c.q, got, c.want)
		}
	}
}
