package core

import (
	"errors"
	"fmt"
	"regexp"
	"strings"
)

// PortraitOwners tracks only identity references within one cast. A
// product or a costume can legitimately come from the very same image.
type PortraitOwners struct {
	byPhoto map[string]string
	byRole  map[string]string
}

func (owners *PortraitOwners) Bind(role, photo string) error {
	name := portraitRole(strings.Trim(Compact(role), "【】"))
	if groupPortrait.MatchString(name) {
		return fmt.Errorf("「%s」包含多个人物，请拆分角色并分别选择不同的人物图", role)
	}
	if owners.byPhoto == nil {
		owners.byPhoto = make(map[string]string)
		owners.byRole = make(map[string]string)
	}
	name = leadRole.Replace(name)
	if previous, ok := owners.byRole[name]; ok && previous != photo {
		return fmt.Errorf("「%s」对应了多张人物图，请为同一角色选择一张照片", role)
	}
	if previous, ok := owners.byPhoto[photo]; ok && previous != role {
		return fmt.Errorf("「%s」和「%s」使用了同一张人物图，请分别选择不同的照片，或只替换其中一人", previous, role)
	}
	owners.byRole[name] = photo
	owners.byPhoto[photo] = role
	return nil
}

var (
	replacementPhoto = regexp.MustCompile(`(?:^|[；;])\s*将\s*(?:@视频[0-9]+\s*中的\s*)?([^；;。\n@]+?)\s*替换为\s*@图片([0-9]+)\s*中的人物`)
	storyPhoto       = regexp.MustCompile(`(?:^|。)\s*([^。\n@]+)在每次出镜时的脸型、五官和面部轮廓均以\s*@图片([0-9]+)\s*为准`)
)

// A saved storyboard can be updated without submitting the reference video.
// Only remove our exact legacy line for the same ordered cast.
func trimLegacyStoryBinding(prompt string, faces []faceReference) string {
	rest := strings.TrimPrefix(prompt, legacyStorySubjectLead)
	for _, face := range faces {
		image := strings.TrimPrefix(strings.TrimSpace(face.Image), "@")
		row := face.Role + "在每次出镜时的脸型、五官和面部轮廓均以@" + image + "为准，侧脸和表情变化时保持一致。"
		var ok bool
		if rest, ok = strings.CutPrefix(rest, row); !ok {
			return prompt
		}
	}
	if body, ok := strings.CutPrefix(rest, "\n"); ok {
		return body
	}
	return prompt
}

// Read our own cast row, never other mentions in dialogue or prop directions.
// Rich text editors may add spaces, blank lines or ASCII separators.
func renderedPortraits(prompt string) []faceReference {
	if !containsAny(prompt, subjectPriority, legacySubjectPriority, legacyShortPriority) {
		return nil
	}
	prompt = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(prompt), noSubtitlePrefix))
	first, rest, _ := strings.Cut(prompt, "\n")
	rest = strings.TrimSpace(rest)
	var cast string
	pattern := replacementPhoto
	switch {
	case strings.HasPrefix(first, legacyStorySubjectLead):
		cast = strings.TrimPrefix(first, legacyStorySubjectLead)
		pattern = storyPhoto
	case strings.HasPrefix(first, subjectPriority+"将") && strings.Contains(first, FaceReplacementPriority):
		cast, _, _ = strings.Cut(strings.TrimPrefix(first, subjectPriority), "。")
	case startsWithAny(first, "参考", "编辑"):
		// Full templates put the assignment on line two, short ones
		// immediately after the source sentence.
		_, inline, _ := strings.Cut(first, "。")
		for _, marker := range []string{subjectPriority, legacySubjectPriority, legacyShortPriority} {
			if tail, ok := strings.CutPrefix(strings.TrimSpace(inline), marker); ok {
				cast = tail
				break
			}
			if tail, ok := strings.CutPrefix(rest, marker); ok {
				cast = tail
				break
			}
		}
		// The assignment is the first sentence after the marker. The
		// following advice is editable and may have been removed entirely.
		cast, _, _ = strings.Cut(cast, "。")
	default:
		return nil
	}
	var faces []faceReference
	for _, match := range pattern.FindAllStringSubmatch(canonicalFiles(cast), -1) {
		faces = append(faces, faceReference{Role: portraitRole(match[1]), Image: "@图片" + match[2]})
	}
	return faces
}

func checkPortraitFiles(faces []faceReference, pictures []string) error {
	owners := PortraitOwners{}
	for _, face := range faces {
		label := strings.TrimPrefix(strings.TrimSpace(face.Image), "@")
		n := materialNumber(strings.TrimPrefix(label, "图片"), "")
		if n < 1 || n > len(pictures) {
			return fmt.Errorf("「%s」的人物图编号与所选素材不符，请重新选择", face.Role)
		}
		if err := owners.Bind(face.Role, pictures[n-1]); err != nil {
			return err
		}
	}
	return nil
}

// The same assignment checks apply whether the app sent directions with
// the swaps or appended them to the rendered prompt.
func checkRemakePortraits(note string, faces []faceReference) error {
	directions := scopeDirections(bothToo(note))
	for _, face := range faces {
		if err := checkPortraitScope(directions, face.Role, len(faces)); err != nil {
			return err
		}
	}
	if issue := checkMotionBindings(directions, facePlan{}, faceReplacement{Faces: faces}); issue != "" {
		return errors.New(issue)
	}
	return nil
}

// At quote and submission only the rendered text and ordered files remain.
// Older clients append the request after the server generated the template.
func CheckReplacementPhotos(prompt string, pictures []string) error {
	prompt, alias := hideIn(prompt)
	base, note, _ := strings.Cut(prompt, remakeNoteMarker)
	faces := renderedPortraits(base)
	if len(faces) > 0 && note != "" {
		if err := checkRemakePortraits(note, faces); err != nil {
			return alias.named(err)
		}
	}
	if err := checkPortraitFiles(faces, pictures); err != nil {
		return alias.named(err)
	}
	return nil
}
