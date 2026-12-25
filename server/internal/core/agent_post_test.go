package core

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"
)

func testReel(tools PostTools) *Reel {
	return &Reel{Tools: tools, Told: true, Sounds: map[string]string{"音频1": "song"}, Videos: []ReelVideo{
		{Name: "视频1", Asset: "own", Seconds: 32, What: "用户上传"},
		{Name: "成片1", Asset: "a1", Seconds: 15, What: "第1段「雨夜」", Part: 1, Until: 13.2},
		{Name: "成片2", Asset: "old2", Seconds: 15, What: "第2段（旧版）"},
		{Name: "成片3", Asset: "a2", Seconds: 15, What: "第2段「重逢」", Part: 2},
		{Name: "成片4", What: "第3段", Part: 3},
	}}
}

var allTools = PostTools{Erase: true, Hear: true, Dub: true, Translate: true, Separate: true}

func postReply(plan string) string { return "先拼起来。\n\n```plan\n" + plan + "\n```" }

func boundPost(t *testing.T, r *Reel, plan string) (string, JobInput, map[string]any) {
	t.Helper()
	out := r.BindPost(postReply(plan))
	at, fields := lastPostPlan(out)
	if at == nil {
		return out, JobInput{}, nil
	}
	var in JobInput
	if err := json.Unmarshal(Data(fields["input"]), &in); err != nil {
		t.Fatal(err)
	}
	return out, in, fields
}

// The whole film from what a model writes: each part's own video, cut where
// the next one goes on from it, in one job the client sends as it is.
func TestAPostPlanBecomesOneJob(t *testing.T) {
	out, in, fields := boundPost(t, testReel(allTools), `{"kind":"post","title":"雨夜成片","clips":[{"video":"第1段"},{"video":"@成片 3","from":0,"to":"15秒"}],
		"joint":"淡入淡出","ratio":"横屏","erase":true,"effects":"雨声、脚步声","music":{"note":"舒缓的钢琴","volume":25},"narration":{"text":"那一夜，雨下了很久。","voice":"低沉的“男声”"},
		"translate":"英文","subtitles":{"auto":true,"position":"底部"},"titleText":"雨夜来电"}`)
	p := in.Post()
	if p == nil || in.Model != MixModelID || !slices.Equal(in.Assets, []string{"a1", "a2"}) || p.Clips[0] != (PostClip{Asset: 0, To: 13.2}) || p.Clips[1] != (PostClip{Asset: 1}) {
		t.Fatalf("%s %+v", out, p)
	}
	if p.Joint != PostFade || in.Ratio != "16:9" || !p.Erase || p.Translate != "英语" || in.Voice != "低沉的男声" || p.Subtitles == nil || p.Subtitles.Position != "bottom" ||
		!in.Mix.AIMusic || in.Mix.MusicNote != "舒缓的钢琴" || in.Mix.MusicVolume != 0.25 || p.Title != "雨夜来电" {
		t.Fatalf("%s", Data(in))
	}
	if steps := fmt.Sprint(fields["steps"]); steps != "[拼接 2 段 剪辑 淡出淡入转场 改成 16:9 去字幕 翻译成英语 配音效 配乐 旁白 加字幕 加片名]" || fields["prompt"] != nil || fields["duration"] != 28.2 {
		t.Error(steps, fields["prompt"], fields["duration"])
	}
	// The next turn is shown what the model wrote, not what the client sends.
	again := WithoutPostInput(out)
	if strings.Contains(again, `"input"`) || strings.Contains(again, "a1") || !strings.Contains(again, "成片3") || !strings.HasPrefix(again, "先拼起来。") {
		t.Error(again)
	}
}

