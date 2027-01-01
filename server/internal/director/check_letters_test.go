package director

import (
	"strings"
	"testing"
)

// Who has which picture is as the user wrote it, however they put the two
// beside each other.
func TestPicturesAreNotCrossed(t *testing.T) {
	right, wrong := film("妈妈=图片1 儿子=图片2", say("妈妈推门，儿子抬头。")), film("妈妈=图片2 儿子=图片1", say("妈妈推门，儿子抬头。"))
	for _, message := range []string{"图1是妈妈，图2是儿子", "图1妈妈 图2儿子", "妈妈用图1 儿子用图2", "图片1 是妈妈；图片2 是儿子"} {
		if got := told(storyFacts(message).Check(right, Plan{}, nil, nil)); got != "" {
			t.Errorf("%s: %s", message, got)
		}
		if got := told(storyFacts(message).Check(wrong, Plan{}, nil, nil)); !strings.Contains(got, "用户写的是「妈妈」用图片1，方案给的是图片2") {
			t.Errorf("%s: %q", message, got)
		}
	}
	e := edit(t, `{"set":{"cast":[{"name":"妈妈","files":["图片3"]},{"name":"儿子","files":["图片2"]}]}}`)
	p, _ := e.Apply(right)
	f := storyFacts("图1是妈妈，图2是儿子", "妈妈换成这张")
	if f.Attached = []string{"图片3"}; told(f.Check(p.Tidy(), right, nil, &e)) != "" {
		t.Fatal(told(f.Check(p.Tidy(), right, nil, &e)))
	}
}

// Words for the picture are the user's to the letter: a shop's name above all.
func TestALetterOnThePictureIsMissed(t *testing.T) {
	shop := func(words string) Plan {
		p := film("老板=", say("老板收起花架，画面中间打出“"+words+"”。"))
		p.Captions = "only"
		return p
	}
	f := storyFacts("最后出我们店名 阿梅花坊，再打一行 开业全场八五折")
	for words, want := range map[string]string{"阿梅花坊": "", "阿美花坊": "差了字", "开业全场八五折": "", "开业全场七五折": "「开业全场八五折」差了字", "欢迎光临": ""} {
		if got := told(f.Check(shop(words), Plan{}, nil, nil)); (got == "") != (want == "") || !strings.Contains(got, want) {
			t.Errorf("%s: %q", words, got)
		}
	}
}

// None are wanted but those on a thing in the picture: the prompt says both.
func TestWordsOnAThingAreNoCaptions(t *testing.T) {
	cake := film("乐乐=图片1", say("画面中间一个奶油蛋糕，上面写着“乐乐生日快乐”，乐乐许愿。"))
	cake.Captions = "none"
	if got := told(storyFacts("不要字幕 蛋糕上写着乐乐生日快乐").Check(cake, Plan{}, nil, nil)); got != "" {
		t.Fatal(got)
	}
	for _, captions := range []string{"none", "only"} {
		c, _ := cardOf(t, storyFacts(), Plan{Kind: "image", Picture: "老街上的裁缝铺，门头招牌写着“阿芳裁缝”。", Captions: captions})
		if strings.Contains(c.Prompt, "不出现任何文字") || !strings.Contains(c.Prompt, "只有写明的那几个字") {
			t.Errorf("%s: %q", captions, c.Prompt)
		}
	}
	for _, picture := range []string{"女孩对着镜头比“耶”，背景是海边。", "橘猫“大橘”趴在窗台上。"} { // no words to be written there
		if c, _ := cardOf(t, storyFacts(), Plan{Kind: "image", Picture: picture, Captions: "none"}); !strings.Contains(c.Prompt, "不出现任何文字") {
			t.Error(c.Prompt)
		}
	}
	// A wish that only the list of wishes has is in no prompt.
	p := film("女生=图片2", say("女生走过咖啡店门口。"))
	p.Asks = []string{"人物用图2", "画面不要字幕"}
	if got := told(storyFacts("另外拍一条新的 人用图2").Check(p, Plan{}, nil, nil)); !strings.Contains(got, "captions 却没有填") {
		t.Fatal(got)
	}
}

// What the model tells the user itself is not asked about: a line that it took
// out on purpose, a file that it did not use.
func TestWhatTheUserIsToldIsNotAskedAbout(t *testing.T) {
	was := homework()
	f := storyFacts("妈妈：作业写完了吗？儿子：写完了。妈妈：那这是什么？儿子：这是明天的。", "第一句删了，图3是我家客厅")
	f.Attached = []string{"图片3"}
	e := edit(t, `{"shots":[{"no":1,"lines":[]}]}`)
	p, _ := e.Apply(was)
	for reply, want := range map[string]string{"第一句删掉了，图3要用在哪里？": "", "第一句删掉了。": "图片3没有用上", "改好了，图3先没用。": "去掉的是用户给的台词", "第一句删掉了，图31不用。": "图片3没有用上"} {
		if f.Told = reply; !strings.Contains(told(f.Check(p.Tidy().Timed(was), was, nil, &e)), want) || want == "" && told(f.Check(p.Tidy().Timed(was), was, nil, &e)) != "" {
			t.Errorf("%s: %q", reply, told(f.Check(p.Tidy().Timed(was), was, nil, &e)))
		}
	}
}
