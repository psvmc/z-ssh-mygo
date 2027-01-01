package api

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"

	"z-ssh-mygo/backend/internal/connection"
	"z-ssh-mygo/backend/internal/connlog"
	"z-ssh-mygo/backend/internal/dialog"
	"z-ssh-mygo/backend/internal/group"
	"z-ssh-mygo/backend/internal/server"
	"z-ssh-mygo/backend/internal/settings"
	"z-ssh-mygo/backend/internal/sshhome"
	"z-ssh-mygo/backend/internal/status"
	"z-ssh-mygo/backend/internal/terminal"
	"z-ssh-mygo/backend/internal/version"
)

func writeJSONAPIError(w http.ResponseWriter, code int, msg string) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(code)
	json.NewEncoder(w).Encode(map[string]interface{}{
		"success": false,
		"error":   msg,
	})
}

// Register 注册 HTTP API 路由
func Register(mux *http.ServeMux, sshMgr *terminal.Manager) {
	mux.HandleFunc("/ws", sshMgr.HandleWebSocket)
	mux.HandleFunc("/api/groups", handleGroups)
	mux.HandleFunc("/api/servers", handleServers)
	mux.HandleFunc("/api/servers/export", handleServersExport)
	mux.HandleFunc("/api/servers/detail", handleServerDetail)
	mux.HandleFunc("/api/servers/local-ssh-keys", handleLocalSSHKeys)
	mux.HandleFunc("/api/connect", handleConnect)
	mux.HandleFunc("/api/connect-terminal", func(w http.ResponseWriter, r *http.Request) {
		handleConnectTerminal(w, r, sshMgr)
	})
	mux.HandleFunc("/api/export", handleExport)
	mux.HandleFunc("/api/import", handleImport)
	mux.HandleFunc("/api/status/", handleStatus)
	mux.HandleFunc("/api/logs", handleLogs)
	mux.HandleFunc("/api/settings", handleSettings)
	mux.HandleFunc("/api/settings/sync", handleSettingsSync)
	mux.HandleFunc("/api/settings/pick-editor", handlePickEditor)
	mux.HandleFunc("/api/settings/pick-download-dir", handlePickDownloadDir)
	mux.HandleFunc("/api/compose-root", handleComposeRoot)
	mux.HandleFunc("/api/version", handleVersion)
	registerUpdateRoutes(mux)
	mux.HandleFunc("/api/system/open-path", handleOpenPath)
	mux.HandleFunc("/api/ssh/health-check", func(w http.ResponseWriter, r *http.Request) {
		handleSSHHealthCheck(w, r, sshMgr)
	})
	mux.HandleFunc("/api/ssh/zombies/action", func(w http.ResponseWriter, r *http.Request) {
		handleSSHZombieAction(w, r, sshMgr)
	})
	registerQuickCommandRoutes(mux)
	registerQuickCommandGroupRoutes(mux)
	registerServiceStatRoutes(mux)
	registerSSHFileRoutes(mux, sshMgr)
	registerSSHCommandHistoryRoutes(mux, sshMgr)
	RegisterCrontabRoutes(mux, sshMgr)
	RegisterIptablesRoutes(mux, sshMgr)
	RegisterNginxCertRoutes(mux, sshMgr)
	RegisterNginxServerRoutes(mux, sshMgr)
	RegisterSSHUserRoutes(mux, sshMgr)
	RegisterSSHMemoryRoutes(mux, sshMgr)
	RegisterSSHTimeRoutes(mux, sshMgr)
	RegisterSSHDockerMirrorRoutes(mux, sshMgr)
}

