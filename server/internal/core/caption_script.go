package core

// CaptionScript contains only spoken text in the submitted video prompt.
// Descriptions, unsigned role labels and lettering on screen aren't a
// transcript. It is used to check spelling, never to supply missing speech.
func CaptionScript(prompt string) []string {
	var lines []string
	for _, m := range mouths(prompt) {
		if !m.blank && m.words != "" {
			lines = append(lines, m.words)
		}
	}
	return lines
}
