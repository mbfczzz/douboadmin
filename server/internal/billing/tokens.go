package billing

import (
	"doubo/server/internal/core"
	"math"
	"slices"
	"time"
)

// Upper bounds for one chat turn. A token is at most one character for the
// Chinese and English the models see, so characters bound tokens from above.
const (
	// provider.trimTurns: earlier turns (8000) + system prompt and summary
	// (ChatSystemChars) + slack for labels and the summary instruction (1000). A newest
	// plan longer than a reply's 4000 (provider.planKeep) and a long reply's
	// further calls (provider.continueReply) are not held for: holding every
	// message for a rare 20,000-character plan would raise it about 6×.
	// Settlement charges at most the hold, so the user never pays more than
	// shown; the platform bears that rare excess.
	chatHistoryChars = 8000 + ChatSystemChars + 1000
	// ChatSystemChars bounds an Agent turn's system prompt: the contract with
	// the longest skill (一键复刻, about 7100) plus the models' lengths, the
	// AgentNote (credits, recent works, a 抖音 account) and what the
	// project's pictures are (provider.pictureNotesMax, 700). Kept by
	// provider's TestTheSystemPromptFitsTheHold.
	ChatSystemChars = 10700
	// provider.summarize: an earlier summary and the turns folded into it, and
	// the summary it writes (charged at the output price).
	SummaryInputChars = 12000
	SummaryOutput     = 600
	tokensPerImage    = 1500
	// A turn of the Agent's loop (package director) brings the whole talk
	// (provider.directorHistory), how things stand and its tools, and may take
	// a second call to put a plan right. Later calls are nearly all served from
	// the provider's cache; what a rare turn costs beyond the hold is borne.
	DirectorInputChars = 60000
	directorCalls      = 2
	// TokensPerVideo bounds a video a model watches itself (frames at 1 fps).
	TokensPerVideo = 20000
)

// DirectorThinking is how many tokens its model may reason for besides the reply.
func DirectorThinking(effort string) int { return map[string]int{"low": 8192, "high": 24576}[effort] }

// DirectorOutput is how many tokens all calls of such a turn may write.
func DirectorOutput(s core.ModelSettings, effort string) int {
	return s.OutputTokens()*directorCalls + DirectorThinking(effort)
}

// Tokens is one turn's usage; Cached is the part of Input the provider read
// from its cache (charged at the cache price).
type Tokens struct{ Input, Cached, Output int }

// ChatInputCap is the most input tokens one turn can send.
func ChatInputCap(in core.JobInput) int { return chatInputCap(in, tokensPerImage) }

// chatInputCap with each material allowed perAsset tokens (more when the
// model watches videos itself).
func chatInputCap(in core.JobInput, perAsset int) int {
	n := len([]rune(in.Prompt)) + perAsset*len(in.Assets)
	if t := in.AgentTurn; t != nil && t.Director {
		return n + DirectorInputChars
	}
	if in.Purpose == "" || in.Purpose == "agent" {
		n += chatHistoryChars
	} else {
		// Standalone writing gets one short system message and no history.
		n += len([]rune(core.WritingDirection(in)))
	}
	if in.SessionID != "" {
		n += SummaryInputChars
	}
	return n
}

// Peak reports DeepSeek's peak hours: Beijing time, Monday–Friday,
// 9:00–12:00 and 14:00–18:00 (public holidays are not known here and count
// as working days).
func Peak(at time.Time) bool {
	t := at.In(time.FixedZone("CST", 8*3600))
	if t.Weekday() == time.Saturday || t.Weekday() == time.Sunday {
		return false
	}
	h := t.Hour()
	return h >= 9 && h < 12 || h >= 14 && h < 18
}

func rate(s core.ModelSettings, peak bool) float64 {
	if peak && s.PeakPriceRate > 0 {
		return s.PeakPriceRate
	}
	return 1
}

// TokenPoints prices usage in points (prices are per 1,000 tokens).
func TokenPoints(s core.ModelSettings, t Tokens, peak bool) float64 {
	cached := s.TokenInputPrice
	if s.TokenCachedPrice != nil {
		cached = *s.TokenCachedPrice
	}
	hit := min(max(t.Cached, 0), t.Input)
	p := float64(t.Input-hit)*s.TokenInputPrice + float64(hit)*cached + float64(t.Output)*s.TokenOutputPrice
	return p * rate(s, peak) / 1000
}

// TokenUnits is the point units for actual usage, rounded up to 0.01.
func TokenUnits(s core.ModelSettings, t Tokens, peak bool) (int64, error) {
	p := TokenPoints(s, t, peak)
	return core.PointUnits(math.Ceil(p*float64(core.PointScale)-1e-9) / float64(core.PointScale))
}

// tokenHold is the most a turn can cost: nothing cached, the longest reply
// and summary, at the peak price (whenever it is sent).
func tokenHold(m core.Model, in core.JobInput) (int64, error) {
	s := m.Settings
	if s.TokenCachedPrice != nil && *s.TokenCachedPrice > s.TokenInputPrice {
		s.TokenInputPrice = *s.TokenCachedPrice
	}
	out := s.OutputTokens()
	if in.SessionID != "" {
		out += SummaryOutput
	}
	if t := in.AgentTurn; t != nil && t.Director {
		out = DirectorOutput(s, t.DirectorThinks)
	}
	perAsset := tokensPerImage
	if slices.Contains(m.ReferenceTypes, "video") {
		perAsset = TokensPerVideo
	}
	return TokenUnits(s, Tokens{Input: chatInputCap(in, perAsset), Output: out}, s.PeakPriceRate > 1)
}