func handleOpenPath(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSONAPIError(w, http.StatusMethodNotAllowed, "Method not allowed")
		return
	}
	var req struct {
		Path string `json:"path"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSONAPIError(w, http.StatusBadRequest, err.Error())
		return
	}
	if err := dialog.OpenInFileManager(strings.TrimSpace(req.Path)); err != nil {
		writeJSONAPIError(w, http.StatusBadRequest, err.Error())
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	json.NewEncoder(w).Encode(map[string]interface{}{"success": true})
}

func handleVersion(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "Method not allowed", 405)
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	json.NewEncoder(w).Encode(map[string]interface{}{
		"success": true,
		"version": version.Version,
	})
}

// composeRootServerKey 用稳定的服务器地址标识，避免同步/导入后 ID 变化导致配置丢失
func composeRootServerKey(serverID int64) (string, error) {
	if serverID <= 0 {
		return "", fmt.Errorf("server_id 无效")
	}
	s, err := server.GetSSHByID(serverID)
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("%s:%d:%s", s.Host, s.Port, s.Username), nil
}

func handleComposeRoot(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	switch r.Method {
	case http.MethodGet:
		serverID, _ := strconv.ParseInt(r.URL.Query().Get("server_id"), 10, 64)
		key, err := composeRootServerKey(serverID)
		if err != nil {
			writeJSONAPIError(w, 400, err.Error())
			return
		}
		root, err := settings.GetComposeRoot(key)
		if err != nil {
			writeJSONAPIError(w, 500, err.Error())
			return
		}
		json.NewEncoder(w).Encode(map[string]interface{}{"success": true, "root": root})
	case http.MethodPost:
		var req struct {
			ServerID int64  `json:"server_id"`
			Root     string `json:"root"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeJSONAPIError(w, 400, err.Error())
			return
		}
		key, err := composeRootServerKey(req.ServerID)
		if err != nil {
			writeJSONAPIError(w, 400, err.Error())
			return
		}
		root := strings.TrimSpace(req.Root)
		if !strings.HasPrefix(root, "/") {
			writeJSONAPIError(w, 400, "根路径须为绝对路径")
			return
		}
		if err := settings.SetComposeRoot(key, root); err != nil {
			writeJSONAPIError(w, 500, err.Error())
			return
		}
		json.NewEncoder(w).Encode(map[string]interface{}{"success": true})
	default:
		writeJSONAPIError(w, 405, "Method not allowed")
	}
}

func handleGroups(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		groups, err := group.List()
		if err != nil {
			http.Error(w, err.Error(), 500)
			return
		}
		json.NewEncoder(w).Encode(groups)

	case http.MethodPost:
		var req struct {
			Name     string `json:"name"`
			ParentID int64  `json:"parent_id"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, err.Error(), 400)
			return
		}
		id, err := group.Create(req.Name, req.ParentID)
		if err != nil {
			http.Error(w, err.Error(), 500)
			return
		}
		json.NewEncoder(w).Encode(map[string]interface{}{"id": id, "success": true})

	case http.MethodPut:
		var req struct {
			ID       int64  `json:"id"`
			Name     string `json:"name"`
			ParentID int64  `json:"parent_id"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, err.Error(), 400)
			return
		}
		if err := group.Update(req.ID, req.Name, req.ParentID); err != nil {
			http.Error(w, err.Error(), 500)
			return
		}
		json.NewEncoder(w).Encode(map[string]bool{"success": true})

	case http.MethodDelete:
		id, _ := strconv.ParseInt(r.URL.Query().Get("id"), 10, 64)
		if err := group.Delete(id); err != nil {
			http.Error(w, err.Error(), 500)
			return
		}
		json.NewEncoder(w).Encode(map[string]bool{"success": true})

	default:
		http.Error(w, "Method not allowed", 405)
	}
}

