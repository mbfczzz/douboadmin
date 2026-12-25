package core

import "strings"

// What binds the people of a plan to their photos, checked before it is a card.

const legacyStorySubjectLead = legacySubjectPriority + "按对应人物图替换角色。" + FaceReplacementPriority + "【人脸参考】"
const storyFaceRule = "【人脸参考】各被替换角色每次出镜时的脸型、五官和面部轮廓均以对应人物图为准，侧脸和表情变化时保持一致。"

func facePlanBinding(plan facePlan, ref faceReplacement, have map[string]bool, retry bool) (string, string) {
	if strings.TrimSpace(plan.Prompt) == "" || len(ref.Faces) == 0 {
		return "", missingPortrait
	}
	roles := map[string]bool{}
	owners := PortraitOwners{}
	var cast EditInstructions
	for _, face := range ref.Faces {
		role, image := strings.TrimSpace(face.Role), strings.TrimPrefix(strings.TrimSpace(face.Image), "@")
		if role == "" || strings.ContainsAny(role, "@\r\n") || len(videoMentions(role)) > 0 || roles[role] || !strings.HasPrefix(image, "图片") || !have[image] {
			return "", missingPortrait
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
			return "", "这版还带着原片，做出来容易还是原来的人。改成只用人物照片和文字分镜重拍，还是继续用原视频做？"
		}
	case "motion":
		if retry {
			return "", "上次没换成功，这版还带着原片，做出来可能又是原来的人。改成只用人物照片和文字分镜重拍，还是继续用原视频做？"
		}
	default:
		return "", "这版没说清原片怎么用。只用人物照片和文字分镜重拍，还是用原视频做？"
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