func TestAPostPlanKeepsToWhatCanBeDone(t *testing.T) {
	out, in, fields := boundPost(t, testReel(PostTools{}), `{"kind":"post","clips":[],"erase":true,"effects":"雨声","music":true,"subtitles":true,"speed":1.5,"voice":"vocal"}`)
	if in.Mix == nil || in.Mix.Post.Speed != 1.5 || in.Mix.Post.Erase || in.Mix.AIMusic || in.Mix.Post.Subtitles != nil || in.Assets[0] != "a2" || fields["effects"] != nil ||
		!strings.Contains(out, "去字幕、配音效、生成配乐、分离人声、自动识别字幕现在还做不了，已经从方案里去掉。") {
		t.Fatal(out)
	}
	for plan, want := range map[string]string{
		`{"kind":"post","effects":"雨声"}`:                                   "配音效现在还做不了，这条视频先保持原样",
		`{"kind":"post","clips":[{"video":"成片2"}]}`:                        "想怎么处理这条视频",
		`{"kind":"post","clips":[{"video":"成片9"}],"speed":2}`:              "没找到要处理的是哪条视频",
		`{"kind":"post","clips":[{"video":"第三段"}],"speed":2}`:              "还在生成",
		`{"kind":"post","clips":[{"video":"成片1","from":20}]}`:              "一共 15 秒",
		`{"kind":"post","clips":[{"video":"成片1"}],"speed":4}`:              "0.5 到 2 倍",
		`{"kind":"post","clips":[{"video":"成片1"}],"music":{"file":"音频7"}}`: "找到这段音乐现在还做不了",
	} {
		out := testReel(PostTools{}).BindPost(postReply(plan))
		if HasPostPlan(out) || !strings.Contains(out, want) || strings.Contains(out, "```") {
			t.Errorf("%s: %s", plan, out)
		}
	}
	_, in, _ = boundPost(t, testReel(PostTools{}), `{"kind":"post","video":"视频1","from":"0:05","to":"0:20","music":{"file":"@音频1","volume":0.5},"subtitles":{"lines":[{"at":1,"to":3,"text":"你好"},{"at":2,"to":5,"text":"再见"}]}}`)
	if in.Mix == nil || in.Mix.Music != "asset:song" || in.Mix.MusicVolume != 0.5 || in.Mix.Post.Clips[0] != (PostClip{From: 5, To: 20}) || in.Mix.Post.Subtitles.Lines[1].At != 3 {
		t.Fatalf("%s", Data(in))
	}
	if other := "```plan\n{\"prompt\":\"一只猫\"}\n```"; testReel(allTools).BindPost(other) != other || HasPostPlan(other) {
		t.Error("a generation was taken for 后期")
	}
	if out = (*Reel)(nil).BindPost(postReply(`{"kind":"post","speed":2}`)); HasPostPlan(out) {
		t.Error(out)
	}
	// With no video to speak of, that is what is said, however the plan named it.
	unread := []ReelVideo{{Name: "视频1", Asset: "own", What: "用户上传"}}
	for want, videos := range map[string][]ReelVideo{"项目里还没有可以处理的视频": nil, "还在生成": {{Name: "成片1", What: "第1段", Part: 1}}, "读不出那条视频的时长": unread} {
		for _, plan := range []string{`{"kind":"post","speed":2}`, `{"kind":"post","from":2,"to":5}`, `{"kind":"post","clips":[{"video":"` + "第1段" + `"}],"speed":2}`} {
			r := &Reel{Tools: allTools, Told: true, Videos: videos}
			if len(videos) > 0 && videos[0].Part == 0 {
				plan = strings.Replace(plan, "第1段", "视频1", 1)
			}
			if out := r.BindPost(postReply(plan)); HasPostPlan(out) || !strings.Contains(out, want) || strings.Contains(out, "请选择") {
				t.Errorf("%s with %d videos: %s", plan, len(videos), out)
			}
		}
	}
}

func TestTheReelIsToldAndSpokenOf(t *testing.T) {
	r := testReel(allTools)
	r.Videos[3].Seen = "0–6秒 她推开门"
	note := r.Note()
	for _, want := range []string{"成片1：第1段「雨夜」，15秒（下一段从它的第13.2秒接起，拼接时 to 写 13.2）", "成片4：第3段（还在生成", "看完整条成片3后的记录", "她推开门"} {
		if !strings.Contains(note, want) {
			t.Error("missing", want, "in", note)
		}
	}
	if got := r.Say("把成片1和 @成片3 接上，成片2不用，成片8没有"); got != "把第1段和 第2段 接上，之前的那条不用，成片8没有" {
		t.Error(got)
	}
	for q, want := range map[string]string{"把第1段结尾剪掉": "成片1", "给@视频1去字幕": "视频1", "每段都看一下有没有问题": "成片1 成片3", "太拖了": "成片3", "第一段和第二段接得自然吗": "成片1 成片3"} {
		if got := strings.Join(r.Watched(q, 3), " "); got != want {
			t.Errorf("%s: %s", q, got)
		}
	}
	if takes, ok := r.Takes(); len(takes) != 2 || !ok {
		t.Error(takes, ok)
	}
	if rules := (PostTools{}).Rules(); strings.Contains(rules, "effects：") || strings.Contains(rules, "translate：") || !strings.Contains(rules, "titleText") {
		t.Error(rules)
	}
}

