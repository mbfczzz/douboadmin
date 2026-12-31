package provider

import (
	"doubo/server/internal/core"
	"doubo/server/internal/media"
	"doubo/server/internal/mixplan"
	"strings"
	"testing"
)

func TestNaturalAutoSubtitleBreaks(t *testing.T) {
	for _, text := range []string{
		"请大家注意，今晚参加活动的所有人请到老板办公室集合",
		"我能理解你，但是别只看手里的数字来定义我的未来",
		"请到南侧的入口集合然后等一等我们的老师和同学",
		"请大家记得准时参加明天的活动，集合时间是2026年1月1日",
	} {
		lines := fitHeardLines([]mixplan.Caption{{Text: text, In: 2, Out: 8}})
		if len(lines) < 2 || lines[0].In != 2 || lines[len(lines)-1].Out != 8 {
			t.Fatal(lines)
		}
		var joined string
		for i, l := range lines {
			if len([]rune(l.Text)) > 20 || l.In >= l.Out || i > 0 && lines[i-1].Out != l.In {
				t.Error(lines)
			}
			if i > 0 {
				joined += "|"
			}
			joined += l.Text
		}
		if strings.ReplaceAll(joined, "|", "") != text {
			t.Error(joined)
		}
		for _, part := range []string{"老|板", "定|义", "老|师", "同|学", "2|0", "0|2", "2|6", "|，"} {
			if strings.Contains(joined, part) {
				t.Error(joined)
			}
		}
	}
	const fixed = "我能理解你，但是别只看手里的数字来定义我的未来"
	line := []mixplan.Caption{{Text: fixed, Out: 5}}
	if a := fitSubtitleLines(line); len(a) != 2 || len([]rune(a[0].Text)) != 20 {
		t.Fatal("editor changed", a)
	}
}

func TestCaptionCorrectsOnlySupportedNames(t *testing.T) {
	const source = "品牌名：青禾坊。镜头1：他开口说：“沈经理，我把早饭放在门口了。”\n镜头2：她笑着说：“今天来青禾坊看看吧。”"
	for input, want := range map[string]string{
		"申经理，我把早饭放在门口了。": "沈经理，我把早饭放在门口了。",
		"今天来青河坊看看吧":      "今天来青禾坊看看吧",
		"申经理！":           "申经理！",
		"申经理，你的包裹到了。":    "申经理，你的包裹到了。",
		"我把早饭放在们口了。":     "我把早饭放在们口了。",
		"今天来清河坊看看吧":      "今天来清河坊看看吧",
	} {
		lines := []TranscriptLine{{Text: input, Start: 3, End: 7}}
		correctNames(lines, source)
		if lines[0] != (TranscriptLine{Text: want, Start: 3, End: 7}) {
			t.Error(input, lines[0])
		}
	}
	const ambiguous = "镜头1：她说：“林经理，请您进来。”\n镜头2：他开口说：“李经理，请您进来。”"
	lines := []TranscriptLine{{Text: "凌经理，请您进来。"}}
	correctNames(lines, ambiguous)
	if lines[0].Text != "凌经理，请您进来。" {
		t.Fatal("guessed between speakers")
	}
}

func TestAutomaticSubtitleUsesOnlyTheOriginatingJob(t *testing.T) {
	s := story(t)
	source := s.turn("镜头1：他开口说：“沈经理，我把早饭放在门口了。”")
	source.Input.Kind = "video"
	s.save(source, "asset:"+core.ResultID(source.ID))
	job := s.turn("加字幕")
	p := Mix{Store: s}
	for _, tc := range []struct {
		owner, key, id, translated string
		want                       bool
	}{
		{"u", "results/u/file.mp4", core.ResultID(source.ID), "", true},
		{"other", "results/u/file.mp4", core.ResultID(source.ID), "", false},
		{"u", "uploads/u/file.mp4", core.ResultID(source.ID), "", false},
		{"u", "results/u/file.mp4", core.ResultID("other"), "", false},
		{"u", "results/u/file.mp4", core.ResultID(source.ID), "dubbed", false},
	} {
		got := map[int][]TranscriptLine{0: {{Text: "申经理，我把早饭放在门口了。"}}}
		job.UserID = tc.owner
		p.checkSpellings(t.Context(), job, []media.MixAsset{{Key: tc.key, ID: tc.id}}, got, map[string]string{"translate-0": tc.translated})
		if strings.HasPrefix(got[0][0].Text, "沈") != tc.want {
			t.Error(tc, got)
		}
	}
}
