package provider

import (
	"doubo/server/internal/core"
	"fmt"
	"strings"
	"testing"
)

// only leaves a project with these materials.
func (s *projectStory) only(assets ...string) *projectStory {
	s.t.Helper()
	row, err := s.Get(s.t.Context(), "agent_sessions", "proj")
	if err != nil {
		s.t.Fatal(err)
	}
	s.session.Assets = assets
	if _, err = s.Put(s.t.Context(), "agent_sessions", core.Record{ID: "proj", Owner: "u", Data: core.Data(s.session)}, row.Version); err != nil {
		s.t.Fatal(err)
	}
	return s
}

// longAgo is a project whose videos were sent forty messages before: the
// café's (视频2) last, and before it, with both, the noodle shop's (视频1).
func longAgo(t *testing.T, both bool) *projectStory {
	s := story(t)
	if both {
		s.save(s.turn("看看这个", "old"), "这是一家面馆。")
	} else {
		s.only("source", "actor")
	}
	s.save(s.turn("分析这个视频", "source"), "店里在卖咖啡。")
	s.save(s.turn("这是我的照片", "actor"), "收到，是一位女士。")
	for i := range 40 {
		s.save(s.turn(fmt.Sprintf("第%d个问题，直播怎么做", i)), "可以这样做。")
	}
	return s
}

// asked is a message of the newest mini-program, as its turn is run.
func (s *projectStory) asked(q string, assets ...string) core.Job {
	j := s.turn(q, assets...)
	j.Input.AgentTurn = &core.AgentTurn{Skills: []string{}, Card: true, Editors: []string{"编辑模型"}, EditVideos: []string{"视频1", "视频2"}}
	return projectTurn(s.t.Context(), s, j, true)
}

func swapOn(video, photo string) string {
	return "好的。\n```plan\n" + string(core.Data(map[string]any{"kind": "video", "title": "换人", "prompt": "参考@" + video + "，把女主换成@" + photo + "中的人物。", "duration": 10, "ratio": "9:16",
		"faceReplacement": map[string]any{"videoMode": "motion", "faces": []any{map[string]string{"role": "女主", "image": "@" + photo}}}})) + "\n```"
}

const takenTwo = "这次按项目里的视频2来；想用别的，说一下编号就行。"

// "换视频中的脸", forty messages after the video: it is still there, nobody has
// to send it again, and a plan is of that one whichever the model took.
func TestAVideoSentLongAgoIsTheOneMeant(t *testing.T) {
	for _, q := range []string{"换视频中的脸", "把视频中的脸换掉", "把视频里的人换成图片2", "帮我换脸", "把原视频里的人换成图片2"} {
		s := longAgo(t, true)
		j := s.asked(q)
		if got := s.request(j); !strings.Contains(got, "【用户说的视频】就是项目里的@视频2") || !strings.Contains(got, "不要让用户重新上传") {
			t.Errorf("%s: %s", q, got)
		}
		for _, took := range []string{"视频2", "视频1"} {
			got := markedPlan(t.Context(), s, j, swapOn(took, "图片2"))
			if !planBlock.MatchString(got) || !strings.Contains(got, "将@视频2中的女主主体替换为@图片2中的人物") || strings.Contains(got, "视频1") || !strings.HasPrefix(got, takenTwo) {
				t.Errorf("%s, taken %s: %s", q, took, got)
			}
		}
	}
	// The only video of a project needs no telling which.
	s := longAgo(t, false)
	if got := markedPlan(t.Context(), s, s.asked("换视频中的脸"), swapOn("视频1", "图片1")); !planBlock.MatchString(got) || strings.Contains(got, "这次按") || !strings.Contains(got, "将@视频1中的女主主体替换为@图片1中的人物") {
		t.Error(got)
	}
	// The words tell which of two: that one, and nothing is said of it.
	s = longAgo(t, true)
	if got := markedPlan(t.Context(), s, s.asked("把第一个视频里的人换成图片2"), swapOn("视频2", "图片2")); !strings.Contains(got, "将@视频1中的女主主体替换为@图片2中的人物") || strings.Contains(got, "这次按") {
		t.Error(got)
	}
	// A question is answered of it as well, and the user reads which it was, once.
	j := s.asked("这个视频讲了什么")
	if !strings.Contains(s.request(j), "就是项目里的@视频2") || markedPlan(t.Context(), s, j, "讲的是咖啡店。") != takenTwo+"\n\n讲的是咖啡店。" {
		t.Error(s.request(j))
	}
	if got := markedPlan(t.Context(), s, j, takenTwo+"\n\n讲的是咖啡店。"); got != takenTwo+"\n\n讲的是咖啡店。" {
		t.Error("the model said it itself:", got)
	}
}

