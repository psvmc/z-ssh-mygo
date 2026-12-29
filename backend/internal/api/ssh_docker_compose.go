package api

import (
	"encoding/json"
	"net/http"

	"z-ssh-mygo/backend/internal/terminal"
)

func registerSSHDockerComposeRoutes(mux *http.ServeMux, sshMgr *terminal.Manager) {
	mux.HandleFunc("/api/ssh/docker/compose", func(w http.ResponseWriter, r *http.Request) {
		handleSSHDockerComposeSearch(w, r, sshMgr)
	})
	mux.HandleFunc("/api/ssh/docker/compose/action", func(w http.ResponseWriter, r *http.Request) {
		handleSSHDockerComposeAction(w, r, sshMgr)
	})
}

func handleSSHDockerComposeSearch(w http.ResponseWriter, r *http.Request, sshMgr *terminal.Manager) {
	if r.Method != http.MethodGet {
		writeSSHJSONError(w, 405, "Method not allowed")
		return
	}
	sessionID := r.URL.Query().Get("session_id")
	if sessionID == "" {
		writeSSHJSONError(w, 400, "session_id 不能为空")
		return
	}
	root := r.URL.Query().Get("root")
	fresh := r.URL.Query().Get("fresh") == "1"
	files, err := sshMgr.FindDockerComposeFilesFresh(sessionID, root, fresh)
	if err != nil {
		writeSSHJSONError(w, 400, err.Error())
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	json.NewEncoder(w).Encode(map[string]interface{}{
		"success": true,
		"files":   files,
	})
}

func handleSSHDockerComposeAction(w http.ResponseWriter, r *http.Request, sshMgr *terminal.Manager) {
	if r.Method != http.MethodPost {
		writeSSHJSONError(w, 405, "Method not allowed")
		return
	}
	var req struct {
		SessionID string `json:"session_id"`
		Path      string `json:"path"`
		Action    string `json:"action"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeSSHJSONError(w, 400, "请求体格式错误")
		return
	}
	if req.SessionID == "" {
		writeSSHJSONError(w, 400, "session_id 不能为空")
		return
	}
	if req.Path == "" {
		writeSSHJSONError(w, 400, "path 不能为空")
		return
	}
	if req.Action != "up" && req.Action != "down" && req.Action != "start" && req.Action != "stop" {
		writeSSHJSONError(w, 400, "action 须为 up、down、start 或 stop")
		return
	}
	if err := sshMgr.ControlDockerCompose(req.SessionID, req.Path, req.Action); err != nil {
		writeSSHJSONError(w, 400, err.Error())
		return
	}
	msg := "Compose 已 UP"
	switch req.Action {
	case "down":
		msg = "Compose 已 Down"
	case "start":
		msg = "Compose 已 Start"
	case "stop":
		msg = "Compose 已 Stop"
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	json.NewEncoder(w).Encode(map[string]interface{}{
		"success": true,
		"message": msg,
	})
}
