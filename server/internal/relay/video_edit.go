package relay

import (
	"context"
	"doubo/server/internal/core"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
)

// VideoEditor is a read-only view of this account's edit contract. No route
// information, pricing or settings are written back into the operator's models.
type VideoEditor struct {
	Images int
	// Recast: the recast_mode values of a 原片复刻 card, which needs one of
	// them and at least one picture with every edit; none for any other.
	Recast []string
	schema Schema
	rules  editConstraints
}

type editConstraints struct {
	PromptChars int                `json:"maxPromptChars"`
	MaxPrompt   int                `json:"max_prompt"`
	Videos      *int               `json:"max_videos"`
	AllowVideo  *bool              `json:"omniRefVideoEnabled"`
	Images      *int               `json:"max_images"`
	Total       *int               `json:"max_total"`
	AllowImages *bool              `json:"omniRefImageEnabled"`
	Limits      map[string]float64 `json:"refLimits"`
	Durations   []any              `json:"durations"`
	Min         int                `json:"min_duration"`
	Max         int                `json:"max_duration"`
	Resolutions []string           `json:"resolutions"`
}

func (c *Client) VideoEditors(ctx context.Context) (map[string]*VideoEditor, error) {
	rows, err := c.catalogRows(ctx)
	if err != nil {
		return nil, err
	}
	out := map[string]*VideoEditor{}
	for _, row := range rows {
		var flags struct {
			Edit   bool     `json:"video_edit"`
			Recast []string `json:"recast_modes"`
		}
		if row.Modality != "video" || json.Unmarshal(row.Schema, &flags) != nil || !flags.Edit {
			continue
		}
		var schema Schema
		var rules editConstraints
		if json.Unmarshal(row.Schema, &schema) != nil || len(row.Constraints) > 0 && json.Unmarshal(row.Constraints, &rules) != nil {
			continue
		}
		if n, ok := schema.RefLimit("video"); ok && n < 1 {
			continue
		}
		if rules.Videos != nil && *rules.Videos == 0 || rules.AllowVideo != nil && !*rules.AllowVideo {
			continue
		}
		if len(schema.Resolution) == 0 {
			schema.Resolution = row.ResolutionOptions
		}
		images := 9
		if n, ok := schema.RefLimit("image"); ok {
			images = min(images, n)
		}
		if n, ok := schema.RefLimit("total"); ok {
			images = min(images, n-1)
		}
		if rules.Images != nil {
			images = min(images, *rules.Images)
		}
		if rules.Total != nil {
			images = min(images, *rules.Total-1)
		}
		if n := rules.Limits["omniRef.imageCount"]; n > 0 {
			images = min(images, int(n))
		}
		if rules.AllowImages != nil && !*rules.AllowImages {
			images = 0
		}
		if images >= 0 && (len(flags.Recast) == 0 || images > 0) {
			out[row.ID] = &VideoEditor{images, flags.Recast, schema, rules}
		}
	}
	return out, nil
}

func (e VideoEditor) SupportsLength(length float64, seconds int) bool {
	lengths := e.schema.durations()
	if len(lengths) > 0 && (!slices.Contains(lengths, seconds) || !e.schema.DurationStrict && length < float64(lengths[0])) {
		return false
	}
	r := e.rules
	if seconds < r.Min || r.Max > 0 && seconds > r.Max {
		return false
	}
	if len(r.Durations) == 0 {
		return true
	}
	for _, v := range r.Durations {
		if strings.TrimSuffix(fmt.Sprint(v), "s") == fmt.Sprint(seconds) {
			return true
		}
	}
	return false
}

func (e VideoEditor) SupportsResolution(value string) bool {
	for _, list := range [][]string{e.schema.Resolution, e.schema.ResolutionByMode[core.VideoEdit], e.rules.Resolutions} {
		if len(list) > 0 && !slices.ContainsFunc(list, func(s string) bool { return strings.EqualFold(value, s) }) {
			return false
		}
	}
	return true
}

func (e VideoEditor) PromptLimit() int {
	limit := max(e.rules.MaxPrompt, e.rules.PromptChars)
	if e.rules.MaxPrompt > 0 && e.rules.PromptChars > 0 {
		limit = min(e.rules.MaxPrompt, e.rules.PromptChars)
	}
	if len(e.Recast) > 0 && (limit == 0 || limit > core.RecastPromptChars) {
		return core.RecastPromptChars
	}
	return limit
}

func (e VideoEditor) AllowsSize(kind string, size int64) bool {
	mb := e.rules.Limits["omniRef."+kind+"SizeMB"]
	return mb <= 0 || float64(size) <= mb*1024*1024
}

func (e VideoEditor) ImageSizeMB() float64 {
	return e.rules.Limits["omniRef.imageSizeMB"]
}
