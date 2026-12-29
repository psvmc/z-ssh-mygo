package api

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"

	"z-ssh-mygo/backend/internal/terminal"
)

// RegisterNginxCertRoutes 注册 Nginx 证书管理路由
func RegisterNginxCertRoutes(mux *http.ServeMux, sshMgr *terminal.Manager) {
	mux.HandleFunc("/api/ssh/nginx-certs", func(w http.ResponseWriter, r *http.Request) {
		handleNginxCertsList(w, r, sshMgr)
	})
	mux.HandleFunc("/api/ssh/nginx-certs/backup", func(w http.ResponseWriter, r *http.Request) {
		handleNginxCertBackup(w, r, sshMgr)
	})
	mux.HandleFunc("/api/ssh/nginx-certs/test", func(w http.ResponseWriter, r *http.Request) {
		handleNginxCertTest(w, r, sshMgr)
	})
	mux.HandleFunc("/api/ssh/nginx-certs/restart", func(w http.ResponseWriter, r *http.Request) {
		handleNginxCertRestart(w, r, sshMgr)
	})
}

func handleNginxCertsList(w http.ResponseWriter, r *http.Request, sshMgr *terminal.Manager) {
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

	list, err := sshMgr.ListNginxCerts(sessionID, root)
	if err != nil {
		writeJSONAPIError(w, http.StatusBadRequest, err.Error())
		return
	}
	if list == nil {
		list = &terminal.NginxCertsResult{
			Certs:         []terminal.NginxCertInfo{},
			NoCertConfigs: []string{},
		}
	}
	if list.Certs == nil {
		list.Certs = []terminal.NginxCertInfo{}
	}
	if list.NoCertConfigs == nil {
		list.NoCertConfigs = []string{}
	}

	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	json.NewEncoder(w).Encode(map[string]interface{}{
		"success":         true,
		"root":            terminal.NormalizeNginxConfRoot(root),
		"certs":           list.Certs,
		"no_cert_configs": list.NoCertConfigs,
	})
}

func handleNginxCertBackup(w http.ResponseWriter, r *http.Request, sshMgr *terminal.Manager) {
	if r.Method != http.MethodPost {
		writeJSONAPIError(w, http.StatusMethodNotAllowed, "Method not allowed")
		return
	}
	var req struct {
		SessionID string `json:"session_id"`
		Root      string `json:"root"`
		Path      string `json:"path"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSONAPIError(w, http.StatusBadRequest, err.Error())
		return
	}
	if strings.TrimSpace(req.SessionID) == "" {
		writeJSONAPIError(w, http.StatusBadRequest, "session_id 不能为空")
		return
	}
	if strings.TrimSpace(req.Path) == "" {
		writeJSONAPIError(w, http.StatusBadRequest, "path 不能为空")
		return
	}

	dest, err := sshMgr.BackupNginxConfig(req.SessionID, req.Root, req.Path)
	if err != nil {
		writeJSONAPIError(w, http.StatusBadRequest, err.Error())
		return
	}

	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	json.NewEncoder(w).Encode(map[string]interface{}{
		"success": true,
		"path":    dest,
		"message": "已移动到备份目录",
	})
}

func decodeNginxSessionReq(r *http.Request) (sessionID string, err error) {
	var req struct {
		SessionID string `json:"session_id"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		return "", err
	}
	sessionID = strings.TrimSpace(req.SessionID)
	if sessionID == "" {
		return "", fmt.Errorf("session_id 不能为空")
	}
	return sessionID, nil
}

func handleNginxCertTest(w http.ResponseWriter, r *http.Request, sshMgr *terminal.Manager) {
	if r.Method != http.MethodPost {
		writeJSONAPIError(w, http.StatusMethodNotAllowed, "Method not allowed")
		return
	}
	sessionID, err := decodeNginxSessionReq(r)
	if err != nil {
		writeJSONAPIError(w, http.StatusBadRequest, err.Error())
		return
	}

	ok, output, err := sshMgr.TestNginxConfig(sessionID)
	if err != nil {
		writeJSONAPIError(w, http.StatusBadRequest, err.Error())
		return
	}

	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	json.NewEncoder(w).Encode(map[string]interface{}{
		"success": true,
		"ok":      ok,
		"output":  output,
		"message": map[bool]string{true: "配置检测通过", false: "配置检测未通过"}[ok],
	})
}

func handleNginxCertRestart(w http.ResponseWriter, r *http.Request, sshMgr *terminal.Manager) {
	if r.Method != http.MethodPost {
		writeJSONAPIError(w, http.StatusMethodNotAllowed, "Method not allowed")
		return
	}
	sessionID, err := decodeNginxSessionReq(r)
	if err != nil {
		writeJSONAPIError(w, http.StatusBadRequest, err.Error())
		return
	}

	output, err := sshMgr.RestartNginx(sessionID)
	if err != nil {
		writeJSONAPIError(w, http.StatusBadRequest, err.Error())
		return
	}

	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	json.NewEncoder(w).Encode(map[string]interface{}{
		"success": true,
		"output":  output,
		"message": "Nginx 已重启",
	})
}