// What the video shows was seen when it came: it is told again, not watched again.
func TestWhatAVideoShowsIsToldAgainNotWatchedAgain(t *testing.T) {
	s := story(t)
	p, calls := watching(t, s, noodles)
	first := s.turn("分析这个视频", "source")
	told(t, p, first)
	s.save(first, "店里在卖面。")
	s.save(s.turn("直播怎么做"), "可以这样做。")
	for q, knows := range map[string]bool{
		"换视频中的脸": true, "提取视频文案": true, "视频里的人穿什么衣服": true, "按视频里的台词来": true, "台词呢？": true, "帮我换脸": true, "复刻这个视频": true,
		"视频要15秒": false, "直播怎么做": false, "做一条咖啡广告视频": false, "给视频加字幕": false, "把第二个视频的背景音乐换掉": false,
	} {
		if got := told(t, p, s.asked(q)); strings.Contains(got, "招牌面来啦") != knows {
			t.Errorf("%s: %s", q, got)
		}
	}
	if *calls != 1 {
		t.Error("watched again", *calls)
	}
	// One that nobody watched yet is watched when it is asked about, once.
	s = story(t)
	p, calls = watching(t, s, noodles)
	s.save(s.turn("先放着", "source"), "好的。")
	for range 2 {
		if got := told(t, p, s.asked("分析一下视频")); !strings.Contains(got, "招牌面来啦") || *calls != 1 {
			t.Error(*calls, got)
		}
	}
}

// Two videos asked about together are both told, in the room of two notes.
func TestTwoVideosAreToldTogether(t *testing.T) {
	s := story(t)
	p, calls := watching(t, s, noodles)
	first := s.turn("看看这两个", "old", "source")
	told(t, p, first)
	s.save(first, "好的。")
	s.save(s.turn("直播怎么做"), "可以这样做。")
	for q, want := range map[string][2]bool{
		"两个视频有什么区别": {true, true}, "分析一下视频": {true, true}, "第一个视频讲了什么": {true, false}, "第二个视频讲了什么": {false, true}, "视频1和视频2的台词呢": {true, true},
		"换视频中的脸": {false, false}, // which of the two? The plan's check asks
	} {
		got := told(t, p, s.asked(q))
		if has := [2]bool{strings.Contains(got, "【视频1 的内容"), strings.Contains(got, "【视频2 的内容")}; has != want {
			t.Errorf("%s: %v\n%s", q, has, got)
		}
		if len([]rune(got)) > 2*videoNoteRunes+600 {
			t.Error(q, "takes too much room:", len([]rune(got)))
		}
	}
	if *calls != 2 {
		t.Error("watched again", *calls)
	}
}

// A video that is not there is not made up, and no other is taken for it.
func TestAVideoThatWasNeverSentIsAskedFor(t *testing.T) {
	none := story(t).only("oldpic", "actor")
	none.save(none.turn("这是我的照片", "actor"), "收到。")
	for q, missing := range map[string]bool{"分析一下视频": true, "换视频中的脸": true, "提取视频文案": true, "做一条咖啡广告视频": false, "帮我换脸": false, "视频要竖屏": false} {
		if got := none.request(none.asked(q)); strings.Contains(got, "【项目里还没有视频】") != missing {
			t.Errorf("%s: %s", q, got)
		}
	}
	s := longAgo(t, true)
	j := s.asked("第三个视频里的人换掉")
	if got := s.request(j); !strings.Contains(got, "【用户说的视频不在项目里】项目里现在有@视频1、@视频2") || j.Input.Prompt != "第三个视频里的人换掉" {
		t.Error(got)
	}
	got := markedPlan(t.Context(), s, j, swapOn("视频1", "图片2"))
	if planBlock.MatchString(got) || !strings.HasPrefix(got, "没有找到你说的那个视频，项目里现在有视频1、视频2。") || !strings.HasSuffix(got, "接下来：就用@视频2｜就用@视频1｜上传要用的视频") {
		t.Error(got)
	}
	if got := markedPlan(t.Context(), s, j, "项目里只有两个视频，你说的是哪一个？"); got != "项目里只有两个视频，你说的是哪一个？" {
		t.Error("an answer in words stays:", got)
	}
}

