package provider

import (
	"cmp"
	"doubo/server/internal/mixplan"
	"fmt"
	"slices"
	"strings"
	"unicode"
)

// filmIssues are the rule checks of a repaired draft, besides coverage:
// footage copied straight through, a weak opening while a strong shot is
// left for later, and a line naming what its own picture does not show
// (another product's colour or collar). The director gets them once as a
// revision request; they never fail a job.
func filmIssues(f mixplan.Film, clips []mixplan.Clip, shots map[int][]mixplanShot, goal int) []string {
	var out []string
	if issue := continuity(f, clips, goal); issue != "" {
		out = append(out, issue)
	}
	if issue := weakOpening(f); issue != "" && goal > 0 { // a brief may set its own order
		out = append(out, issue)
	}
	for i, s := range f.Scenes {
		var own strings.Builder // everything shown while the line is said
		for _, under := range f.Under(i) {
			own.WriteString(shotOf(under, clips, shots) + "\n")
		}
		if word := foreignWords(s.Text, own.String(), otherShots(s, clips, shots)); word != "" {
			out = append(out, fmt.Sprintf("第%d段文案“%s”在该镜头画面里看不到，可能写成了另一款", i+1, word))
			if len(out) >= 4 {
				break
			}
		}
	}
	return out
}

// continuity: three or more cuts in a row that just play one video on (each
// starting where the last ended), while other usable materials exist.
func continuity(f mixplan.Film, clips []mixplan.Clip, goal int) string {
	if goal < 2 {
		return "" // one usable material: nothing else to cut to
	}
	run, from := 1, 0
	for i := 1; i <= len(f.Scenes); i++ {
		if i < len(f.Scenes) {
			a, b := f.Scenes[i-1], f.Scenes[i]
			if a.Clip == b.Clip && !clips[a.Clip].Image && b.Start >= a.Start+a.Seconds-0.2 && b.Start <= a.Start+a.Seconds+1 {
				run++
				continue
			}
		}
		if run >= 3 {
			return fmt.Sprintf("第%d–%d段连续照搬同一段原片，请穿插其他素材或改用更有信息量的片段", from+1, from+run)
		}
		run, from = 1, i
	}
	return ""
}

func weakOpening(f mixplan.Film) string {
	if len(f.Scenes) < 3 || f.Scenes[0].Score > 5 {
		return ""
	}
	for i, s := range f.Scenes[1 : (len(f.Scenes)+1)/2] { // the ending is meant to be strong too
		if s.Score >= 8 {
			return fmt.Sprintf("开场画面只有%d分，第%d段（%d分）更适合开场或前移", f.Scenes[0].Score, i+2, s.Score)
		}
	}
	return ""
}

// shotOf is what the analysis says of a scene's own shot.
func shotOf(s mixplan.Scene, clips []mixplan.Clip, shots map[int][]mixplanShot) string {
	for _, shot := range shots[s.Clip] {
		if clips[s.Clip].Image || shot.Start <= s.Start+0.01 && s.Start < shot.End {
			return shot.said + shot.scene + shot.speech
		}
	}
	return ""
}

// otherShots is what the other materials show (not what is said in them):
// one video keeps showing the same product, so its own shots never count.
func otherShots(s mixplan.Scene, _ []mixplan.Clip, shots map[int][]mixplanShot) string {
	var b strings.Builder
	for k, list := range shots {
		if k == s.Clip {
			continue
		}
		for _, shot := range list {
			b.WriteString(shot.visual() + "\n")
		}
	}
	return b.String()
}

// foreignWords: three or more Chinese characters in a row, each pair of
// which describes another shot but not this one ("米白毛领" over the grey
// coat). A single shared pair (女生, 大衣) is ordinary wording.
func foreignWords(text, own, others string) string {
	if own == "" || others == "" {
		return ""
	}
	r := []rune(text)
	run := 0
	for i := 0; i+1 <= len(r); i++ {
		foreign := i+1 < len(r) && unicode.Is(unicode.Han, r[i]) && unicode.Is(unicode.Han, r[i+1]) &&
			strings.Contains(others, string(r[i:i+2])) && !strings.Contains(own, string(r[i:i+2]))
		if foreign {
			run++
			continue
		}
		if run >= 2 {
			return string(r[i-run : i+1])
		}
		run = 0
	}
	return ""
}

// unusable lists materials the director was not offered a usable shot of
// (failed analysis, black, blurred or too short), for administrators.
func unusable(clips []mixplan.Clip, shots map[int][]mixplanShot, assets []string) string {
	var skipped []string
	seen := map[string]bool{}
	for i, id := range assets {
		if seen[id] { // the same file listed again: used once, not unusable
			continue
		}
		seen[id] = true
		ok := false
		for k := range shots[i] {
			if i < len(clips) && usableShot(clips[i], shots[i][k]) {
				ok = true
				break
			}
		}
		if !ok {
			skipped = append(skipped, fmt.Sprint(i+1))
		}
	}
	if len(skipped) == 0 {
		return ""
	}
	return "素材" + strings.Join(skipped, "、") + "未识别或只有黑屏、模糊、过短镜头，未参与选镜"
}

// usedHint lists (merged, at most four) the parts of a video the user's
// recent mixes showed, so a new film of the same material looks different.
func usedHint(spans [][2]float64) string {
	slices.SortFunc(spans, func(a, b [2]float64) int { return cmp.Compare(a[0], b[0]) })
	var merged [][2]float64
	for _, s := range spans {
		if n := len(merged); n > 0 && s[0] <= merged[n-1][1]+0.5 {
			merged[n-1][1] = max(merged[n-1][1], s[1])
			continue
		}
		merged = append(merged, s)
	}
	var parts []string
	for _, s := range merged[:min(4, len(merged))] {
		parts = append(parts, fmt.Sprintf("%g–%g秒", mixplan.Round(s[0]), mixplan.Round(s[1])))
	}
	return strings.Join(parts, "、")
}
