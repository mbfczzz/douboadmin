package api

import (
	"context"
	"doubo/server/internal/core"
	"encoding/json"
	"strings"
)

// labelRanks names the leaderboards' users (their name, else nickname) with
// a masked phone: enough to tell them apart on 工作概览.
func (a *Server) labelRanks(ctx context.Context, k *core.Rankings) error {
	if k == nil {
		return nil
	}
	lists := []*[]core.RankRow{&k.Spent, &k.Paid, &k.Jobs, &k.Failed, &k.Active, &k.Balance}
	ids, seen := []string{}, map[string]bool{}
	for _, list := range lists {
		for _, row := range *list {
			if !seen[row.UserID] {
				ids, seen[row.UserID] = append(ids, row.UserID), true
			}
		}
	}
	if len(ids) == 0 {
		return nil
	}
	page, err := a.Store.RecordPage(ctx, core.RecordQuery{Namespace: "users", IDs: ids, Page: 1, Size: len(ids)})
	if err != nil {
		return err
	}
	type user struct{ Name, Nickname, Phone string }
	users := map[string]user{}
	for _, row := range page.Items {
		var u user
		if json.Unmarshal(row.Data, &u) == nil {
			users[row.ID] = u
		}
	}
	for _, list := range lists {
		for i := range *list {
			row, u := &(*list)[i], users[(*list)[i].UserID]
			row.Name = strings.TrimSpace(u.Name)
			if row.Name == "" {
				row.Name = strings.TrimSpace(u.Nickname)
			}
			row.Phone = maskPhone(strings.TrimSpace(u.Phone))
		}
	}
	return nil
}

// maskPhone: 13812345678 → 138****5678.
func maskPhone(p string) string {
	if len(p) != 11 {
		return ""
	}
	return p[:3] + "****" + p[7:]
}
