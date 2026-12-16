package api

import (
	"doubo/server/internal/core"
	"errors"
	"net/http"
)

func (a *Server) selectableSkill(id string) bool {
	_, known := core.AgentSkillByID(id)
	return known && (id != "douyin" || a.Hot.Ready())
}

// Older projects appended pins in selection order. Read the last available
// one without changing stored projects or snapshots of already queued jobs.
func (a *Server) activeAgentSkills(ids []string) []string {
	if ids == nil {
		return nil // pre-pinning projects still use their original skill
	}
	for i := len(ids) - 1; i >= 0; i-- {
		if a.selectableSkill(ids[i]) {
			return []string{ids[i]}
		}
	}
	return []string{}
}

func (a *Server) agentPinned(ids []string) ([]string, error) {
	if len(ids) > core.MaxAgentSkills {
		return nil, errors.New("一次只能选择一个技能，请先取消已选技能")
	}
	if len(ids) == 1 && (!a.selectableSkill(ids[0]) || core.RetiredAgentSkills[ids[0]]) { // older projects keep theirs, none is newly pinned
		return nil, errors.New("技能不可用，请重新选择")
	}
	return ids, nil
}

// Pre-picker clients display only Skill. Project a compatible name into
// the response without replacing the project's original creation skill.
func (a *Server) sessionView(r *http.Request, s core.AgentSession) core.AgentSession {
	s.Skills = a.activeAgentSkills(s.Skills)
	if s.Skills != nil && !clientCapability(r, capabilityAgentSkills) {
		s.Skill = "general"
		if len(s.Skills) == 1 {
			if skill, ok := core.AgentSkillByID(s.Skills[0]); ok && skill.Legacy {
				s.Skill = skill.ID
			}
		}
	}
	return s
}
