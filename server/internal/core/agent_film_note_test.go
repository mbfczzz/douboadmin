package core

import (
	"strings"
	"testing"
)

// What a turn is told of the drama: whatever the part before left, the note
// says what can be done now, so the model neither invents a picture it was
// not given nor writes a part that cannot be joined yet.
func TestTheNoteSaysWhatThePartBeforeLeft(t *testing.T) {
	m := filmMemory()
	for want, change := range map[string]func(*FilmStep){
		"用户要这一段重新开场，不从上一段的画面接":                   func(s *FilmStep) { s.Apart = true },
		"第 1 段还在生成，要等它完成才能接":                     func(s *FilmStep) { s.Before = FilmRunning },
		"第 1 段的方案还没生成。提醒用户先点它的「确认生成」":            func(s *FilmStep) { s.Before = FilmDraft },
		"第 1 段还没有成片。告诉用户先把它生成出来":                 func(s *FilmStep) { s.Before = FilmMissing },
		"第 1 段已完成，但接着拍要用的画面这次没取到":                func(s *FilmStep) { s.Frame = "" },
		"@视频3已完成，但接着拍要用的画面这次没取到":                 func(s *FilmStep) { s.Frame, s.Source = "", "视频3" },
		"它的最后一帧已自动取好，就是 @图片2。图已附在本条里":            func(s *FilmStep) {},
		"就是 @图片2。你看不到这张图：按上一段提示词的结尾接着写，不编造图里的细节": func(s *FilmStep) { s.Seen = false },
		"它第 12.5 秒的画面最适合往下接，已自动取好，就是 @图片2":       func(s *FilmStep) { s.At = 12.5 },
	} {
		s := partTwo()
		change(s)
		note := m.filmNote(s, filmInput("接着拍", s), nil)
		if !strings.Contains(note, want) || !strings.Contains(note, "本轮是第 2 段") {
			t.Errorf("missing %q in\n%s", want, note)
		}
		if joins := strings.Contains(note, "【衔接】以@图片2为首帧"); joins != (s.Before == FilmMade && s.Frame != "" && !s.Apart) {
			t.Errorf("%q: told to start from a picture: %v", want, joins)
		}
	}
	// What was written of the part before is shown once: not again when the conversation still has it.
	s := partTwo()
	shown := Job{ID: "c1", Status: "succeeded", Input: JobInput{Kind: "chat"}, Result: filmReply(map[string]any{"kind": "video", "prompt": s.Last.Prompt, "part": 1})}
	if with, without := m.filmNote(s, filmInput("接着拍", s), nil), m.filmNote(s, filmInput("接着拍", s), []Job{shown}); !strings.Contains(with, "上一段的提示词") || strings.Contains(without, "上一段的提示词") {
		t.Errorf("the last prompt: told %v, told again %v", strings.Contains(with, "上一段的提示词"), strings.Contains(without, "上一段的提示词"))
	}
}

// 长剧 chosen with nothing said yet is no order to write one; a drama asked
// for is outlined first. What the user said once for every part is told each turn.
func TestTheNoteBeginsADramaAndKeepsItsRules(t *testing.T) {
	first := &FilmStep{Part: 1, Chosen: true, Lengths: []int{5, 10, 15}}
	if note := (AgentMemory{}).filmNote(first, filmInput("你好", first), nil); !strings.Contains(note, "用户选了「长剧」") || !strings.Contains(note, "只是打招呼或提问时正常回答") || strings.Contains(note, "约 ") {
		t.Errorf("%s", note)
	}
	if note := (AgentMemory{}).filmNote(first, filmInput("做一个3分钟的短剧，讲雨夜重逢", first), nil); !strings.Contains(note, "用户要做的比一条视频长，约 180 秒") || !strings.Contains(note, "先定整部大纲，再出第 1 段的方案") {
		t.Errorf("%s", note)
	}
	m, s := filmMemory(), partTwo()
	if note := m.filmNote(s, filmInput("接着拍", s), nil); strings.Contains(note, "一直有效的要求") {
		t.Errorf("rules no one gave:\n%s", note)
	}
	m.Rules, m.Subtitle = []string{"全程黑白画面"}, -1
	if note := m.filmNote(s, filmInput("接着拍", s), nil); !strings.Contains(note, `一直有效的要求：["全程黑白画面","不要字幕"]`) {
		t.Errorf("%s", note)
	}
	m.Rules, m.Subtitle = nil, 1
	if note := m.filmNote(s, filmInput("接着拍", s), nil); !strings.Contains(note, `一直有效的要求：["保留字幕"]`) {
		t.Errorf("%s", note)
	}
	// Part 1 was made again after part 2 went on from its first take: part 2 is marked as of the older one.
	m = filmMemory()
	m.take(2, "video2", FilmStart{})
	m.take(1, "video1b", FilmStart{})
	third := partTwo()
	third.Part = 3
	note := m.filmNote(third, filmInput("接着拍", third), nil)
	if !strings.Contains(note, "1. 雨夜 30 秒（已生成）") || !strings.Contains(note, "2. 追赶 30 秒（已生成，接的是上一段的旧版）") || !strings.Contains(note, "3. 医院 30 秒：") {
		t.Errorf("%s", note)
	}
}

// An earlier reply is shown again without its outline; one whose plan cannot
// be read, or is no generation, is left as it was written.
func TestAnEarlierReplyLosesOnlyItsOutline(t *testing.T) {
	for _, reply := range []string{
		"好的。\n```plan\n{\"film\":{\"title\":\"雨夜\"}}\n```",
		"好的。\n```plan\n{\"prompt\":\"她追出去\",\"film\":\n```",
		"这部 \"film\" 还没写完。",
	} {
		if got := WithoutFilm(reply); got != reply {
			t.Errorf("%q became %q", reply, got)
		}
	}
	whole := filmReply(map[string]any{"kind": "video", "prompt": "她追出去。", "part": 2, "film": map[string]any{"title": "雨夜"}, "from": "video1", "fromAt": 12.5})
	if got := WithoutFilm(whole); strings.Contains(got, "film") || strings.Contains(got, "from") || !strings.Contains(got, "她追出去") || !strings.Contains(got, `"part":2`) {
		t.Errorf("%s", got)
	}
}

// A script called 第1段 has a 第2段 that its writer holds: it is asked for, not
// made up.
func TestTheWritersOwnNextPartIsAskedFor(t *testing.T) {
	const ask = "请他把第 2 段的脚本发来"
	for brief, asked := range map[string]bool{"第1段｜0:00—0:30｜报喜\n李姐扶着半开的门报喜": true, "《春茶》上篇｜竖屏9:16\n她推门进来": true, "她推门进来，本段结尾停在门口，供下一段衔接": true, "做一条卖茶的视频": false, "镜头1：她推门进来": false} {
		m, s := AgentMemory{Brief: brief, Confirmed: MemoryWork{JobID: "v", Kind: "video", Prompt: "她推门进来。"}}, partTwo()
		if note := m.filmNote(s, filmInput("接着这条视频往下拍", s), nil); strings.Contains(note, ask) != asked {
			t.Errorf("%s:\n%s", brief, note)
		}
		if note := m.filmNote(s, filmInput("接着往下拍，第2段：李姐坐到桌前，叹了口气说孩子以前偏科，宋老师把茶杯推过去让她慢慢说", s), nil); strings.Contains(note, ask) {
			t.Error("the next part is there:", note)
		}
	}
}
