package api

func (a *Server) hotRoutes() {
	m := a.Mux
	m.HandleFunc("GET /api/hot/discovery", a.business(a.hotDiscovery))
	m.HandleFunc("GET /api/hot/videos", a.auth("user", a.hotSearch))
	m.HandleFunc("GET /api/hot/videos/{id}", a.auth("user", a.hotDetail))
	m.HandleFunc("POST /api/hot/videos/{id}/import", a.auth("user", a.importHot))
	m.HandleFunc("POST /api/hot/link", a.auth("user", a.hotLink))
	m.HandleFunc("POST /api/hot/videos/{id}/breakdown", a.auth("user", a.hotBreakdown))
	m.HandleFunc("GET /api/hot/videos/{id}/breakdown", a.auth("user", a.hotBreakdown))
	m.HandleFunc("POST /api/remake/upload", a.auth("user", a.remakeUpload))
	m.HandleFunc("POST /api/remake/prompt", a.auth("user", a.remakeBrief))
	m.HandleFunc("GET /api/remake/{id}/edit-options", a.auth("user", a.remakeEditOptions))
	m.HandleFunc("GET /api/agent/edit-options/{asset}", a.auth("user", a.agentEditOptions))
	m.HandleFunc("GET /api/hot/history", a.auth("user", a.searchHistory))
	m.HandleFunc("DELETE /api/hot/history", a.auth("user", a.searchHistory))
}