func TestWhatAsksForPost(t *testing.T) {
	for _, q := range []string{"把这几段拼起来", "加个字幕", "给刚才的视频配个音效", "去掉字幕", "剪掉前面两秒", "改成横屏", "太慢了，快一点", "这个声音太吵了", "帮我合成一个完整的视频", "背景音乐小声点", "翻译成英文", "开头的黑屏不要", "配个解说",
		"给它配个音", "配上脚步声和雨声", "加上掌声", "去掉杂音", "只要前10秒", "只留中间那段", "留下第3到第8秒", "做成竖屏发抖音", "第2段放到最前面", "换一下顺序", "每段之间加淡入淡出", "不要音乐了", "用我上传的音频当背景音乐",
		"第一段音乐太吵", "听不清说什么", "剪个精彩片段出来", "做成抖音的尺寸", "只保留人声", "去掉字幕，声音不变"} {
		if !AsksPost(q) {
			t.Error("not 后期:", q)
		}
	}
	for _, q := range []string{"生成一只猫", "换成图片1的女生", "接着拍下一段", "你好", "第3段只要15秒", "第2段把花放在桌上", "加入一个唱歌的小女孩",
		"保留原声", "声音和原片一样", "把背景换成海边，声音不变", "开场3秒要抓人，整条30秒", "女主剪个短发"} {
		if AsksPost(q) {
			t.Error("后期:", q)
		}
	}
	for _, q := range []string{"看看有没有穿帮", "剪成15秒的精华", "把说错的部分去掉", "两段接得自然吗", "给这条视频写一段旁白并配音", "配个解说"} {
		if !AsksToSee(q) {
			t.Error("answered blind:", q)
		}
	}
	for q, want := range map[string]bool{"有没有问题": true, "怎么样": true, "哪里需要改": true, "帮我检查一下": true, "讲了什么": true, "帮我看看提示词有没有问题": false, "谢谢": false, "接着拍": false} {
		if AsksToJudge(q) != want {
			t.Error("judged of what was just made:", q, !want)
		}
	}
	for q, want := range map[string]bool{"再做一条视频，内容讲妈妈教孩子做饭": true, "拍一个新的，要自然": true, "看看哪里不对": false, "做一个精华版": false, "写一段旁白": false} {
		if MakesNew(q) != want {
			t.Error("another video:", q, !want)
		}
	}
	for _, q := range []string{"拼起来配个钢琴曲", "加旁白：那一夜，雨下了很久", "加一段旁白“那一夜，雨下了很久”"} {
		if AsksToSee(q) {
			t.Error("watched for nothing:", q)
		}
	}
	for _, q := range []string{"给刚才的视频加字幕", "背景音乐换成钢琴", "把第1段和第2段拼成一条，配上雨声", "改成竖屏", "做一个完整版，加片名", "出一版带英文字幕的", "看完这条视频，写一段贴合画面的旁白，配音并加上字幕", "给它来一首轻快的音乐", "写一句片名放在开头，做个片头"} {
		if !PostOnly(q) {
			t.Error("took for a generation:", q)
		}
	}
	for _, q := range []string{"换成图片1的女生，再加字幕", "场景改到海边，配音乐", "重新生成一条，不要字幕", "接着拍", "做一个3分钟的短剧，要有字幕和背景音乐", "来一条带字幕的口播", "做一个有旁白的探店视频", "来一条音乐短片", "写一段旁白，再拍一条新的", "做一个历史解说视频", "加入一个唱歌的小女孩", "把两张图拼成一张"} {
		if PostOnly(q) {
			t.Error("took for 后期 alone:", q)
		}
	}
	for q, want := range map[string]bool{"看看这条视频怎么样": true, "第2段有没有穿帮": true, "结尾是不是太突然": true, "看看提示词有没有问题": false, "帮我看看脚本的结尾": false, "做一条节奏快一点的奶茶广告": false} {
		if AsksOfVideo(q) != want {
			t.Error(q)
		}
	}
	if got := testReel(allTools).Say("成片1分钟以内最合适，成片1很好"); got != "成片1分钟以内最合适，第1段很好" {
		t.Error(got)
	}
	broken := RepairPlan("```plan\n{\"kind\":\"post\",\"titleText\":\"他说\"你好\"\",}\n```")
	if !HasPostPlan(broken) {
		t.Error(broken)
	}
}

