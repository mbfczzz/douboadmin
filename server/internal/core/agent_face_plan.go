package core

import (
	"encoding/json"
	"strconv"
	"strings"
)

type faceReference struct {
	Role  string `json:"role"`
	Image string `json:"image"`
}

type faceReplacement struct {
	VideoMode string          `json:"videoMode"`
	Faces     []faceReference `json:"faces"`
}

type facePlan struct {
	Kind            string          `json:"kind"`
	Prompt          string          `json:"prompt"`
	FaceReplacement json.RawMessage `json:"faceReplacement"`
	Shots           []struct {
		Time  string `json:"time"`
		Scene string `json:"scene"`
		Asset string `json:"asset"`
		Line  string `json:"line"`
	} `json:"shots"`
}

// PrepareFacePlan validates Agent's declared face replacement. It runs before
// saving the chat reply so older clients also receive the bound prompt or an
// explanation instead of a generation card with conflicting inputs.
func PrepareFacePlan(reply, question string, have map[string]bool) string {
	retry := reportedFaceMiss(question)
	hasVideo := false
	for material := range have {
		hasVideo = hasVideo || strings.HasPrefix(material, "视频")
	}
	needsBinding := retry || AgentFaceIntent(question, hasVideo)
	blocks := planFence.FindAllStringSubmatchIndex(reply, -1)
	for i := len(blocks) - 1; i >= 0; i-- {
		b := blocks[i]
		body := reply[b[4]:b[5]]
		if !(b[2] >= 0 && reply[b[2]:b[3]] == "plan") && !strings.Contains(body, `"prompt"`) {
			continue
		}
		var plan facePlan
		if json.Unmarshal([]byte(body), &plan) != nil {
			if needsBinding || strings.Contains(body, `"faceReplacement"`) {
				return "这版换脸方案还没整理完整。请让我用人脸参考图和文字分镜重新出一版。"
			}
			return reply
		}
		if plan.Kind == "image" || plan.Kind == "图片" {
			return reply
		}
		if len(plan.FaceReplacement) == 0 {
			if needsBinding {
				return "这版还没明确绑定要替换的人脸。请告诉我哪个角色用哪张清晰人脸图，我会按文字分镜重写方案。"
			}
			return reply
		}
		prefix, issue := facePlanBinding(plan, have, retry)
		if issue != "" {
			return issue
		}
		var fields map[string]json.RawMessage
		_ = json.Unmarshal([]byte(body), &fields)
		fields["prompt"], _ = json.Marshal(prefix + "\n" + plan.Prompt)
		updated, _ := json.Marshal(fields)
		header := reply[:b[0]]
		if hasVideoMention(plan.Prompt, have) {
			header = strings.TrimSpace(header) + "\n\n这版保留原视频作参考，成片可能仍带有原人物的外观特征。\n\n"
		}
		return header + reply[b[0]:b[4]] + string(updated) + reply[b[5]:]
	}
	return reply
}

func reportedFaceMiss(question string) bool {
	for _, text := range []string{"脸没换", "脸没变", "脸没有换", "五官没变", "只换了衣服，还是原来的人"} {
		if strings.Contains(question, text) {
			return true
		}
	}
	return false
}

func facePlanBinding(plan facePlan, have map[string]bool, retry bool) (string, string) {
	const missing = "这版方案还缺少明确的人脸参考。请给要替换的角色指定一张清晰正脸图，再让我按分镜重写。"
	var ref faceReplacement
	if json.Unmarshal(plan.FaceReplacement, &ref) != nil || strings.TrimSpace(plan.Prompt) == "" || len(ref.Faces) == 0 {
		return "", missing
	}
	roles := map[string]bool{}
	bindings := make([]string, 0, len(ref.Faces))
	for _, face := range ref.Faces {
		role, image := strings.TrimSpace(face.Role), strings.TrimPrefix(strings.TrimSpace(face.Image), "@")
		if role == "" || strings.ContainsAny(role, "@\r\n") || roles[role] || !strings.HasPrefix(image, "图片") || !have[image] {
			return "", missing
		}
		roles[role] = true
		bindings = append(bindings, role+"在每次出镜时的脸型、五官和面部轮廓均以@"+image+"为准，侧脸和表情变化时保持一致。")
	}
	prefix := "【人脸参考】" + strings.Join(bindings, "")
	switch ref.VideoMode {
	case "storyboard":
		if facePlanMentionsVideo(plan) || hasVideoMention(prefix, nil) {
			return "", "这版仍把原片列为生成素材，容易沿用原人物。请让我保留人物参考图，用文字分镜重写这一版。"
		}
	case "motion":
		if retry {
			return "", "上次复刻没换成功，这版仍带着原片，可能继续沿用原人物。请让我用人物参考图和文字分镜重写。确实要保留原视频作生成素材时，也可以单独告诉我。"
		}
		if !hasVideoMention(plan.Prompt, have) {
			return "", "还需要指定用来参考动作的原视频。也可以让我用人物图和文字分镜来做。"
		}
		prefix += "参考视频提供动作、场景、机位和节奏，所替换角色的脸部采用上面的人脸参考。"
	default:
		return "", "这版没有说清原片的用途。请让我用人物照片和文字分镜重写，或明确指定要保留作参考的视频。"
	}
	return prefix, ""
}

func facePlanMentionsVideo(plan facePlan) bool {
	if hasVideoMention(plan.Prompt, nil) {
		return true
	}
	for _, shot := range plan.Shots {
		if hasVideoMention(shot.Time+"\n"+shot.Scene+"\n"+shot.Asset+"\n"+shot.Line, nil) {
			return true
		}
	}
	return false
}

// Match both explicit @ references and the bare numbering older clients
// accept. A count such as 视频1条 is not a reference.
func hasVideoMention(text string, have map[string]bool) bool {
	for _, m := range mention.FindAllStringSubmatch(text, -1) {
		if m[2] != "视频" || (m[1] == "" && strings.TrimSpace(m[4]) != "") {
			continue
		}
		n := materialNumber(m[3], m[5])
		if n > 0 && (have == nil || have["视频"+strconv.Itoa(n)]) {
			return true
		}
	}
	return false
}
