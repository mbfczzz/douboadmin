package hotvideo

import (
	"doubo/server/internal/core"
	"doubo/server/internal/vision"
	"fmt"
	"slices"
	"strings"
)

// EditPrompt describes the changes on the original timeline. Keep every
// binding or fail explicitly, even with an unusually small prompt budget.
func EditPrompt(b *vision.Breakdown, images, limit int, swaps []Swap) (string, error) {
	return EditPromptFor(b, images, limit, swaps, "")
}

// EditPromptFor also files what the user asked (see Original.Request).
func EditPromptFor(b *vision.Breakdown, images, limit int, swaps []Swap, request string) (string, error) {
	unique, err := uniqueSwaps(swaps)
	if err != nil {
		return "", err
	}
	instructions, err := swapInstructions(b, images, unique, request)
	if err != nil {
		return "", err
	}
	return instructions.Prompt(limit)
}

// swapInstructions: the swaps as the Agent binds them; with people
// swapped, the people not swapped are kept as they are (the swap rows say
// so), then the user's request.
func swapInstructions(b *vision.Breakdown, images int, unique []Swap, request string) (core.EditInstructions, error) {
	e := core.EditInstructions{Source: "视频1"}
	var replaced []string
	for _, s := range unique {
		change := "将" + s.Name + "替换为" + pictureOf(b, s)
		replaced = append(replaced, s.Name)
		switch kindOf(b, s.Name) {
		case "person":
			photo := fmt.Sprintf("图片%d", s.Picture)
			e.AddPerson(s.Name, photo)
			e.SetLook(photo, s.Look)
			continue
		case "product":
			e.Product = true
		}
		e.Changes = append(e.Changes, change)
	}
	e.Wardrobe = strings.Join(wardrobeRefs(b, unique), "、")
	e.Places = placesOf(b, replaced...)
	if len(unique) == 0 {
		for i := 1; i <= images; i++ {
			e.Changes = append(e.Changes, fmt.Sprintf("用@图片%d替换原片中对应的主体", i))
		}
	}
	if kept := keptSubjects(b, unique); e.HasPeople() && kept != "" {
		e.Notes = append(e.Notes, kept+"保持原样")
	}
	if err := e.Request(request); err != nil {
		return core.EditInstructions{}, err
	}
	return e, nil
}

// keptSubjects names the breakdown's people no swap replaces (an unswapped
// garment is the replaced person's, and naming it draws it again).
func keptSubjects(b *vision.Breakdown, swaps []Swap) string {
	var kept []string
	if b != nil {
		for _, subject := range b.Subjects {
			if name := strings.TrimSpace(subject.Name); name != "" && subject.Kind == "person" && !slices.ContainsFunc(swaps, func(s Swap) bool { return s.Name == name }) {
				kept = append(kept, name)
			}
		}
	}
	return strings.Join(kept, "、")
}

func uniqueSwaps(swaps []Swap) ([]Swap, error) {
	seen := map[string]int{}
	var unique []Swap
	for _, s := range swaps {
		if picture, ok := seen[s.Name]; ok {
			if picture != s.Picture {
				return nil, fmt.Errorf("同一主体不能同时替换为不同图片")
			}
			continue
		}
		unique = append(unique, s)
		seen[s.Name] = s.Picture
	}
	return unique, nil
}