func handleServers(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		groupIDStr := r.URL.Query().Get("group_id")
		keyword := r.URL.Query().Get("keyword")
		groupID, _ := strconv.ParseInt(groupIDStr, 10, 64)

		list, err := server.List(groupID, keyword)
		if err != nil {
			http.Error(w, err.Error(), 500)
			return
		}
		json.NewEncoder(w).Encode(list)

	case http.MethodPost:
		// 检查是否是复制操作
		if r.URL.Query().Get("action") == "clone" {
			id, _ := strconv.ParseInt(r.URL.Query().Get("id"), 10, 64)
			newID, err := server.Clone(id)
			if err != nil {
				if errors.Is(err, server.ErrNotFound) {
					http.Error(w, err.Error(), http.StatusNotFound)
				} else {
					http.Error(w, err.Error(), http.StatusInternalServerError)
				}
				return
			}
			json.NewEncoder(w).Encode(map[string]interface{}{"id": newID, "success": true})
			return
		}

		// 普通创建操作
		var req struct {
			Name       string `json:"name"`
			Host       string `json:"host"`
			Port       int    `json:"port"`
			Username   string `json:"username"`
			Password   string `json:"password"`
			PrivateKey string `json:"private_key"`
			AuthMethod string `json:"auth_method"`
			Type       string `json:"type"`
			GroupID    int64  `json:"group_id"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, err.Error(), 400)
			return
		}
		id, err := server.Create(
			req.Name, req.Host, req.Port, req.Username,
			req.Password, req.PrivateKey, req.AuthMethod, req.Type, req.GroupID,
		)
		if err != nil {
			http.Error(w, err.Error(), 500)
			return
		}
		json.NewEncoder(w).Encode(map[string]interface{}{"id": id, "success": true})

	case http.MethodPut:
		var req struct {
			ID         int64  `json:"id"`
			Name       string `json:"name"`
			Host       string `json:"host"`
			Port       int    `json:"port"`
			Username   string `json:"username"`
			Password   string `json:"password"`
			PrivateKey string `json:"private_key"`
			AuthMethod string `json:"auth_method"`
			Type       string `json:"type"`
			GroupID    int64  `json:"group_id"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, err.Error(), 400)
			return
		}
		if err := server.Update(
			req.ID, req.Name, req.Host, req.Port, req.Username,
			req.Password, req.PrivateKey, req.AuthMethod, req.Type, req.GroupID,
		); err != nil {
			http.Error(w, err.Error(), 500)
			return
		}
		json.NewEncoder(w).Encode(map[string]bool{"success": true})

	case http.MethodDelete:
		id, _ := strconv.ParseInt(r.URL.Query().Get("id"), 10, 64)
		if err := server.Delete(id); err != nil {
			http.Error(w, err.Error(), 500)
			return
		}
		json.NewEncoder(w).Encode(map[string]bool{"success": true})

	default:
		http.Error(w, "Method not allowed", 405)
	}
}

func handleConnect(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", 405)
		return
	}

	id, _ := strconv.ParseInt(r.URL.Query().Get("id"), 10, 64)
	connType := r.URL.Query().Get("type")

	s, err := connection.ConnectByType(id, connType)
	if err != nil {
		if errors.Is(err, server.ErrNotFound) {
			writeJSONAPIError(w, 404, "服务器不存在")
		} else if strings.Contains(err.Error(), "查询服务器失败") {
			writeJSONAPIError(w, 503, "服务暂时不可用，请重试")
		} else {
			writeJSONAPIError(w, 400, err.Error())
		}
		return
	}

	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	json.NewEncoder(w).Encode(map[string]interface{}{
		"success": true,
		"message": fmt.Sprintf("正在启动 %s 连接 %s:%d", strings.ToUpper(connType), s.Host, s.Port),
	})
}

func handleConnectTerminal(w http.ResponseWriter, r *http.Request, sshMgr *terminal.Manager) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", 405)
		return
	}

	id, _ := strconv.ParseInt(r.URL.Query().Get("id"), 10, 64)
	if id <= 0 {
		writeJSONAPIError(w, 400, "无效的服务器 ID")
		return
	}
	meta, err := server.GetForStatus(id)
	if err != nil {
		if errors.Is(err, server.ErrNotFound) {
			writeJSONAPIError(w, 404, "服务器不存在")
		} else {
			writeJSONAPIError(w, 503, "服务暂时不可用，请重试")
		}
		return
	}
	if meta.Type != "ssh" {
		writeJSONAPIError(w, 400, fmt.Sprintf("服务器「%s」为 %s 类型，无法打开 SSH 终端", meta.Name, strings.ToUpper(meta.Type)))
		return
	}
	s, err := server.GetSSHByID(id)
	if err != nil {
		if errors.Is(err, server.ErrNotFound) {
			writeJSONAPIError(w, 404, "服务器不存在")
		} else {
			writeJSONAPIError(w, 503, "服务暂时不可用，请重试")
		}
		return
	}

	sessionID := terminal.NewSessionID(id)
	addr := fmt.Sprintf("%s:%d", s.Host, s.Port)
	if err := sshMgr.PrepareSessionFromServer(sessionID, s); err != nil {
		connlog.Add(s.ID, s.Name, addr, "ssh", "failed", err.Error())
		writeJSONAPIError(w, 400, err.Error())
		return
	}
	connlog.Add(s.ID, s.Name, addr, "ssh", "success", "内置终端已连接")
	homePath, _ := sshMgr.GetSessionHomePath(sessionID)
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	authMethod := s.AuthMethod
	if authMethod == "" {
		authMethod = "password"
	}
	json.NewEncoder(w).Encode(map[string]interface{}{
		"success":      true,
		"session_id":   sessionID,
		"home_path":    homePath,
		"initial_path": homePath,
		"ws_url":       fmt.Sprintf("/ws?session_id=%s&server_id=%d", sessionID, id),
		"server_name":  s.Name,
		"auth_method":  authMethod,
	})
}

