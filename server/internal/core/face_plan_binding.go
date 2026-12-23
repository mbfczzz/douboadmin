package core

import "strings"

// What binds the people of a plan to their photos, checked before it is a card.

const legacyStorySubjectLead = legacySubjectPriority + "按对应人物图替换角色。" + FaceReplacementPriority + "【人脸参考】"
const storyFaceRule = "【人脸参考】各被替换角色每次出镜时的脸型、五官和面部轮廓均以对应人物图为准，侧脸和表情变化时保持一致。"

func facePlanBinding(plan facePlan, ref faceReplacement, have map[string]bool, retry bool) (string, string) {
	const missing = "这版方案还缺少明确的人脸参考。请给要替换的角色指定一张清晰正脸图，再让我按分镜重写。"
	if strings.TrimSpace(plan.Prompt) == "" || len(ref.Faces) == 0 {
		return "", missing
	}
	roles := map[string]bool{}
	owners := PortraitOwners{}
	var cast EditInstructions
	for _, face := range ref.Faces {
		role, image := strings.TrimSpace(face.Role), strings.TrimPrefix(strings.TrimSpace(face.Image), "@")
		if role == "" || strings.ContainsAny(role, "@\r\n") || len(videoMentions(role)) > 0 || roles[role] || !strings.HasPrefix(image, "图片") || !have[image] {
			return "", missing
		}
		roles[role] = true
		if err := owners.Bind(role, image); err != nil {
			return "", err.Error()
		}
		cast.AddPerson(role, image)
	}
	prefix := cast.subjectLine("", subjectPriority) + storyFaceRule
	switch ref.VideoMode {
	case "storyboard":
		if len(videoMentions(plan.Prompt+"\n"+shotText(plan))) > 0 {
			return "", "这版仍把原片列为生成素材，容易沿用原人物。请让我保留人物参考图，用文字分镜重写这一版。"
		}
	case "motion":
		if retry {
			return "", "上次复刻没换成功，这版仍带着原片，可能继续沿用原人物。请让我用人物参考图和文字分镜重写。确实要保留原视频作生成素材时，也可以单独告诉我。"
		}
	default:
		return "", "这版没有说清原片的用途。请让我用人物照片和文字分镜重写，或明确指定要保留作参考的视频。"
	}
	return prefix, ""
}

func shotText(plan facePlan) string {
	var text strings.Builder
	for _, shot := range plan.Shots {
		text.WriteString(shot.Time + "\n" + shot.Scene + "\n" + shot.Asset + "\n" + shot.Line + "\n")
	}
	return text.String()
}
