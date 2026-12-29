package api

import (
	"encoding/json"
	"net/http"
	"strconv"

	"z-ssh-mygo/backend/internal/terminal"
)

func registerSSHServerToolRoutes(mux *http.ServeMux, sshMgr *terminal.Manager) {
	mux.HandleFunc("/api/ssh/sysinfo", func(w http.ResponseWriter, r *http.Request) {
		handleSSHSysinfo(w, r, sshMgr)
	})
	mux.HandleFunc("/api/ssh/process-list", func(w http.ResponseWriter, r *http.Request) {
		handleSSHProcessList(w, r, sshMgr)
	})
	mux.HandleFunc("/api/ssh/process/kill", func(w http.ResponseWriter, r *http.Request) {
		handleSSHProcessKill(w, r, sshMgr)
	})
	mux.HandleFunc("/api/ssh/dir-usage", func(w http.ResponseWriter, r *http.Request) {
		handleSSHDirUsage(w, r, sshMgr)
	})
	mux.HandleFunc("/api/ssh/dir-largest-files", func(w http.ResponseWriter, r *http.Request) {
		handleSSHDirLargestFiles(w, r, sshMgr)
	})
	mux.HandleFunc("/api/ssh/journal", func(w http.ResponseWriter, r *http.Request) {
		handleSSHJournal(w, r, sshMgr)
	})
	mux.HandleFunc("/api/ssh/net-diag", func(w http.ResponseWriter, r *http.Request) {
		handleSSHNetDiag(w, r, sshMgr)
	})
	registerSSHShellJobRoutes(mux, sshMgr)
}

func handleSSHSysinfo(w http.ResponseWriter, r *http.Request, sshMgr *terminal.Manager) {
	if r.Method != http.MethodGet {
		writeSSHJSONError(w, 405, "Method not allowed")
		return
	}
	sessionID := r.URL.Query().Get("session_id")
	if sessionID == "" {
		writeSSHJSONError(w, 400, "session_id 不能为空")
		return
	}
	info, err := sshMgr.GetSystemInfo(sessionID)
	if err != nil {
		writeSSHJSONError(w, 400, err.Error())
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	json.NewEncoder(w).Encode(map[string]interface{}{
		"success": true,
		"data":    info,
	})
}

func handleSSHProcessList(w http.ResponseWriter, r *http.Request, sshMgr *terminal.Manager) {
	if r.Method != http.MethodGet {
		writeSSHJSONError(w, 405, "Method not allowed")
		return
	}
	sessionID := r.URL.Query().Get("session_id")
	if sessionID == "" {
		writeSSHJSONError(w, 400, "session_id 不能为空")
		return
	}
	sortBy := r.URL.Query().Get("sort")
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	list, err := sshMgr.ListProcesses(sessionID, sortBy, limit)
	if err != nil {
		writeSSHJSONError(w, 400, err.Error())
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	json.NewEncoder(w).Encode(map[string]interface{}{
		"success": true,
		"data":    list,
	})
}

func handleSSHProcessKill(w http.ResponseWriter, r *http.Request, sshMgr *terminal.Manager) {
	if r.Method != http.MethodPost {
		writeSSHJSONError(w, 405, "Method not allowed")
		return
	}
	var req struct {
		SessionID string `json:"session_id"`
		PID       int64  `json:"pid"`
		Signal    string `json:"signal"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeSSHJSONError(w, 400, "请求体无效")
		return
	}
	if req.SessionID == "" {
		writeSSHJSONError(w, 400, "session_id 不能为空")
		return
	}
	if err := sshMgr.KillProcess(req.SessionID, req.PID, req.Signal); err != nil {
		writeSSHJSONError(w, 400, err.Error())
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	json.NewEncoder(w).Encode(map[string]interface{}{
		"success": true,
		"message": "进程已结束",
	})
}

func handleSSHDirUsage(w http.ResponseWriter, r *http.Request, sshMgr *terminal.Manager) {
	if r.Method != http.MethodGet {
		writeSSHJSONError(w, 405, "Method not allowed")
		return
	}
	sessionID := r.URL.Query().Get("session_id")
	if sessionID == "" {
		writeSSHJSONError(w, 400, "session_id 不能为空")
		return
	}
	path := r.URL.Query().Get("path")
	list, totalKB, err := sshMgr.GetDirUsageTop(sessionID, path)
	if err != nil {
		writeSSHJSONError(w, 400, err.Error())
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	json.NewEncoder(w).Encode(map[string]interface{}{
		"success":   true,
		"data":      list,
		"total_kb":  totalKB,
	})
}

func handleSSHDirLargestFiles(w http.ResponseWriter, r *http.Request, sshMgr *terminal.Manager) {
	if r.Method != http.MethodGet {
		writeSSHJSONError(w, 405, "Method not allowed")
		return
	}
	sessionID := r.URL.Query().Get("session_id")
	if sessionID == "" {
		writeSSHJSONError(w, 400, "session_id 不能为空")
		return
	}
	path := r.URL.Query().Get("path")
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	list, err := sshMgr.GetDirLargestFiles(sessionID, path, limit)
	if err != nil {
		writeSSHJSONError(w, 400, err.Error())
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	json.NewEncoder(w).Encode(map[string]interface{}{
		"success": true,
		"data":    list,
	})
}

func handleSSHJournal(w http.ResponseWriter, r *http.Request, sshMgr *terminal.Manager) {
	if r.Method != http.MethodGet {
		writeSSHJSONError(w, 405, "Method not allowed")
		return
	}
	sessionID := r.URL.Query().Get("session_id")
	if sessionID == "" {
		writeSSHJSONError(w, 400, "session_id 不能为空")
		return
	}
	lines, _ := strconv.Atoi(r.URL.Query().Get("lines"))
	result, err := sshMgr.GetJournalLogs(
		sessionID,
		r.URL.Query().Get("unit"),
		r.URL.Query().Get("priority"),
		r.URL.Query().Get("since"),
		lines,
	)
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

func handleSSHNetDiag(w http.ResponseWriter, r *http.Request, sshMgr *terminal.Manager) {
	if r.Method != http.MethodPost {
		writeSSHJSONError(w, 405, "Method not allowed")
		return
	}
	var req struct {
		SessionID string `json:"session_id"`
		Action    string `json:"action"`
		Target    string `json:"target"`
		URL       string `json:"url"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeSSHJSONError(w, 400, "请求体无效")
		return
	}
	if req.SessionID == "" {
		writeSSHJSONError(w, 400, "session_id 不能为空")
		return
	}
	result, err := sshMgr.RunNetworkDiag(req.SessionID, req.Action, req.Target, req.URL)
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
