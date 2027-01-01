package core

import (
	"regexp"
	"slices"
	"strings"
)

// Who is put into a video by a plan that forgot to say it. The user is asked
// only for what neither the message nor what came with it tells.

// anOriginal is a video already there, not one that a plan is to make.
var anOriginal = regexp.MustCompile(`原[片视]|复刻|同款|翻拍|成片|(?:上传|发|传)的视频|[这那][个条段]视频|视频[里中]`)

// NewScene: a revision is of a video planned from nothing: "人物换成她" has
// another person in its scenes, and changes no video of the project.
func (m AgentMemory) NewScene(text string) bool {
	if len(m.Videos) == 0 && castVideo(text) {
		return true
	}
	w := m.Active()
	return w.JobID != "" && w.Kind == "video" && w.Edit == "" && len(videoMentions(w.Prompt)) == 0 && len(m.lastCast()) == 0 &&
		len(m.Videos) == 0 && len(videoMentions(text)) == 0 && !anOriginal.MatchString(text) && m.revises(text)
}

// plannedScene: so is the plan it was answered with.
func (m AgentMemory) plannedScene(plan facePlan, text string) bool {
	return len(plan.FaceReplacement) == 0 && len(videoMentions(plan.Prompt+"\n"+plan.EditVideo+"\n"+shotText(plan))) == 0 && m.NewScene(text)
}

// swapsSomeone: a plan's own words put a photo in for someone of a video.
func (p facePlan) swapsSomeone() bool {
	return len(videoMentions(p.Prompt+"\n"+p.EditVideo)) > 0 && slices.ContainsFunc(clauses(p.Prompt), func(line string) bool {
		return len(pictureRefs(line)) == 1 && AgentFaceIntent(line, true)
	})
}

// toldCast is who a request puts into a video: those it names by their photos,
// or as the plan's own words have it, or whoever is in it by the one photo that
// is named or was sent. None: it has to be asked.
func (m AgentMemory) toldCast(plan facePlan, request string, have map[string]bool) []faceReference {
	if cast := m.wholeCast(plan, nil, request, have); len(cast) > 0 {
		return cast
	}
	photos := pictureRefs(m.labelled(request))
	if len(photos) == 0 {
		photos = m.Pictures
	}
	if len(photos) == 0 || slices.ContainsFunc(photos, func(name string) bool { return !have[name] }) {
		return nil
	}
	cast := m.wholeCast(plan, nil, plan.Prompt+"。"+plan.EditNotes, have)
	if len(cast) > 0 && !slices.ContainsFunc(cast, func(p faceReference) bool { return !slices.Contains(photos, strings.TrimPrefix(p.Image, "@")) }) {
		return cast
	}
	if len(photos) > 1 {
		return nil
	}
	return []faceReference{{"人物", "@" + photos[0]}}
}
