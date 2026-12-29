package api

import (
	"encoding/json"
	"net/http"

	"z-ssh-mygo/backend/internal/terminal"
)

func registerSSHShellJobRoutes(mux *http.ServeMux, sshMgr *terminal.Manager) {
	mux.HandleFunc("/api/ssh/shell-jobs", func(w http.ResponseWriter, r *http.Request) {
		handleSSHShellJobs(w, r, sshMgr)
	})
	mux.HandleFunc("/api/ssh/shell-jobs/action", func(w http.ResponseWriter, r *http.Request) {
		handleSSHShellJobAction(w, r, sshMgr)
	})
}

func handleSSHShellJobs(w http.ResponseWriter, r *http.Request, sshMgr *terminal.Manager) {
	if r.Method != http.MethodGet {
		writeSSHJSONError(w, 405, "Method not allowed")
		return
	}
	sessionID := r.URL.Query().Get("session_id")
	if sessionID == "" {
		writeSSHJSONError(w, 400, "session_id 不能为空")
		return
	}
	autoSuspend := r.URL.Query().Get("auto_suspend") == "1" || r.URL.Query().Get("auto_suspend") == "true"
	data, err := sshMgr.ListShellJobs(sessionID, autoSuspend)
	if err != nil {
		writeSSHJSONError(w, 400, err.Error())
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	json.NewEncoder(w).Encode(map[string]interface{}{
		"success": true,
		"data":    data,
	})
}

func handleSSHShellJobAction(w http.ResponseWriter, r *http.Request, sshMgr *terminal.Manager) {
	if r.Method != http.MethodPost {
		writeSSHJSONError(w, 405, "Method not allowed")
		return
	}
	var req struct {
		SessionID string `json:"session_id"`
		Action    string `json:"action"`
		JobNum    int    `json:"job_num"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeSSHJSONError(w, 400, "无效的请求体")
		return
	}
	if req.SessionID == "" {
		writeSSHJSONError(w, 400, "session_id 不能为空")
		return
	}
	if req.Action == "" {
		writeSSHJSONError(w, 400, "action 不能为空")
		return
	}
	if err := sshMgr.ShellJobAction(req.SessionID, req.Action, req.JobNum); err != nil {
		writeSSHJSONError(w, 400, err.Error())
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	json.NewEncoder(w).Encode(map[string]interface{}{
		"success": true,
		"message": "操作已发送到终端",
	})
}
