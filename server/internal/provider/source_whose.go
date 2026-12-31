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
	"time"
	"unicode/utf8"
)

// swap is whom a job's prompt takes out of which of its videos (视频1).
type swap struct {
	people []string
	video  int
	plain  bool // and its captions go (source_words.go)
	asks   bool // whether they are captions a model may be asked: somebody is replaced
	sure   bool // our 【主体】 row says so, not only the user's own words
}

// hidden is who is to be hidden in a job's video, nobody unless it replaces
// people from photos in a mode this is on for.
func (s *SourceVideos) hidden(in core.JobInput, m core.Model, videos, photos int) (who swap) {
	edit := isEdit(in)
	if s.Cover != CoverAll && (s.Cover != CoverReference || edit) || in.RecastMode != "" { // 原片复刻 finds the people itself
		return swap{}
	}
	who.people, who.video = core.SwappedOut(in.Prompt)
	who.sure = who.video > 0
	if !who.sure && s.Vision.Ready() { // words can be misread: a model has to see them there
		who.people, who.video = core.SwapSaid(in.Prompt, videos, photos)
	}
	if core.SwapsForATime(in.Prompt) || who.video < 1 || who.video > videos || utf8.RuneCountInString(in.Prompt)+utf8.RuneCountInString(core.CoveredFaces(who.video, true, edit))+1 > m.Settings.PromptLimit("video") {
		return swap{}
	}
	return who
}

// sheetsMost is how many sheets of faces a model is shown, a question each. A
// film of many short shots has more than one of them.
const sheetsMost = 3

// whose tells for every face that shows in a video which of those people's it is,
// by the place in their list from 1, 0 for nobody's. A model says so: even an only
// face may be of somebody who is to stay, beside whom nobody else was found. When
// it cannot, a single large one is taken for theirs, if it is sure that somebody
// is replaced; of several, none is.
func (s *SourceVideos) whose(ctx context.Context, src string, v mixrender.SourceVideo, found []faces.Track, by swap) ([]int, error) {
	who, only := make([]int, len(found)), faces.OneFace(found, min(1, float64(v.Height)/float64(v.Width)))
	for i, shown := range faces.Shown(found, sheetsMost) {
		said, err := s.ask(ctx, src, v, found, who, shown, by.people, only, by.sure && i == 0)
		switch {
		case err == nil:
			for k, track := range shown {
				who[track] = said[k]
			}
		case i > 0: // those who fill most of the film are known
			slog.Warn("not all faces of the source video were told apart", "error", err)
			return who, nil
		case only && by.sure:
			slog.Warn("the only face in the source video is hidden unasked", "error", err)
			for track := range who {
				who[track] = 1
			}
			return who, nil
		default:
			return nil, err
		}
	}
	return who, nil
}

// known is the largest face of each of so many people among those that were told,
// by its place in the list, in their order. Nobody's is left out.
func known(found []faces.Track, who []int, people int) (list []int) {
	for one := 1; one <= people; one++ {
		best := -1
		for i, track := range found {
			if who[i] == one && (best < 0 || track.Faces[track.Best].Size() > found[best].Faces[found[best].Best].Size()) {
				best = i
			}
		}
		if best >= 0 {
			list = append(list, best)
		}
	}
	return list
}

// ask has a model look at one cutting of each face that is shown, and tells it
// where in the picture that was. Those whose owner it said before come first, to
// compare the others with.
func (s *SourceVideos) ask(ctx context.Context, src string, v mixrender.SourceVideo, found []faces.Track, who, shown []int, people []string, only, sure bool) (said []int, err error) {
	if !s.Vision.Ready() {
		return nil, errors.New("no model to say whose faces these are")
	}
	before := known(found, who, len(people))
	var asked []faces.Track
	var places []string
	for _, i := range before {
		asked, places = append(asked, found[i]), append(places, fmt.Sprintf("已认出是%d，供对照", who[i]))
	}
	for _, i := range shown {
		asked, places = append(asked, found[i]), append(places, placeOf(found, i))
	}
	sheet, err := s.Tools.FaceSheet(ctx, src, v, asked)
	if err != nil {
		return nil, err
	}
	for range 2 { // once more if it fails: a face that stays costs the user the whole video
		ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
		said, err = s.Vision.WhoIs(ctx, jpegURL(sheet), people, places, only, sure)
		if cancel(); err == nil {
			return said[len(before):], nil
		}
	}
	return nil, err
}

func jpegURL(picture []byte) string {
	return "data:image/jpeg;base64," + base64.StdEncoding.EncodeToString(picture)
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
	return place + fmt.Sprintf("，脸宽占画面%.0f%%", 100*at.Size())
}
