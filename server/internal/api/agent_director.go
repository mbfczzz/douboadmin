package api

import (
	"context"
	"encoding/json"
	"net/http"
	"slices"

	"doubo/server/internal/core"
)

// directs marks a turn for the Agent's loop (package director) where the
// operator has switched it on for this user. It is decided once, when the
// turn is priced and sent, and kept with it: the worker goes by that. Only a
// model that is called directly takes tools, and what was tapped on a finished
// work is for the way that knows it (provider/director.go, directs).
func (a *Server) directs(ctx context.Context, user string, in *core.JobInput) {
	on, t := a.Director.All || slices.Contains(a.Director.Users, user), in.AgentTurn
	if !on && len(a.Director.Users) > 0 {
		var u struct {
			Phone string `json:"phone"`
		}
		if row, err := a.Store.Get(ctx, "users", user); err == nil && json.Unmarshal(row.Data, &u) == nil && u.Phone != "" {
			on = slices.Contains(a.Director.Users, u.Phone)
		}
	}
	if on {
		m, err := a.model(ctx, in.Model)
		_, _, direct := core.DirectChat(m.Key)
		on = err == nil && direct && in.About == ""
	}
	if t.Director, t.DirectorThinks, t.DirectorReads = on, "", on && a.Director.Reads; on {
		t.DirectorThinks = a.Director.Thinks
	}
}

// directedFor takes the mark off where the app is too old for the loop's cards:
// the turn is then quoted, held for and answered as it always was.
func directedFor(r *http.Request, t *core.AgentTurn) {
	if t != nil && (!clientCapability(r, capabilityAgentCard) || !clientCapability(r, capabilityAgentSkills)) {
		t.Director, t.DirectorThinks, t.DirectorReads = false, "", false
	}
}
