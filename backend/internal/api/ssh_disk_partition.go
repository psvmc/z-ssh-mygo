package api

import (
	"encoding/json"
	"net/http"

	"z-ssh-mygo/backend/internal/terminal"
)

func registerSSHDiskPartitionRoutes(mux *http.ServeMux, sshMgr *terminal.Manager) {
	mux.HandleFunc("/api/ssh/disk-partition/tree", func(w http.ResponseWriter, r *http.Request) {
		handleSSHDiskPartitionTree(w, r, sshMgr)
	})
	mux.HandleFunc("/api/ssh/disk-partition/action", func(w http.ResponseWriter, r *http.Request) {
		handleSSHDiskPartitionAction(w, r, sshMgr)
	})
}

func handleSSHDiskPartitionTree(w http.ResponseWriter, r *http.Request, sshMgr *terminal.Manager) {
	if r.Method != http.MethodGet {
		writeSSHJSONError(w, http.StatusMethodNotAllowed, "Method not allowed")
		return
	}
	sessionID := r.URL.Query().Get("session_id")
	if sessionID == "" {
		writeSSHJSONError(w, 400, "session_id 不能为空")
		return
	}
	tree, err := sshMgr.GetDiskPartitionTree(sessionID)
	if err != nil {
		writeSSHJSONError(w, 400, err.Error())
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	json.NewEncoder(w).Encode(map[string]interface{}{
		"success": true,
		"tree":    tree,
	})
}

func handleSSHDiskPartitionAction(w http.ResponseWriter, r *http.Request, sshMgr *terminal.Manager) {
	if r.Method != http.MethodPost {
		writeSSHJSONError(w, http.StatusMethodNotAllowed, "Method not allowed")
		return
	}
	var req struct {
		SessionID string `json:"session_id"`
		terminal.DiskPartitionActionRequest
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeSSHJSONError(w, 400, err.Error())
		return
	}
	if req.SessionID == "" {
		writeSSHJSONError(w, 400, "session_id 不能为空")
		return
	}
	output, err := sshMgr.ExecuteDiskPartitionAction(req.SessionID, req.DiskPartitionActionRequest)
	if err != nil {
		writeSSHJSONError(w, 400, err.Error())
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	json.NewEncoder(w).Encode(map[string]interface{}{
		"success": true,
		"message": "操作成功",
		"output":  output,
	})
}
