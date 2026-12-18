package hotvideo

import (
	"doubo/server/internal/core"
	"doubo/server/internal/vision"
	"fmt"
	"strings"
)

// EditPrompt describes the changes on the original timeline. Keep every
// binding or fail explicitly, even with an unusually small prompt budget.
func EditPrompt(b *vision.Breakdown, images, limit int, swaps []Swap) (string, error) {
	e := core.EditInstructions{Source: "视频1"}
	unique, err := uniqueSwaps(swaps)
	if err != nil {
		return "", err
	}
	for _, s := range unique {
		change := "将" + s.Name + "替换为" + pictureOf(b, s)
		switch kindOf(b, s.Name) {
		case "person":
			e.AddPerson(change, s.Look)
			continue
		case "product":
			e.Product = true
		}
		e.Changes = append(e.Changes, change)
	}
	e.Wardrobe = strings.Join(wardrobeRefs(b, unique), "、")
	if len(swaps) == 0 {
		for i := 1; i <= images; i++ {
			e.Changes = append(e.Changes, fmt.Sprintf("用@图片%d替换原片中对应的主体", i))
		}
	}
	return e.Prompt(limit)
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
