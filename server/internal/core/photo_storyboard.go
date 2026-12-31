package core

import (
	"encoding/json"
	"regexp"
	"strings"
)

// A complete timed script can reuse a portrait from the project without
// reusing the video from the previous take. Keep ordinary follow-ups and
// requests to edit the original on the usual material-binding path.
func photoStoryboard(in JobInput, names map[string]string) bool {
	q := in.Prompt
	if in.About != "" || in.Revises != "" || in.filmStep() != nil || !strings.Contains(q, "\n") ||
		!containsAny(q, "口播", "台词", "对白", "旁白", "解说") || len(scriptCuts(q)) < 3 {
		return false
	}
	directions := unspoken(q)
	if len(TurnFiles(in, names, "视频")) > 0 || len(videoMentions(directions)) > 0 ||
		containsAny(directions, "原片", "原视频", "参考视频", "视频里", "视频中", "上个视频", "上面的视频", "复刻", "同款",
			"原声", "照旧", "沿用上一", "之前的", "上一版", "上条", "上一条", "上个镜头", "接着拍", "继续拍", "其余不变", "其他不变", "只改", "只换") ||
		AgentTextOnly(q) || KeepsPair(q) {
		return false
	}
	return (len(TurnFiles(in, names, "图片")) > 0 || len(pictureRefs(directions)) > 0 || containsAny(directions, "参考图", "照片里", "照片中")) &&
		subtitlePreference(q) < 0
}

func PhotoScriptGuide(in JobInput, names map[string]string) string {
	if !photoStoryboard(in, names) {
		return ""
	}
	return "这是一份完整的新分镜。按指定图片和本次脚本生成，不带上次视频的镜头和字幕。台词、旁白只通过声音呈现，不要写入画面。"
}

// Some drafts echo the generic instruction from the last remake. Strip
// only a whole automatic row, never a custom direction or a spoken line.
var previousVideoRow = regexp.MustCompile(`(?m)^[ \t]*参考@视频[0-9]+的(?:场景、` + ShotOrder + `复刻成片|动作、运镜与节奏)。[ \t]*$`)

func IndependentStoryboard(reply string, in JobInput, names map[string]string) string {
	if !strings.Contains(reply, "@视频") || !photoStoryboard(in, names) {
		return reply
	}
	p, info, at := lastFilmPlan(reply)
	if at == nil || p.Kind == "image" || p.Kind == "图片" || readPart(info.Part) > 0 || len(p.FaceReplacement) != 0 || len(pictureRefs(p.Prompt)) == 0 {
		return reply
	}
	next := strings.TrimSpace(previousVideoRow.ReplaceAllString(p.Prompt, ""))
	if len(videoMentions(next)) != 0 {
		return reply
	}
	fields := map[string]json.RawMessage{}
	if json.Unmarshal([]byte(reply[at[4]:at[5]]), &fields) != nil {
		return reply
	}
	// Older clients also collect assets from the preview rows.
	var shots []map[string]json.RawMessage
	if json.Unmarshal(fields["shots"], &shots) == nil && len(shots) == len(p.Shots) {
		for i, row := range p.Shots {
			if len(videoMentions(row.Asset)) > 0 {
				delete(shots[i], "asset")
			}
		}
		fields["shots"] = Data(shots)
	}
	fields["prompt"] = Data(next)
	for _, field := range []string{"editVideo", "editPrompt", "editMode", "prefer", "recast"} {
		delete(fields, field)
	}
	return reply[:at[4]] + planText(fields) + reply[at[5]:]
}
