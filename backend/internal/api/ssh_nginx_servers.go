package api

import (
	"encoding/json"
	"net/http"

	"z-ssh-mygo/backend/internal/terminal"
)

// RegisterNginxServerRoutes 注册 Nginx 服务管理路由
func RegisterNginxServerRoutes(mux *http.ServeMux, sshMgr *terminal.Manager) {
	mux.HandleFunc("/api/ssh/nginx-servers", func(w http.ResponseWriter, r *http.Request) {
		handleNginxServersList(w, r, sshMgr)
	})
}

func handleNginxServersList(w http.ResponseWriter, r *http.Request, sshMgr *terminal.Manager) {
	if r.Method != http.MethodGet {
		writeJSONAPIError(w, http.StatusMethodNotAllowed, "Method not allowed")
		return
	}
	sessionID := r.URL.Query().Get("session_id")
	if sessionID == "" {
		writeJSONAPIError(w, http.StatusBadRequest, "session_id 不能为空")
		return
	}
	root := r.URL.Query().Get("root")

	list, err := sshMgr.ListNginxServers(sessionID, root)
	if err != nil {
		writeJSONAPIError(w, http.StatusBadRequest, err.Error())
		return
	}
	if list == nil {
		list = &terminal.NginxServersResult{Servers: []terminal.NginxServerInfo{}}
	}
	if list.Servers == nil {
		list.Servers = []terminal.NginxServerInfo{}
	}

	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	json.NewEncoder(w).Encode(map[string]interface{}{
		"success": true,
		"root":    terminal.NormalizeNginxConfRoot(root),
		"servers": list.Servers,
	})
}
