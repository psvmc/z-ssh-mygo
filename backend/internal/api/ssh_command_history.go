package api

import (
	"encoding/json"
	"net/http"

	"z-ssh-mygo/backend/internal/terminal"
)

func registerSSHCommandHistoryRoutes(mux *http.ServeMux, sshMgr *terminal.Manager) {
	mux.HandleFunc("/api/ssh/command-history", func(w http.ResponseWriter, r *http.Request) {
		handleSSHCommandHistory(w, r, sshMgr)
	})
}

func handleSSHCommandHistory(w http.ResponseWriter, r *http.Request, sshMgr *terminal.Manager) {
	if r.Method != http.MethodGet {
		writeSSHJSONError(w, http.StatusMethodNotAllowed, "Method not allowed")
		return
	}

	sessionID := r.URL.Query().Get("session_id")
	if sessionID == "" {
		writeSSHJSONError(w, 400, "session_id 不能为空")
		return
	}

	sess, err := sshMgr.GetSession(sessionID)
	if err != nil {
		writeSSHJSONError(w, 404, "会话不存在或已断开")
		return
	}

	items, err := sess.FetchCommandHistory()
	if err != nil {
		writeSSHJSONError(w, 500, err.Error())
		return
	}

	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	json.NewEncoder(w).Encode(map[string]interface{}{
		"success": true,
		"items":   items,
	})
}
