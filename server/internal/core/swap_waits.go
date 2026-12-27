package core

import (
	"slices"
	"strings"
)

// A swap may wait for its plan: the Agent asks for the photo first. What the
// user said of the sound and the captions with it, or while it waits, stands
// when the photo comes, however that is sent ("这张", "这是我的照片").

// awaitSwap follows a turn for that: the swap's own words, with what was said
// of the sound since. done: it has its plan, or the voice waits for its lines.
func (m *AgentMemory) awaitSwap(message string, done bool) {
	said := m.wishOf(message, false)
	switch {
	case done, turnedDown(message):
		m.SwapBefore = ""
	case AgentFaceIntent(message, true):
		m.SwapBefore = shortMemory(message, 320)
	case m.SwapBefore != "" && said != (soundWish{}):
		before := clauses(m.SwapBefore)
		if said != (soundWish{open: true}) { // in the place of what was asked before
			before = slices.DeleteFunc(before, m.onSound)
		}
		m.SwapBefore = shortMemory(strings.Join(append(before, message), "，"), 320)
	}
}

// onSound: a clause asks something of the sound.
func (m AgentMemory) onSound(clause string) bool { return m.wishOf(clause, false) != (soundWish{}) }

// Standing is the swap that waits for its plan. What it says stands with this
// message, unless that names another video or says no.
func (m AgentMemory) Standing(message string) string {
	if named, was := videoMentions(message), videoMentions(m.SwapBefore); len(named) > 0 && len(was) > 0 && !slices.Equal(named, was) || turnedDown(message) {
		return ""
	}
	return m.SwapBefore
}

// withSound is a request with what the swap that waits asked of the sound, "把
// 女主换成我，静音" before "用这张", unless it says so itself.
func (m AgentMemory) withSound(question string) string {
	if own := m.wishOf(question, m.AskedSound); own != (soundWish{open: own.open}) {
		return question
	}
	before := slices.DeleteFunc(clauses(m.Standing(question)), func(clause string) bool { return !m.onSound(clause) })
	return strings.Join(append(before, question), "。")
}

// withCaptions is one with what was asked of the captions.
func (m AgentMemory) withCaptions(question string) string {
	switch {
	case m.Subtitle == 0, subtitlePreference(question) != 0, m.Standing(question) == "":
		return question
	case m.Subtitle < 0:
		return question + "。去掉字幕"
	}
	return question + "。保留字幕"
}
