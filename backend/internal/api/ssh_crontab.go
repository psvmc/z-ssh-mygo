package api

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"

	"z-ssh-mygo/backend/internal/terminal"
)

// RegisterCrontabRoutes 注册定时任务相关路由
func RegisterCrontabRoutes(mux *http.ServeMux, sshMgr *terminal.Manager) {
	mux.HandleFunc("/api/ssh/crontab-list", func(w http.ResponseWriter, r *http.Request) {
		handleCrontabList(w, r, sshMgr)
	})
	mux.HandleFunc("/api/ssh/crontab-add", func(w http.ResponseWriter, r *http.Request) {
		handleCrontabAdd(w, r, sshMgr)
	})
	mux.HandleFunc("/api/ssh/crontab-delete", func(w http.ResponseWriter, r *http.Request) {
		handleCrontabDelete(w, r, sshMgr)
	})
}

type crontabItem struct {
	LineNumber int    `json:"line_number"`
	Schedule   string `json:"schedule"`
	Command    string `json:"command"`
	User       string `json:"user"`
}

func handleCrontabList(w http.ResponseWriter, r *http.Request, sshMgr *terminal.Manager) {
	if r.Method != http.MethodPost {
		writeJSONAPIError(w, http.StatusMethodNotAllowed, "Method not allowed")
		return
	}
	var req struct {
		SessionID string `json:"session_id"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSONAPIError(w, http.StatusBadRequest, err.Error())
		return
	}

	sess, err := sshMgr.GetSession(req.SessionID)
	if err != nil {
		writeJSONAPIError(w, http.StatusBadRequest, err.Error())
		return
	}

	// 获取当前用户的 crontab
	output, err := sess.RunCommand("crontab -l 2>/dev/null || echo ''")
	if err != nil {
		writeJSONAPIError(w, http.StatusInternalServerError, "获取定时任务失败: "+err.Error())
		return
	}

	lines := strings.Split(strings.TrimSpace(string(output)), "\n")
	var crontabs []crontabItem
	for i, line := range lines {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		// 解析 crontab 行: * * * * * command
		parts := strings.SplitN(line, " ", 6)
		if len(parts) >= 6 {
			crontabs = append(crontabs, crontabItem{
				LineNumber: i + 1,
				Schedule:   strings.Join(parts[:5], " "),
				Command:    parts[5],
				User:       sess.ServerUser,
			})
		} else if len(parts) >= 2 {
			// 可能是 @reboot 等格式
			crontabs = append(crontabs, crontabItem{
				LineNumber: i + 1,
				Schedule:   parts[0],
				Command:    strings.Join(parts[1:], " "),
				User:       sess.ServerUser,
			})
		}
	}

	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	json.NewEncoder(w).Encode(map[string]interface{}{
		"success":  true,
		"crontabs": crontabs,
	})
}

func handleCrontabAdd(w http.ResponseWriter, r *http.Request, sshMgr *terminal.Manager) {
	if r.Method != http.MethodPost {
		writeJSONAPIError(w, http.StatusMethodNotAllowed, "Method not allowed")
		return
	}
	var req struct {
		SessionID string `json:"session_id"`
		Schedule  string `json:"schedule"`
		Command   string `json:"command"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSONAPIError(w, http.StatusBadRequest, err.Error())
		return
	}

	sess, err := sshMgr.GetSession(req.SessionID)
	if err != nil {
		writeJSONAPIError(w, http.StatusBadRequest, err.Error())
		return
	}

	// 添加到 crontab
	cronLine := fmt.Sprintf("%s %s", strings.TrimSpace(req.Schedule), strings.TrimSpace(req.Command))
	cmd := fmt.Sprintf("(crontab -l 2>/dev/null; echo '%s') | crontab -", strings.ReplaceAll(cronLine, "'", "'\\''"))
	_, err = sess.RunCommand(cmd)
	if err != nil {
		writeJSONAPIError(w, http.StatusInternalServerError, "添加定时任务失败: "+err.Error())
		return
	}

	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	json.NewEncoder(w).Encode(map[string]interface{}{
		"success": true,
	})
}

func handleCrontabDelete(w http.ResponseWriter, r *http.Request, sshMgr *terminal.Manager) {
	if r.Method != http.MethodPost {
		writeJSONAPIError(w, http.StatusMethodNotAllowed, "Method not allowed")
		return
	}
	var req struct {
		SessionID  string `json:"session_id"`
		LineNumber int    `json:"line_number"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSONAPIError(w, http.StatusBadRequest, err.Error())
		return
	}

	sess, err := sshMgr.GetSession(req.SessionID)
	if err != nil {
		writeJSONAPIError(w, http.StatusBadRequest, err.Error())
		return
	}

	// 删除指定行
	cmd := fmt.Sprintf("crontab -l 2>/dev/null | sed '%dd' | crontab -", req.LineNumber)
	_, err = sess.RunCommand(cmd)
	if err != nil {
		writeJSONAPIError(w, http.StatusInternalServerError, "删除定时任务失败: "+err.Error())
		return
	}

	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	json.NewEncoder(w).Encode(map[string]interface{}{
		"success": true,
	})
}
