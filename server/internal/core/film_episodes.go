package core

import (
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// The heading of a script names an episode. Several consecutive generation
// jobs may make up that one episode. A comment on an episode is not a heading.
var (
	episodeTitle  = regexp.MustCompile("^[\\s#*【]*" + filmNth + `[ \t：:】]*(?:《[^》\n]+》|【[^】\n]+】)[ \t*]*(?:$|\n|[0-9]+[–—~-])`)
	episodeHint   = regexp.MustCompile(`(?:追(?:看|到)?|期待|敬请关注|伏笔[：:（(]*)\s*` + filmNth + `|` + filmNth + `[）)]?[^\n，,。；;]{0,6}(?:埋下?|留下?|做|作)(?:了|个|一个|悬念|的|剧情|致命|重要|后续|关键|巨大|新的)*(?:伏笔|铺垫|悬念)`)
	restOfEpisode = regexp.MustCompile(`(?:剩下|余下|后半|下半|后面|下边)的?(?:这|那)?(?:一?[段部]|[0-9]+\s*秒)|接着拍|继续拍`)
)

func episodeHeader(q string) int {
	if g := episodeTitle.FindStringSubmatch(q); g != nil {
		return filmNumber(g[1])
	}
	return 0
}

// Keep episode labels even if the model only titles its shots this time.
func (f *Film) keepEpisodes(old *Film, part int, q string) {
	n := episodeHeader(filmText(q))
	if old != nil {
		for i, was := range old.Parts {
			if i < len(f.Parts) && !filmEpisode.MatchString(f.Parts[i].Title) {
				if name := filmEpisode.FindString(was.Title); name != "" {
					f.Parts[i].Title = readText(name+" "+f.Parts[i].Title, 20)
				}
			}
		}
		if part > 1 && part <= len(f.Parts) && part-1 <= len(old.Parts) {
			if n == 0 && restOfEpisode.MatchString(q) && !NamesPart(q) && !strings.Contains(q, "集") && !filmEpisode.MatchString(f.Parts[part-1].Title) {
				if g := filmEpisode.FindStringSubmatch(old.Parts[part-2].Title); g != nil {
					n = filmNumber(g[1])
				}
			}
			if n > 0 {
				// A new episode may arrive with an outline that numbers every
				// episode as a single clip. It can't rewrite the earlier clips.
				copy(f.Parts[:part-1], old.Parts)
			}
		}
	}
	if n > 0 && part > 0 && part <= len(f.Parts) {
		title := &f.Parts[part-1].Title
		*title = readText("第"+strconv.Itoa(n)+"集 "+strings.TrimSpace(filmEpisode.ReplaceAllString(*title, "")), 20)
	}
}

func (w MemoryWork) asPart() FilmPart {
	var scenes []string
	for _, row := range w.Rows {
		if row.Scene != "" {
			scenes = append(scenes, row.Scene)
		}
	}
	return FilmPart{Title: readText(w.Title, 20), Seconds: w.Duration, Story: clipText(firstText(strings.Join(scenes, "。"), w.Prompt), maxPartStory)}
}

// Older cards could have part=2 for a new second episode even though the
// second segment was already filmed. Rebuild the order from the conversation,
// never changing saved jobs. A deliberate retake keeps its old position.
func (m *AgentMemory) pastEpisode(f *Film, part int, q string) {
	if part == 0 || m.Draft.Part != part || len(f.Parts) < part {
		return
	}
	old := m.Film
	if old == nil && part == 1 && m.WantsWhole(q) {
		f.fullRows(q, wholeSeconds(q, f))
	}
	if old != nil && part <= len(old.Parts) && len(old.Parts) < MaxFilmParts && m.Video(part) != "" {
		n := episodeHeader(filmText(q))
		_, fresh := m.episode(filmText(q))
		continuation := restOfEpisode.MatchString(q) && !NamesPart(q) && !filmRedo.MatchString(q) && part == m.made() && m.whole()
		if (n > 1 && fresh && n == part) || (continuation && filmEpisode.MatchString(old.Parts[part-1].Title)) {
			own := m.Draft.asPart()
			end := 0
			for end < len(old.Parts) && m.Video(end+1) != "" {
				end++
			}
			if end < part {
				return
			}
			f.Parts = append(slices.Clone(old.Parts[:end]), own)
			m.Draft.OldPart, m.Draft.Part = part, len(f.Parts)
			m.Draft.FilmStart = FilmStart{}
		}
	}
	f.keepEpisodes(old, m.Draft.Part, q)
}
