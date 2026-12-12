package api

import (
	"doubo/server/internal/core"
	"errors"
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
	if len(ids) == 1 && !a.selectableSkill(ids[0]) {
		return nil, errors.New("技能不可用，请重新选择")
	}
	return ids, nil
}
