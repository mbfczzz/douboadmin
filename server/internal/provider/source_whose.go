package provider

import (
	"context"
	"doubo/server/internal/core"
	"doubo/server/internal/faces"
	"doubo/server/internal/mixrender"
	"encoding/base64"
	"errors"
	"fmt"
	"log/slog"
	"path/filepath"
	"time"
	"unicode/utf8"
)

// swap is whom a job's prompt takes out of which of its videos (视频1).
type swap struct {
	people []string
	video  int
	sure   bool // our 【主体】 row says so, not only the user's own words
}

// hidden is who is to be hidden in a job's video, nobody unless it replaces
// people from photos in a mode this is on for.
func (s *SourceVideos) hidden(in core.JobInput, m core.Model, videos, photos int) (who swap) {
	edit := core.NormalizeGenerationMode(in.Mode) == core.VideoEdit
	if s.Cover != CoverAll && (s.Cover != CoverReference || edit) || in.RecastMode != "" { // 原片复刻 finds the people itself
		return swap{}
	}
	who.people, who.video = core.SwappedOut(in.Prompt)
	who.sure = who.video > 0
	if !who.sure && s.Vision.Ready() { // words can be misread: a model has to see them there
		who.people, who.video = core.SwapSaid(in.Prompt, videos, photos)
	}
	if who.video < 1 || who.video > videos || utf8.RuneCountInString(in.Prompt)+utf8.RuneCountInString(core.CoveredFaces(who.video))+1 > m.Settings.PromptLimit("video") {
		return swap{}
	}
	return who
}

// whose are the faces of those people among all that show in a video. A model
// says so: even an only face may be of somebody who is to stay, beside whom
// nobody else was found. When it cannot, a single large one is taken for theirs,
// if it is sure that somebody is replaced; of several, none is.
func (s *SourceVideos) whose(ctx context.Context, src string, v mixrender.SourceVideo, found []faces.Track, by swap) (hide []faces.Track, err error) {
	if len(found) == 0 {
		return nil, nil
	}
	only, shown := faces.OneFace(found, min(1, float64(v.Height)/float64(v.Width))), faces.Shown(found)
	who, err := s.ask(ctx, src, v, found, shown, by.people, only)
	switch {
	case err != nil && only && by.sure:
		slog.Warn("the only face in the source video is hidden unasked", "error", err)
		return found, nil
	case err != nil:
		return nil, err
	}
	for i, k := range shown {
		if who[i] > 0 {
			hide = append(hide, found[k])
		}
	}
	return hide, nil
}

// ask has a model look at one cutting of each face that is shown, and tells it
// where in the picture that was.
func (s *SourceVideos) ask(ctx context.Context, src string, v mixrender.SourceVideo, found []faces.Track, shown []int, people []string, only bool) ([]int, error) {
	if !s.Vision.Ready() {
		return nil, errors.New("no model to say whose faces these are")
	}
	asked, places := make([]faces.Track, len(shown)), make([]string, len(shown))
	for i, k := range shown {
		asked[i], places[i] = found[k], placeOf(found, k)
	}
	sheet, err := s.Tools.FaceSheet(ctx, src, filepath.Join(filepath.Dir(src), "sheet.jpg"), v, asked)
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	return s.Vision.WhoIs(ctx, "data:image/jpeg;base64,"+base64.StdEncoding.EncodeToString(sheet), people, places, only)
}

// placeOf says where a face is, for a name like 左边的人 or 后面那位.
func placeOf(found []faces.Track, which int) string {
	at, nth, of := faces.Place(found, which)
	side := "画面中间"
	switch {
	case at.X < 0.4:
		side = "画面左侧"
	case at.X > 0.6:
		side = "画面右侧"
	}
	place := fmt.Sprintf("镜头%d，%s", found[which].Shot+1, side)
	if of > 1 {
		place += fmt.Sprintf("，同时出镜的%d张脸里从左数第%d张", of, nth)
	}
	return place + fmt.Sprintf("，脸宽占画面%.0f%%", 100*at.Size)
}