func handleExport(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "Method not allowed", 405)
		return
	}
	result, err := settings.ExportConfigToFile()
	if err != nil {
		writeJSONAPIError(w, 500, err.Error())
		return
	}

	resp := map[string]interface{}{
		"success":              true,
		"file":                 result.File,
		"dir":                  result.Dir,
		"groups":               result.Groups,
		"servers":              result.Servers,
		"quick_command_groups": result.QuickCommandGroups,
		"quick_commands":       result.QuickCommands,
		"service_stats":        result.ServiceStats,
	}
	if err := dialog.OpenInFileManager(result.Dir); err != nil {
		resp["open_error"] = err.Error()
	}

	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	json.NewEncoder(w).Encode(resp)
}

func handleImport(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", 405)
		return
	}

	file, _, err := r.FormFile("file")
	if err != nil {
		writeJSONAPIError(w, 400, err.Error())
		return
	}
	defer file.Close()

	raw, err := io.ReadAll(file)
	if err != nil {
		writeJSONAPIError(w, 400, err.Error())
		return
	}

	var data settings.ExportData
	if err := json.Unmarshal(raw, &data); err != nil {
		writeJSONAPIError(w, 400, "JSON 格式无效: "+err.Error())
		return
	}

	if err := settings.ImportConfig(&data); err != nil {
		writeJSONAPIError(w, 400, err.Error())
		return
	}

	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	json.NewEncoder(w).Encode(map[string]interface{}{
		"success":              true,
		"groups":               len(data.Groups),
		"servers":              len(data.Servers),
		"quick_command_groups": len(data.QuickCommandGroups),
		"quick_commands":       len(data.QuickCommands),
		"service_stats":        len(data.ServiceStats),
	})
}

func handleStatus(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "Method not allowed", 405)
		return
	}

	idStr := strings.TrimPrefix(r.URL.Path, "/api/status/")
	if idStr == "" || idStr == "/" {
		statuses, err := status.CheckAll()
		if err != nil {
			http.Error(w, err.Error(), 500)
			return
		}
		json.NewEncoder(w).Encode(statuses)
		return
	}

	id, _ := strconv.ParseInt(idStr, 10, 64)
	st, err := status.CheckOne(id)
	if err != nil {
		if errors.Is(err, server.ErrNotFound) {
			http.Error(w, "服务器不存在", http.StatusNotFound)
		} else {
			http.Error(w, err.Error(), http.StatusServiceUnavailable)
		}
		return
	}
	json.NewEncoder(w).Encode(st)
}

func handleSettings(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	switch r.Method {
	case http.MethodGet:
		s, err := settings.Get()
		if err != nil {
			json.NewEncoder(w).Encode(map[string]interface{}{"success": false, "error": err.Error()})
			return
		}
		json.NewEncoder(w).Encode(map[string]interface{}{"success": true, "data": s})

	case http.MethodPost:
		var s settings.Settings
		if err := json.NewDecoder(r.Body).Decode(&s); err != nil {
			json.NewEncoder(w).Encode(map[string]interface{}{"success": false, "error": err.Error()})
			return
		}
		if err := settings.Save(&s); err != nil {
			json.NewEncoder(w).Encode(map[string]interface{}{"success": false, "error": err.Error()})
			return
		}
		json.NewEncoder(w).Encode(map[string]interface{}{"success": true})

	default:
		http.Error(w, "Method not allowed", 405)
	}
}

