package core

import (
	"regexp"
	"strings"
)

var (
	pathModifier = regexp.MustCompile(cameraSpeed + `(?:(?:由|从)[左右](?:往|向|到|至)[左右]|[往向][左右前后]|顺时针|逆时针)?` + cameraSpeed + `$`)
	angleAsked   = regexp.MustCompile(`(?:正上方|垂直|高位|低位|低角度|高角度)?(?:俯拍|仰拍|平视|越肩|过肩|俯视|低机位|高机位|俯视角|航拍)`)
)

// Only carry a single, unambiguous camera path. Distinct instructions
// for the opening and closing shot are handled by the shot descriptions.
func globalMove(q string) string {
	if localView.MatchString(q) || holdThenMove.MatchString(q) {
		return ""
	}
	q = forbidMotion.ReplaceAllString(q, "")
	move := travelWord(q)
	if move == "" || len(lensTravel.FindAllString(q, 2)) != 1 {
		return ""
	}
	before, _, _ := strings.Cut(q, move)
	if notLocked.MatchString(before) {
		return ""
	}
	return pathModifier.FindString(before) + move
}

func chosenAngle(q string) string {
	q = forbidMotion.ReplaceAllString(q, "")
	angle := ""
	for _, at := range angleAsked.FindAllStringIndex(q, -1) {
		if notLocked.MatchString(q[:at[0]]) {
			continue
		}
		if localView.MatchString(q[:at[0]]) || angle != "" {
			return ""
		}
		angle = q[at[0]:at[1]]
	}
	return angle
}

// Respect a negative on its own too. The actor moving a prop is not
// evidence that the user banned that camera path.
func forbiddenPath(q, row string) bool {
	if localLook(q) {
		return false
	}
	for _, ban := range forbidMotion.FindAllString(q, -1) {
		for _, part := range clauses(row) {
			move := travelWord(part)
			if move == "" {
				continue
			}
			if strings.Contains(ban, move) {
				return true
			}
			for _, group := range []string{"推", "拉", "摇", "跟", "绕", "移"} {
				if strings.Contains(ban, group) && strings.Contains(move, group) {
					return true
				}
			}
		}
	}
	return false
}

func (d photography) requestedPath() string {
	move, angle := globalMove(d.brief), chosenAngle(d.brief)
	if angle != "" && angle != move {
		angle += "，"
	} else {
		angle = ""
	}
	if move == "" && angle == "" {
		return ""
	}
	if move != "" && hasTravel(d.scene) && !strings.Contains(move, travelWord(d.scene)) {
		return ""
	}
	if move != "" {
		if containsAny(move, "横移", "侧移", "平移") {
			move += "，用前后景的速度差打开层次"
		} else if containsAny(move, "环绕", "绕拍") {
			move += "，围绕同一中心保持拍摄距离"
		} else if containsAny(move, "跟拍", "跟移", "跟镜") {
			move += "，保持跟随距离，给运动方向留出空间"
		}
		move += "，"
	}
	if beat := d.beat(d.scene); beat.end != "" {
		return angle + move + beat.trigger + "让视线落在" + beat.end + "。"
	}
	if move != "" {
		return angle + move + "构图落稳后留一拍，让主体轮廓清晰可辨。"
	}
	return angle + "保持同一观察方向，动作前后都能看清主体与周围的距离。"
}
