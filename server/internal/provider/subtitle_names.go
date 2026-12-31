package provider

import (
	"context"
	"doubo/server/internal/core"
	"doubo/server/internal/media"
	"regexp"
	"strconv"
	"strings"
	"unicode"
)

// Spelling hints are local to the source video. Do not consult other
// projects by similarity, or change the underlying recognition cache.
func (p *Mix) checkSpellings(ctx context.Context, j core.Job, videos []media.MixAsset, said map[int][]TranscriptLine, made map[string]string) {
	if p.Store == nil || j.UserID == "" || len(said) == 0 {
		return
	}
	ids := map[string]int{}
	for i, v := range videos {
		if len(said[i]) > 0 && len(v.ID) == 32 && strings.HasPrefix(v.Key, "results/") && made["translate-"+strconv.Itoa(i)] == "" {
			ids[v.ID] = i
		}
	}
	if len(ids) == 0 {
		return
	}
	page, err := p.Store.JobPage(ctx, core.JobQuery{User: j.UserID, Kind: "video", Status: "succeeded", Deleted: "active", CreatedBefore: j.CreatedAt, Page: 1, Size: 100})
	if err != nil {
		return
	}
	for _, src := range page.Items {
		i, ok := ids[core.ResultID(src.ID)]
		if !ok || src.UserID != j.UserID || src.Input.Kind != "video" || src.Status != "succeeded" || src.Blocked || src.Deleted {
			continue
		}
		correctNames(said[i], src.Input.Prompt)
	}
}

var (
	spokenTitle = regexp.MustCompile(`[\p{Han}](?:总经理|经理|总监|主任|医生|老师|教授|先生|女士|总裁|总|董|导|老板)(?:[，,。：:！!？?…、\s]|$)`)
	productName = regexp.MustCompile(`(?:品牌名称|品牌名?|商标|产品名称|商品名|店名)(?:叫做?|为|是|[：:])?\s*[「“"《]([\p{Han}]{2,10})[」”"》]|(?:品牌名称|品牌名|产品名称|商品名|店名)\s*[:：]\s*([\p{Han}]{2,10})(?:[，,。；;、\s]|$)`)
)

func lettersOnlyForCaption(text string) string {
	return strings.Map(func(c rune) rune {
		if unicode.IsLetter(c) || unicode.IsDigit(c) {
			return c
		}
		return -1
	}, text)
}

// Match only one Chinese character within a known address or brand,
// with the rest of the utterance as evidence. Different possible speakers,
// alternate spellings present in the script and short cries are left alone.
func correctNames(lines []TranscriptLine, prompt string) {
	if prompt == "" || len(prompt) > 100000 {
		return
	}
	names := map[string]bool{}
	for _, m := range productName.FindAllStringSubmatch(prompt, 32) {
		names[m[1]+m[2]] = true
	}
	var script []string
	for _, words := range core.CaptionScript(prompt) {
		for _, s := range spokenTitle.FindAllString(words, 32) {
			names[lettersOnlyForCaption(s)] = true
		}
		script = append(script, lettersOnlyForCaption(words))
	}
	if len(names) == 0 || len(names) > 64 || len(script) == 0 {
		return
	}
	for i, l := range lines {
		if len(l.Text) > 1024 {
			continue
		}
		heard := []rune(l.Text)
		for pos, r := range heard {
			if !unicode.Is(unicode.Han, r) {
				continue
			}
			at, fix := -1, r
			for name := range names {
				want := []rune(name)
				end := pos + len(want)
				if end > len(heard) {
					continue
				}
				word := string(heard[pos:end])
				if word == name || names[word] {
					continue
				}
				off := -1
				for n, ch := range want {
					if heard[pos+n] != ch {
						if off >= 0 || !unicode.Is(unicode.Han, heard[pos+n]) {
							off = -1
							break
						}
						off = n
					}
				}
				if off < 0 {
					continue
				}
				before, after := []rune(lettersOnlyForCaption(string(heard[:pos]))), []rune(lettersOnlyForCaption(string(heard[end:])))
				if len(before)+len(after) < 3 {
					continue
				}
				left, right := string(before[max(0, len(before)-4):]), string(after[:min(4, len(after))])
				if !matchesScript(script, left+name+right) || matchesScript(script, left+word+right) {
					continue
				}
				if at >= 0 {
					at = -1
					break
				}
				at, fix = pos+off, want[off]
			}
			if at >= 0 {
				heard[at] = fix
			}
		}
		lines[i].Text = string(heard)
	}
}
func matchesScript(script []string, text string) bool {
	for _, s := range script {
		if strings.Contains(s, text) {
			return true
		}
	}
	return false
}
