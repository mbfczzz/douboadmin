package core

import "strings"

// DefaultReferenceSizeMB is the public and server-side fallback when the
// operator leaves a reference-size field at zero.
const DefaultReferenceSizeMB = 50

// ReferenceSizeLimitMB is the effective per-file limit used by quote,
// submission and the worker's last preflight.
func ReferenceSizeLimitMB(m Model, mode, kind string) float64 {
	limit := float64(DefaultReferenceSizeMB)
	if m.Kind == "image" && kind == "image" && m.Settings.MaxRefImageSizeMB > 0 {
		return m.Settings.MaxRefImageSizeMB
	}
	if m.Kind != "video" {
		return limit
	}
	prefix := NormalizeGenerationMode(mode)
	if prefix == "omni_ref" || prefix == VideoEdit {
		prefix = "omniRef"
	}
	if configured := m.Settings.RefLimits[prefix+"."+strings.ToLower(kind)+"SizeMB"]; configured > 0 {
		return configured
	}
	return limit
}
