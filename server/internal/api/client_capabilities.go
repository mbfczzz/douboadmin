package api

import (
	"doubo/server/internal/core"
	"net/http"
	"strings"
)

const (
	capabilityHeader          = "X-Doubo-Capabilities"
	capabilityVisitorBrowse   = "visitor-browse-v1"
	capabilityVideoTokenPrice = "video-token-pricing-v1"
	// Seedream 按量: the confirmation says 按实际生成张数, plan cards say 最多.
	capabilityImageUsagePrice = "image-usage-pricing-v1"
	// Agent projects may hold audio (音频N): a client without it numbers
	// every non-picture as a video, so it is asked to update instead.
	capabilityAgentAudio = "agent-audio-v1"
	// Skills switched in a project (a main one, assists on top): a client
	// without it is shown only the four skills it knows.
	capabilityAgentSkills     = "agent-skills-v2"
	capabilitySubtitles       = "agent-subtitles-v1"
	capabilityRemoveSubtitles = "agent-remove-subtitles-v1"
	capabilitySound           = "agent-sound-v1"
	// A long drama made part by part (core/agent_film.go): the client sends
	// a plan's part back and re-reads a project the Agent added a picture to.
	capabilityAgentFilm = "agent-film-v1"
	// 后期 of finished videos planned by the Agent (core/post.go): the client
	// shows such a plan and submits it as it is.
	capabilityAgentPost = "agent-post-v1"
	// 复刻模式 as a way of its own beside 编辑模式 (core/recast.go): the client
	// lists 原片复刻 models there and no longer among the edit models, so it is
	// told to choose 复刻模式 where an older one is told to pick the model.
	capabilityRecastMode = "recast-mode-v1"
	// The Agent's plan card opens on the way the plan recommends, and its
	// buttons send at once (core.AgentTurn.Card): it is not told in words.
	capabilityAgentCard = "agent-card-v1"
	// 「视频转白模」 on the 创作 page (core/agent_whitemodel.go): the Agent
	// leads there; an older client is given the prompt for 编辑模式.
	capabilityWhiteModel = "white-model-v1"
)

// agentAudioUpdate: what an older mini-program is told of a project with audio.
const agentAudioUpdate = "这个项目里有音频素材，请更新到最新版小程序后再打开"

func clientCapability(r *http.Request, capability string) bool {
	values := strings.FieldsFunc(r.Header.Get(capabilityHeader), func(char rune) bool {
		return char == ',' || char == ' ' || char == '\t'
	})
	for _, value := range values {
		if value == capability {
			return true
		}
	}
	return false
}

// Pass the effective model: admin settings can narrow a mixed card to edit only.
func clientSupportsModel(r *http.Request, model core.Model) bool {
	if model.EditOnly() && !clientCapability(r, capabilityAgentEdit) {
		return false
	}
	if _, ark := core.ArkVideo(model.Key); ark && !clientCapability(r, capabilityVideoTokenPrice) {
		return false
	}
	if _, ark := core.ArkImage(model.Key); ark && !clientCapability(r, capabilityImageUsagePrice) {
		return false // an older build would word its 按量 price as tokens
	}
	// Reference-video pricing is server-side: every client confirms the total
	// returned by /jobs/quote, so it is safe to keep these models visible.
	return true
}
