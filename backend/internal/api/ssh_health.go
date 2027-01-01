package api

import (
	"encoding/json"
	"net/http"

	"z-ssh-mygo/backend/internal/terminal"
)

func handleSSHHealthCheck(w http.ResponseWriter, r *http.Request, sshMgr *terminal.Manager) {
	if r.Method != http.MethodGet {
		writeSSHJSONError(w, 405, "Method not allowed")
		return
	}
	sessionID := r.URL.Query().Get("session_id")
	if sessionID == "" {
		writeSSHJSONError(w, 400, "session_id 不能为空")
		return
	}
	result, err := sshMgr.GetHealthCheck(sessionID)
	if err != nil {
		writeSSHJSONError(w, 400, err.Error())
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	json.NewEncoder(w).Encode(map[string]interface{}{
		"success": true,
		"data":    result,
	})
}

func handleSSHZombieAction(w http.ResponseWriter, r *http.Request, sshMgr *terminal.Manager) {
	if r.Method != http.MethodPost {
		writeSSHJSONError(w, 405, "Method not allowed")
		return
	}
	var req struct {
		SessionID string `json:"session_id"`
		ZombiePID int64  `json:"zombie_pid"`
		ParentPID int64  `json:"parent_pid"`
		Action    string `json:"action"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeSSHJSONError(w, 400, "请求体无效")
		return
	}
	if req.SessionID == "" {
		writeSSHJSONError(w, 400, "session_id 不能为空")
		return
	}
	msg, err := sshMgr.HandleZombieProcess(req.SessionID, req.ZombiePID, req.ParentPID, req.Action)
	if err != nil {
		writeSSHJSONError(w, 400, err.Error())
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	json.NewEncoder(w).Encode(map[string]interface{}{
		"success": true,
		"message": msg,
	})
}
