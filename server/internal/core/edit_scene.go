package core

import (
	"regexp"
	"slices"
	"strings"
)

// sceneOf names the scene as referenced and its places, so a remake keeps
// them; neither when the user changes the scene.
func (e EditInstructions) sceneOf() (scene, places string) {
	if _, _, changes := e.sortedNotes(); slices.ContainsFunc(changes, e.changesScene) {
		return "", ""
	}
	return "场景、", e.Places
}

// SceneNote is a direction about the place, not the people in it.
func SceneNote(s string) bool {
	return containsAny(s, "背景", "场景", "环境", "地点", "室内", "室外")
}

var (
	newScene = regexp.MustCompile(`(?:背景|场景|环境|地点)[^，。；不别没里中上]{0,6}?(?:换|改|变|替换)(?:成|为|到|在)`)
	// inScene is on something there or how it looks ("背景里的路人去掉").
	inScene = regexp.MustCompile(`(?:背景|场景|环境)的?(?:[里中上内]|水印)|虚化|模糊|一[点些]$`)
	// sameScene keeps the place ("背景不用换", "背景跟原来一样"), otherScene
	// does not ("不要用原来的背景").
	sameScene  = regexp.MustCompile(`保留|保持|沿用|照旧|原[来片先始有样视]|视频[0-9]*[里中]|[不别][^` + clauseEnd + `]{0,3}[换改变动]`)
	otherScene = regexp.MustCompile(`(?:不|别|勿)(?:要|用|想|再|能|保留|沿用)+原|不一样|不同`)
	newPlace   = regexp.MustCompile(`([^把将]{1,8}?)(?:换|改|变|替换)(?:成|为)`)
)

// changesScene: a new setting ("背景换成海边但保留光线"), or one of the
// original's places replaced ("把餐厅换成咖啡馆").
func (e EditInstructions) changesScene(s string) bool {
	if m := newPlace.FindStringSubmatch(s); m != nil && strings.Contains(e.Places, m[1]) {
		return true
	}
	return SceneNote(s) && (newScene.MatchString(s) || otherScene.MatchString(s) || len(pictureRefs(s)) > 0 || !inScene.MatchString(s) && !sameScene.MatchString(s))
}
