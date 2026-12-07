package provider

import "doubo/server/internal/billing"

// ChatInputError (an execution's errorType): a chat turn (or an AI混剪)
// failed for what the user sent (pictures, length, content, materials); its
// message says how to fix it and is shown to them as written (api
// presentJob), not as a system error.
const ChatInputError = "chat_input"

// estimateTokens bounds a request's tokens by the characters of its
// messages (and 1500 per picture) when the provider reported none: content
// only, not JSON keys or picture addresses.
func estimateTokens(messages []any) int {
	n := 0
	var count func(v any)
	count = func(v any) {
		switch x := v.(type) {
		case string:
			n += len([]rune(x))
		case []any:
			for _, part := range x {
				count(part)
			}
		case map[string]string:
			if x["type"] != "image_url" {
				count(x["content"])
				count(x["text"])
			}
		case map[string]any:
			if x["type"] == "image_url" {
				n += 1500
				return
			}
			if x["type"] == "video_url" {
				n += billing.TokensPerVideo
				return
			}
			count(x["content"])
			count(x["text"])
		}
	}
	count(messages)
	return n
}