func TestNoVideoIsTakenForGranted(t *testing.T) {
	same := func(s *projectStory, q string, assets ...string) {
		t.Helper()
		if got := s.asked(q, assets...); got.Input.Prompt != q || got.Input.AgentTurn.Meant.Open() || got.Input.AgentTurn.Instead != "" {
			t.Error(q, "→", got.Input.Prompt, got.Input.AgentTurn.Instead)
		}
	}
	s := longAgo(t, true)
	same(s, "换视频中的脸", "old") // sent with it
	same(s, "把视频1里的脸换掉")     // named
	same(s, "做一条咖啡广告视频")     // a new one
	same(s, "视频要15秒")        // of the one to be made
	same(s, "直播怎么做")
	s.save(s.turn("做一条咖啡广告"), memoryPlan("女孩走进咖啡店，坐下喝咖啡。")) // a work from words since
	same(s, "换视频中的脸")
	same(s, "台词呢？")
	if got := s.asked("把我发的视频里的人换成图片2"); !got.Input.AgentTurn.Meant.Open() || got.Input.Prompt != "把我发的视频2里的人换成图片2" {
		t.Error("said to be the user's own:", got.Input.Prompt)
	}
	// The number that is not there is still put right first (chat_way_on_test.go).
	if got := longAgo(t, true).asked("帮我替换视频17中的人物"); got.Input.AgentTurn.Meant.Open() || !strings.Contains(got.Input.AgentTurn.Instead, "项目里没有视频17") {
		t.Error(got.Input.AgentTurn.Instead)
	}
}

// A relay chat model watches nothing: it is told the note kept of the video.
func TestARelayModelIsToldTheNoteKept(t *testing.T) {
	s := story(t)
	p, _ := watching(t, s, noodles)
	first := s.turn("分析这个视频", "source")
	told(t, p, first)
	s.save(first, "店里在卖面。")
	for _, content := range []any{"提取视频2文案", []any{map[string]any{"type": "text", "text": "提取视频2文案"}, map[string]any{"type": "image_url"}}} {
		body := map[string]any{"messages": []any{map[string]any{"role": "user", "content": content}}}
		keptNotes(t.Context(), s, s.asked("提取视频文案"), body)
		if got := string(core.Data(body)); !strings.Contains(got, "【视频2 的内容") || !strings.Contains(got, "招牌面来啦") || !strings.Contains(got, "提取视频2文案") {
			t.Error(got)
		}
		keptNotes(t.Context(), s, s.asked("直播怎么做"), body)
		if got := string(core.Data(body)); strings.Count(got, "招牌面来啦") != 1 {
			t.Error("told of no video:", got)
		}
	}
	never := story(t)
	never.save(never.turn("先放着", "source"), "好的。")
	body := map[string]any{"messages": []any{map[string]any{"role": "user", "content": "提取视频2文案"}}}
	if keptNotes(t.Context(), never, never.asked("提取视频文案"), body); strings.Contains(string(core.Data(body)), "的内容") {
		t.Error(body)
	}
}

// Which video it is in is no part of whom to replace: the 【主体】 row names the
// person, as the user or the plan calls them.
func TestWhichVideoIsNoPartOfWhoIsReplaced(t *testing.T) {
	said := planned("编辑@视频2，把女主换成@图片2中的人物。")
	for q, who := range map[string]string{
		"把视频里的人换掉": "女主", "把之前那个视频里的人换掉": "女主", "把刚才那个视频里的人换成图片2": "女主", "把第一个视频里的人换成图片2": "女主", "把刚生成的视频里的人换掉": "女主",
		"把我最开始发的那个视频里的人换成图片2": "女主", "把你生成的视频里的人换成图片2": "女主", "之前那条视频的女主换成图片2": "女主", "把我发的视频里的女主换成图片2": "女主",
		"把上面视频里的男人换掉": "男人", "把之前发的视频里面的男主换成图片2": "男主", "把上一个视频里的小女孩换成图片2": "小女孩", "把视频里穿红衣服的女生换成图片2": "穿红衣服的女生",
		"把第二个镜头里的女生换成图片2": "第二个镜头里的女生", // which shot she is in tells her from the others
	} {
		if got := filmProjectOf(t).swapped(q, said, "source", "actor"); !strings.Contains(got, "【主体】将@视频2中的"+who+"主体替换为@图片2中的人物。人脸必须优先替换，不能只换衣服。") {
			t.Errorf("%s: %s", q, got)
		}
	}
}