func TestWordsThatFitTwoChoicesMeanOne(t *testing.T) {
	for range 20 { // the same each time
		for said, want := range map[string]string{
			"黑底白字，底部居中": "box bottom", "顶部居中的黄色大字": "bold top large", "居中，白色大字": "classic middle large", "白字黑边": "classic",
			"字小一点": "small", "大小正常": "normal", "画面中间": "middle",
		} {
			words, got := saidSubtitles(said), []string{}
			for _, key := range []string{"style", "position", "size"} {
				if word, ok := words[key].(string); ok {
					got = append(got, word)
				}
			}
			if strings.Join(got, " ") != want {
				t.Fatalf("%s is %q, want %q", said, got, want)
			}
		}
		for said, want := range map[string]string{"中文翻成英文": "英语", "翻译成普通话": "普通话", "日语": "日语"} {
			if got := wordFor(said, postWords.language); got != want {
				t.Fatalf("%s is %q", said, got)
			}
		}
		if wordFor("竖版3:4", postWords.ratio) != "3:4" || wordFor("保留人声，去掉伴奏", postWords.voice) != "vocal" || wordFor("右下角", postWords.corner) != "bottom-right" {
			t.Fatal("a shape, a voice or a corner is misread")
		}
	}
}

// A tap on a video and "这条视频": the plan is for that one, though its writer
// took a newer version of it. Words that name another video, a plan of
// several, or a change to a finished 后期 stay as written. A plan given up
// for another in the same reply is not shown beside it.
func TestAPlanIsForTheVideoTheUserTapped(t *testing.T) {
	for name, c := range map[string]struct {
		about, said, plan string
		assets            []string
	}{
		"tapped, a newer one written":   {"成片2", "看完这条视频，写一段贴合画面的旁白", `{"kind":"post","clips":[{"video":"成片3"}],"speed":1.5}`, []string{"old2"}},
		"…twice, to cut its middle out": {"成片2", "把这条剪短一点", `{"kind":"post","clips":[{"video":"成片3","to":4},{"video":"成片3","from":8}]}`, []string{"old2"}},
		"the user's own":                {"视频1", "把这条视频调亮", `{"kind":"post","clips":[{"video":"第2段"}],"look":"调亮"}`, []string{"own"}},
		"none written":                  {"成片2", "这条加快一点", `{"kind":"post","speed":1.5}`, []string{"old2"}},
		"another named in the words":    {"成片2", "把成片3加快一点", `{"kind":"post","clips":[{"video":"成片3"}],"speed":1.5}`, []string{"a2"}},
		"a part named in the words":     {"成片2", "把第2段加快一点", `{"kind":"post","clips":[{"video":"第2段"}],"speed":1.5}`, []string{"a2"}},
		"several joined":                {"成片2", "把这条接在第1段后面", `{"kind":"post","clips":[{"video":"第1段"},{"video":"成片2"}]}`, []string{"a1", "old2"}},
		"no tap":                        {"", "把这条视频加快一点", `{"kind":"post","clips":[{"video":"成片3"}],"speed":1.5}`, []string{"a2"}},
		"the tapped one still made":     {"成片4", "把这条视频加快一点", `{"kind":"post","clips":[{"video":"成片3"}],"speed":1.5}`, []string{"a2"}},
	} {
		r := testReel(allTools)
		r.About, r.Said = c.about, c.said
		out, in, _ := boundPost(t, r, c.plan)
		if !slices.Equal(in.Assets, c.assets) {
			t.Errorf("%s: works on %v, want %v\n%s", name, in.Assets, c.assets, out)
		}
	}
	r := testReel(allTools)
	r.About, r.Said = "成片2", "看完这条视频，写一段旁白"
	out := r.BindPost("先写一版。\n\n```plan\n{\"kind\":\"post\",\"clips\":[{\"video\":\"成片3\"}],\"narration\":{\"text\":\"太长的一版\"}}\n```\n\n精简后：\n\n```plan\n{\"kind\":\"post\",\"clips\":[{\"video\":\"成片3\"}],\"speed\":1.5}\n```")
	if strings.Count(out, "```plan") != 1 || strings.Contains(out, "太长的一版") || !strings.Contains(out, "先写一版。") || !strings.Contains(out, "精简后：") || !strings.Contains(out, `"old2"`) {
		t.Errorf("one reply shows one plan:\n%s", out)
	}
}
