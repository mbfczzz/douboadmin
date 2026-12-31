package core

import (
	"slices"
	"strings"
	"testing"
)

func TestEpisodeHeadingAfterTwoClips(t *testing.T) {
	m := wholeFilm()
	m.Film.Parts = m.Film.Parts[:2]
	m.Takes = m.Takes[:2]
	q := "第2集《空信封》\n0-5秒：邮差走来。\n5-15秒：拆开信。"
	if m.NextPart(q) != 3 || m.NextPart("第二集《空信封》太短了") != 2 || m.NextPart("重拍第二集") != 2 {
		t.Fatal(m.NextPart(q))
	}
	step := &FilmStep{Part: 3, Lengths: []int{15}}
	in := filmInput(q, step)
	reply := filmReply(map[string]any{"kind": "video", "duration": 15, "title": "信", "part": 2, "prompt": "邮差取出信。", "film": Film{Title: "新的旅程", Parts: []FilmPart{{Title: "信", Seconds: 15, Story: "送到门口"}}}})
	if m.PlannedPart(reply, in) != 3 {
		t.Error("a new title restarted the story")
	}
	got := m.BindFilm(reply, in, filmHave)
	f, part, _ := planFilm(got)
	if f == nil || len(f.Parts) != 3 || part != 3 || !strings.HasPrefix(f.Parts[2].Title, "第2集") {
		t.Fatal(got)
	}
	m.Film = f
	m.take(3, "more", FilmStart{})
	q = "剩下的15秒也出分镜，生成视频，要连贯上"
	if m.NextPart(q) != 4 {
		t.Fatal("second half", m.NextPart(q))
	}
	step.Part = 4
	m.Film = m.outlineFor(nil, step, MemoryWork{Title: "回信", Duration: 15}, q)
	m.take(4, "end", FilmStart{})
	if !strings.HasPrefix(m.Film.Parts[3].Title, "第2集") || m.NextPart("第3集《回家》\n0-3秒：出门") != 5 || m.NextPart("重拍第2集") != 3 {
		t.Error(m.Film.Parts)
	}
}

func TestPastDistinctEpisodesAreNotRetakes(t *testing.T) {
	var m AgentMemory
	log := func(id, q string, part int) {
		t.Helper()
		reply := filmReply(map[string]any{"kind": "video", "prompt": "小镇", "title": "车站", "duration": 15, "part": part,
			"film": Film{Title: "车站", Parts: []FilmPart{{Title: "到站", Story: "下车"}, {Title: "来信", Story: "取信"}, {Title: "回信", Story: "写信"}}}})
		m.Observe(Job{ID: "q" + id, Input: JobInput{Kind: "chat", Prompt: q}, Result: reply, Status: "succeeded"}, nil)
		m.Observe(Job{ID: id, Input: JobInput{Kind: "video", Part: part, Duration: 15, Prompt: "小镇"}, Status: "succeeded"}, nil)
	}
	log("a", "第1集《发车》", 1)
	log("b", "接着拍下半段", 2)
	log("c", "第2集《空信封》\n0-3秒：旅人走近", 2)
	log("d", "剩下的15秒也出分镜，生成视频，要连贯上", 3)
	log("e", "第3集《旧邮筒》\n0-3秒：旅人读信", 3)
	for i, k := range []string{"a", "b", "c", "d", "e"} {
		if m.Video(i+1) != ResultID(k) {
			t.Fatalf("part %d: %+v %+v", i+1, m.Takes, m.Film)
		}
	}
}

func TestJoinCompleteDramaKeepsAllTakes(t *testing.T) {
	r := testReel(allTools)
	r.Videos[4].Seconds, r.Videos[4].Asset = 15, "a3"
	const clips = `{"kind":"post","clips":[{"video":"成片1"},{"video":"成片4"}],"joint":"fade"}`
	r.Said = "把这个项目里的视频按顺序拼成完整一部"
	out, in, _ := boundPost(t, r, clips)
	if !slices.Equal(in.Assets, []string{"a1", "a2", "a3"}) || in.Post().Clips[0].To != 13.2 {
		t.Fatal(out)
	}
	for _, q := range []string{"只拼成片1和成片4", "把第一段和第三段拼成一整部", "按顺序拼，去掉中间那段", "剪个精彩合集", "拼好开头和结尾"} {
		r.Said = q
		if _, in, _ := boundPost(t, r, clips); len(in.Assets) != 2 {
			t.Error(q)
		}
	}
}

func TestEpisodeMentionInScriptAndWholeDraft(t *testing.T) {
	for _, q := range []string{"时长：30秒\n让人想追第三集。", "做一条30秒的短剧，给第三集埋下伏笔。", "时长：30秒\n门铃响了，为以后的故事（第三集）埋下悬念。"} {
		if WantsFilm(q, 30) || NamesPart(q) {
			t.Error(q, filmText(q))
		}
	}
	for _, q := range []string{"做一个6集的故事", "拍第3集", "第一集《回家》", "拍一个2分钟的短剧，给第三集埋下伏笔"} {
		if !WantsFilm(q, 30) {
			t.Error(q)
		}
	}
	first := partCard("1", "她走过长街。")
	var m AgentMemory
	m.Observe(Job{ID: "a", Input: JobInput{Kind: "chat", Prompt: "时长30秒，车站等人。"}, Result: first, Status: "succeeded"}, nil)
	q := "出完整视频"
	n := m.ForTurn(JobInput{Kind: "chat", Prompt: q}, nil)
	if n.Film != nil || n.wholeDraft == nil || n.Settings.Duration != 30 {
		t.Fatal(n.Settings, n.Draft, n.Film)
	}
	got := n.CompleteDraft(first, q, nil)
	p := planWork(Job{ID: "one", Result: got})
	if p.Duration != 30 || p.Part != 0 || len(p.Rows) != 2 || !strings.Contains(p.Prompt, "她泼水") {
		t.Fatal(got)
	}
	if strings.Contains(n.CompleteDraft(first, q, []Model{{Durations: []int{15}}}), "```plan") {
		t.Error("exceeds model limit")
	}
}

func TestLaterEpisodeDoesNotChangePreviousTimes(t *testing.T) {
	history := &Film{Parts: []FilmPart{{Title: "第1集 清晨", Seconds: 15, Story: "出门"}, {Title: "第1集 午后", Seconds: 15, Story: "回家"}}}
	next := &Film{Parts: []FilmPart{{Title: "早餐", Seconds: 30}, {Title: "晚餐", Seconds: 30}, {Title: "赶车", Seconds: 30}}}
	next.keepEpisodes(history, 3, "第2集《出发》\n0-3秒：出门。")
	if !slices.Equal(next.Parts[:2], history.Parts) || next.Parts[2].Title != "第2集 赶车" {
		t.Fatal(next.Parts)
	}
	for _, q := range []string{"第三集《坐车》", "第3集《到达》\n0-5秒：进站。", "第3集《进站》\n男人回来了。"} {
		if episodeHeader(filmText(q)) != 3 {
			t.Error(q)
		}
	}
}

func TestDoNotGuessAnIncompleteStory(t *testing.T) {
	for _, s := range []string{"字幕：“下集再见。”", "音效：“叮咚。”", "牌子上写着“我爱你”", "画面文字：“下一站。”"} {
		if outlineLine(s) != "" {
			t.Error(s)
		}
	}
	for _, s := range []string{"父亲（画外音，焦急）：“到家了吗？”", "画外音（女生）：“到家了吗？”", "音效：雨声。 男主：“到家了吗？”"} {
		if outlineLine(s) != "到家了吗？" {
			t.Error(s)
		}
	}
}