func handleServersExport(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	if r.Method != http.MethodGet {
		http.Error(w, "Method not allowed", 405)
		return
	}

	idsParam := strings.TrimSpace(r.URL.Query().Get("ids"))
	if idsParam == "" {
		http.Error(w, "缺少 ids 参数", 400)
		return
	}

	var ids []int64
	for _, part := range strings.Split(idsParam, ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		id, err := strconv.ParseInt(part, 10, 64)
		if err != nil || id <= 0 {
			http.Error(w, "无效的服务器 ID", 400)
			return
		}
		ids = append(ids, id)
	}
	if len(ids) == 0 {
		http.Error(w, "缺少 ids 参数", 400)
		return
	}

	list, err := server.ListExportByIDs(ids)
	if err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	json.NewEncoder(w).Encode(list)
}

func handleServerDetail(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	if r.Method != http.MethodGet {
		http.Error(w, "Method not allowed", 405)
		return
	}
	id, _ := strconv.ParseInt(r.URL.Query().Get("id"), 10, 64)
	if id <= 0 {
		http.Error(w, "无效的服务器 ID", 400)
		return
	}
	s, err := server.GetByID(id)
	if err != nil {
		if errors.Is(err, server.ErrNotFound) {
			http.Error(w, err.Error(), http.StatusNotFound)
		} else {
			http.Error(w, err.Error(), http.StatusServiceUnavailable)
		}
		return
	}
	json.NewEncoder(w).Encode(s)
}

func handleLocalSSHKeys(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	if r.Method != http.MethodGet {
		http.Error(w, "Method not allowed", 405)
		return
	}
	keys, err := sshhome.ListPrivateKeys()
	if err != nil {
		json.NewEncoder(w).Encode(map[string]interface{}{"success": false, "error": err.Error()})
		return
	}
	json.NewEncoder(w).Encode(map[string]interface{}{
		"success": true,
		"keys":    keys,
	})
}

func handlePickEditor(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", 405)
		return
	}
	path, err := dialog.PickExecutable()
	if err != nil {
		json.NewEncoder(w).Encode(map[string]interface{}{"success": false, "error": err.Error()})
		return
	}
	if path == "" {
		json.NewEncoder(w).Encode(map[string]interface{}{"success": true, "cancelled": true})
		return
	}
	json.NewEncoder(w).Encode(map[string]interface{}{
		"success": true,
		"path":    path,
	})
}

func handlePickDownloadDir(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", 405)
		return
	}
	path, err := dialog.PickDirectory()
	if err != nil {
		json.NewEncoder(w).Encode(map[string]interface{}{"success": false, "error": err.Error()})
		return
	}
	if path == "" {
		json.NewEncoder(w).Encode(map[string]interface{}{"success": true, "cancelled": true})
		return
	}
	json.NewEncoder(w).Encode(map[string]interface{}{
		"success": true,
		"path":    path,
	})
}

func handleSettingsSync(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", 405)
		return
	}
	var req struct {
		Action string `json:"action"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		json.NewEncoder(w).Encode(map[string]interface{}{"success": false, "error": err.Error()})
		return
	}
	if err := settings.GitSync(req.Action); err != nil {
		json.NewEncoder(w).Encode(map[string]interface{}{"success": false, "error": err.Error()})
		return
	}
	json.NewEncoder(w).Encode(map[string]interface{}{"success": true})
}

func handleLogs(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		serverID, _ := strconv.ParseInt(r.URL.Query().Get("server_id"), 10, 64)
		logs, err := connlog.List(serverID)
		if err != nil {
			http.Error(w, err.Error(), 500)
			return
		}
		json.NewEncoder(w).Encode(logs)

	case http.MethodDelete:
		serverID, _ := strconv.ParseInt(r.URL.Query().Get("server_id"), 10, 64)
		if err := connlog.Clear(serverID); err != nil {
			http.Error(w, err.Error(), 500)
			return
		}
		json.NewEncoder(w).Encode(map[string]bool{"success": true})

	default:
		http.Error(w, "Method not allowed", 405)
	}
}
