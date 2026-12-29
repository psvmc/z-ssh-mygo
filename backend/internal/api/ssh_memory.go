package api

import (
	"encoding/json"
	"net/http"

	"z-ssh-mygo/backend/internal/terminal"
)

// RegisterSSHMemoryRoutes 注册内存/Swap/OOM 诊断路由
func RegisterSSHMemoryRoutes(mux *http.ServeMux, sshMgr *terminal.Manager) {
	mux.HandleFunc("/api/ssh/memory/diagnose", func(w http.ResponseWriter, r *http.Request) {
		handleSSHMemoryDiagnose(w, r, sshMgr)
	})
	mux.HandleFunc("/api/ssh/memory/drop-caches", func(w http.ResponseWriter, r *http.Request) {
		handleSSHMemoryDropCaches(w, r, sshMgr)
	})
	mux.HandleFunc("/api/ssh/memory/swap", func(w http.ResponseWriter, r *http.Request) {
		handleSSHMemorySwap(w, r, sshMgr)
	})
}

func handleSSHMemoryDiagnose(w http.ResponseWriter, r *http.Request, sshMgr *terminal.Manager) {
	if !requirePostMethod(w, r) {
		return
	}
	var req struct {
		SessionID string `json:"session_id"`
	}
	if !decodeSSHUserBody(w, r, &req) {
		return
	}
	result, err := sshMgr.GetMemoryDiagnose(req.SessionID)
	if err != nil {
		writeSSHUserError(w, err)
		return
	}
	writeSSHUserSuccess(w, map[string]interface{}{
		"overview":   result.Overview,
		"swaps":      result.Swaps,
		"oom_events": result.OOMEvents,
		"top_memory": result.TopMemory,
		"swappiness": result.Swappiness,
		"raw_free":   result.RawFree,
		"raw_swapon": result.RawSwapon,
		"raw_oom":    result.RawOOM,
		"can_sudo":   result.CanSudo,
	})
}

func handleSSHMemoryDropCaches(w http.ResponseWriter, r *http.Request, sshMgr *terminal.Manager) {
	if !requirePostMethod(w, r) {
		return
	}
	var req struct {
		SessionID string `json:"session_id"`
		Level     int    `json:"level"`
	}
	if !decodeSSHUserBody(w, r, &req) {
		return
	}
	msg, err := sshMgr.DropCaches(req.SessionID, req.Level)
	if err != nil {
		writeSSHUserError(w, err)
		return
	}
	writeSSHUserSuccess(w, map[string]interface{}{"message": msg})
}

func handleSSHMemorySwap(w http.ResponseWriter, r *http.Request, sshMgr *terminal.Manager) {
	if !requirePostMethod(w, r) {
		return
	}
	var req struct {
		SessionID  string `json:"session_id"`
		Action     string `json:"action"`
		Swappiness *int   `json:"swappiness"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSONAPIError(w, http.StatusBadRequest, err.Error())
		return
	}
	msg, err := sshMgr.ControlSwap(req.SessionID, req.Action, req.Swappiness)
	if err != nil {
		writeSSHUserError(w, err)
		return
	}
	writeSSHUserSuccess(w, map[string]interface{}{"message": msg})
}
