package api

import (
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"path"
	"path/filepath"
	"strconv"
	"strings"

	"z-ssh-mygo/backend/internal/dialog"
	"z-ssh-mygo/backend/internal/server"
	"z-ssh-mygo/backend/internal/terminal"
)

func writeSSHJSONError(w http.ResponseWriter, code int, msg string) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(code)
	json.NewEncoder(w).Encode(map[string]interface{}{
		"success": false,
		"error":   msg,
	})
}

func registerSSHFileRoutes(mux *http.ServeMux, sshMgr *terminal.Manager) {
	mux.HandleFunc("/api/ssh/files", func(w http.ResponseWriter, r *http.Request) {
		handleSSHFiles(w, r, sshMgr)
	})
	mux.HandleFunc("/api/ssh/upload", func(w http.ResponseWriter, r *http.Request) {
		handleSSHUpload(w, r, sshMgr)
	})
	mux.HandleFunc("/api/ssh/download", func(w http.ResponseWriter, r *http.Request) {
		handleSSHDownload(w, r, sshMgr)
	})
	mux.HandleFunc("/api/ssh/sync", func(w http.ResponseWriter, r *http.Request) {
		handleSSHSync(w, r, sshMgr)
	})
	mux.HandleFunc("/api/ssh/edit", func(w http.ResponseWriter, r *http.Request) {
		handleSSHEdit(w, r, sshMgr)
	})
	mux.HandleFunc("/api/ssh/edit/save", func(w http.ResponseWriter, r *http.Request) {
		handleSSHEditSave(w, r, sshMgr)
	})
	mux.HandleFunc("/api/ssh/sudo-password", func(w http.ResponseWriter, r *http.Request) {
		handleSSHSudoPassword(w, r, sshMgr)
	})
	mux.HandleFunc("/api/ssh/copy", func(w http.ResponseWriter, r *http.Request) {
		handleSSHCopy(w, r, sshMgr)
	})
	mux.HandleFunc("/api/ssh/delete", func(w http.ResponseWriter, r *http.Request) {
		handleSSHDelete(w, r, sshMgr)
	})
	mux.HandleFunc("/api/ssh/delete-batch", func(w http.ResponseWriter, r *http.Request) {
		handleSSHDeleteBatch(w, r, sshMgr)
	})
	mux.HandleFunc("/api/ssh/replace-batch", func(w http.ResponseWriter, r *http.Request) {
		handleSSHReplaceBatch(w, r, sshMgr)
	})
	mux.HandleFunc("/api/ssh/replace-preview", func(w http.ResponseWriter, r *http.Request) {
		handleSSHReplacePreview(w, r, sshMgr)
	})
	mux.HandleFunc("/api/ssh/migrate-batch", func(w http.ResponseWriter, r *http.Request) {
		handleSSHMigrateBatch(w, r, sshMgr)
	})
	mux.HandleFunc("/api/ssh/target-session", func(w http.ResponseWriter, r *http.Request) {
		handleSSHTargetSession(w, r, sshMgr)
	})
	mux.HandleFunc("/api/ssh/install-cross-trust", func(w http.ResponseWriter, r *http.Request) {
		handleSSHInstallCrossTrust(w, r, sshMgr)
	})
	mux.HandleFunc("/api/ssh/check-cross-trust", func(w http.ResponseWriter, r *http.Request) {
		handleSSHCheckCrossTrust(w, r, sshMgr)
	})
	mux.HandleFunc("/api/ssh/ephemeral-session", func(w http.ResponseWriter, r *http.Request) {
		handleSSHEphemeralSession(w, r, sshMgr)
	})
	mux.HandleFunc("/api/ssh/clear-dir", func(w http.ResponseWriter, r *http.Request) {
		handleSSHClearDir(w, r, sshMgr)
	})
	mux.HandleFunc("/api/ssh/create", func(w http.ResponseWriter, r *http.Request) {
		handleSSHCreate(w, r, sshMgr)
	})
	mux.HandleFunc("/api/ssh/symlink", func(w http.ResponseWriter, r *http.Request) {
		handleSSHSymlink(w, r, sshMgr)
	})
	mux.HandleFunc("/api/ssh/chmod", func(w http.ResponseWriter, r *http.Request) {
		handleSSHChmod(w, r, sshMgr)
	})
	mux.HandleFunc("/api/ssh/rename", func(w http.ResponseWriter, r *http.Request) {
		handleSSHRename(w, r, sshMgr)
	})
	mux.HandleFunc("/api/ssh/compress", func(w http.ResponseWriter, r *http.Request) {
		handleSSHCompress(w, r, sshMgr)
	})
	mux.HandleFunc("/api/ssh/extract", func(w http.ResponseWriter, r *http.Request) {
		handleSSHExtract(w, r, sshMgr)
	})
	mux.HandleFunc("/api/ssh/monitor", func(w http.ResponseWriter, r *http.Request) {
		handleSSHMonitor(w, r, sshMgr)
	})
	mux.HandleFunc("/api/ssh/ip-list", func(w http.ResponseWriter, r *http.Request) {
		handleSSHIPList(w, r, sshMgr)
	})
	mux.HandleFunc("/api/ssh/port-list", func(w http.ResponseWriter, r *http.Request) {
		handleSSHPortList(w, r, sshMgr)
	})
	mux.HandleFunc("/api/ssh/service-list", func(w http.ResponseWriter, r *http.Request) {
		handleSSHServiceList(w, r, sshMgr)
	})
	mux.HandleFunc("/api/ssh/service/action", func(w http.ResponseWriter, r *http.Request) {
		handleSSHServiceAction(w, r, sshMgr)
	})
	mux.HandleFunc("/api/ssh/disk-list", func(w http.ResponseWriter, r *http.Request) {
		handleSSHDiskList(w, r, sshMgr)
	})
	mux.HandleFunc("/api/ssh/log/analyze", func(w http.ResponseWriter, r *http.Request) {
		handleSSHLogAnalyze(w, r, sshMgr)
	})
	mux.HandleFunc("/api/ssh/install-pubkey", func(w http.ResponseWriter, r *http.Request) {
		handleSSHInstallPubkey(w, r, sshMgr)
	})
	mux.HandleFunc("/api/ssh/docker", func(w http.ResponseWriter, r *http.Request) {
		handleSSHDocker(w, r, sshMgr)
	})
	mux.HandleFunc("/api/ssh/docker/action", func(w http.ResponseWriter, r *http.Request) {
		handleSSHDockerAction(w, r, sshMgr)
	})
	mux.HandleFunc("GET /api/ssh/docker/labels", func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		data, err := sshMgr.DockerLabels(q.Get("session_id"), q.Get("id"), q.Get("kind"))
		if err != nil {
			writeSSHJSONError(w, 400, err.Error())
			return
		}
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		json.NewEncoder(w).Encode(map[string]any{"success": true, "data": data})
	})
	mux.HandleFunc("/api/ssh/docker/logs", func(w http.ResponseWriter, r *http.Request) {
		handleSSHDockerLogs(w, r, sshMgr)
	})
	mux.HandleFunc("/api/ssh/docker/memory", func(w http.ResponseWriter, r *http.Request) {
		handleSSHDockerMemory(w, r, sshMgr)
	})
	mux.HandleFunc("/api/ssh/docker/prune", func(w http.ResponseWriter, r *http.Request) {
		handleSSHDockerPrune(w, r, sshMgr)
	})
	mux.HandleFunc("/api/ssh/docker/image/delete", func(w http.ResponseWriter, r *http.Request) {
		handleSSHDockerImageDelete(w, r, sshMgr)
	})
	registerSSHDockerComposeRoutes(mux, sshMgr)
	registerSSHDiskPartitionRoutes(mux, sshMgr)
	registerSSHServerToolRoutes(mux, sshMgr)
}

func handleSSHIPList(w http.ResponseWriter, r *http.Request, sshMgr *terminal.Manager) {
	if r.Method != http.MethodGet {
		writeSSHJSONError(w, 405, "Method not allowed")
		return
	}
	sessionID := r.URL.Query().Get("session_id")
	if sessionID == "" {
		writeSSHJSONError(w, 400, "session_id 不能为空")
		return
	}
	list, err := sshMgr.GetIPAddresses(sessionID)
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

func handleSSHPortList(w http.ResponseWriter, r *http.Request, sshMgr *terminal.Manager) {
	if r.Method != http.MethodGet {
		writeSSHJSONError(w, 405, "Method not allowed")
		return
	}
	sessionID := r.URL.Query().Get("session_id")
	if sessionID == "" {
		writeSSHJSONError(w, 400, "session_id 不能为空")
		return
	}
	list, err := sshMgr.GetListeningPorts(sessionID)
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

func handleSSHServiceList(w http.ResponseWriter, r *http.Request, sshMgr *terminal.Manager) {
	if r.Method != http.MethodGet {
		writeSSHJSONError(w, 405, "Method not allowed")
		return
	}
	sessionID := r.URL.Query().Get("session_id")
	if sessionID == "" {
		writeSSHJSONError(w, 400, "session_id 不能为空")
		return
	}
	list, err := sshMgr.ListHostServices(sessionID)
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

func handleSSHServiceAction(w http.ResponseWriter, r *http.Request, sshMgr *terminal.Manager) {
	if r.Method != http.MethodPost {
		writeSSHJSONError(w, 405, "Method not allowed")
		return
	}
	var req struct {
		SessionID string `json:"session_id"`
		Name      string `json:"name"`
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
	if req.Name == "" {
		writeSSHJSONError(w, 400, "name 不能为空")
		return
	}
	if !terminal.IsValidServiceAction(req.Action) {
		writeSSHJSONError(w, 400, "action 须为 start、stop 或 restart")
		return
	}
	if err := sshMgr.ControlHostService(req.SessionID, req.Name, req.Action); err != nil {
		writeSSHJSONError(w, 400, err.Error())
		return
	}
	msg := "服务已启动"
	switch req.Action {
	case "stop":
		msg = "服务已停止"
	case "restart":
		msg = "服务已重启"
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	json.NewEncoder(w).Encode(map[string]interface{}{
		"success": true,
		"message": msg,
	})
}

func handleSSHDiskList(w http.ResponseWriter, r *http.Request, sshMgr *terminal.Manager) {
	if r.Method != http.MethodGet {
		writeSSHJSONError(w, 405, "Method not allowed")
		return
	}
	sessionID := r.URL.Query().Get("session_id")
	if sessionID == "" {
		writeSSHJSONError(w, 400, "session_id 不能为空")
		return
	}
	list, err := sshMgr.ListDisks(sessionID)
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

func handleSSHLogAnalyze(w http.ResponseWriter, r *http.Request, sshMgr *terminal.Manager) {
	if r.Method != http.MethodPost {
		writeSSHJSONError(w, 405, "Method not allowed")
		return
	}
	var req struct {
		SessionID string `json:"session_id"`
		Path      string `json:"path"`
		Lines     int    `json:"lines"`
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
		writeSSHJSONError(w, 400, "请选择日志文件")
		return
	}
	if req.Lines <= 0 {
		req.Lines = 2000
	}
	if req.Lines > 20000 {
		req.Lines = 20000
	}
	result, err := sshMgr.AnalyzeLogFile(req.SessionID, req.Path, req.Lines)
	if err != nil {
		writeSSHJSONError(w, 400, err.Error())
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	json.NewEncoder(w).Encode(map[string]interface{}{
		"success": true,
		"data":    result,
		"lines":   strconv.Itoa(req.Lines),
	})
}

func handleSSHDockerLogs(w http.ResponseWriter, r *http.Request, sshMgr *terminal.Manager) {
	if r.Method != http.MethodPost {
		writeSSHJSONError(w, 405, "Method not allowed")
		return
	}
	var req struct {
		SessionID string `json:"session_id"`
		ID        string `json:"id"`
		Kind      string `json:"kind"`
		Tail      int    `json:"tail"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeSSHJSONError(w, 400, "请求体格式错误")
		return
	}
	if req.SessionID == "" {
		writeSSHJSONError(w, 400, "session_id 不能为空")
		return
	}
	if req.ID == "" {
		writeSSHJSONError(w, 400, "id 不能为空")
		return
	}
	if req.Kind != "container" && req.Kind != "swarm" {
		writeSSHJSONError(w, 400, "kind 须为 container 或 swarm")
		return
	}
	if req.Tail <= 0 {
		req.Tail = 500
	}
	logs, err := sshMgr.GetDockerServiceLogs(req.SessionID, req.ID, req.Kind, req.Tail)
	if err != nil {
		writeSSHJSONError(w, 400, err.Error())
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	json.NewEncoder(w).Encode(map[string]interface{}{
		"success": true,
		"logs":    logs,
	})
}

func handleSSHDockerImageDelete(w http.ResponseWriter, r *http.Request, sshMgr *terminal.Manager) {
	if r.Method != http.MethodPost {
		writeSSHJSONError(w, 405, "Method not allowed")
		return
	}
	var req struct {
		SessionID  string `json:"session_id"`
		ID         string `json:"id"`
		Repository string `json:"repository"`
		Tag        string `json:"tag"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeSSHJSONError(w, 400, "请求体格式错误")
		return
	}
	if req.SessionID == "" {
		writeSSHJSONError(w, 400, "session_id 不能为空")
		return
	}
	if req.ID == "" {
		writeSSHJSONError(w, 400, "id 不能为空")
		return
	}
	if err := sshMgr.RemoveDockerImage(req.SessionID, req.ID, req.Repository, req.Tag); err != nil {
		writeSSHJSONError(w, 400, err.Error())
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	json.NewEncoder(w).Encode(map[string]interface{}{
		"success": true,
		"message": "镜像已删除",
	})
}

func handleSSHDockerPrune(w http.ResponseWriter, r *http.Request, sshMgr *terminal.Manager) {
	if r.Method != http.MethodPost {
		writeSSHJSONError(w, 405, "Method not allowed")
		return
	}
	var req struct {
		SessionID  string `json:"session_id"`
		UnusedTags bool   `json:"unused_tags"`
		BuildCache bool   `json:"build_cache"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeSSHJSONError(w, 400, "请求体格式错误")
		return
	}
	if req.SessionID == "" {
		writeSSHJSONError(w, 400, "session_id 不能为空")
		return
	}
	result, err := sshMgr.PruneDockerImages(req.SessionID, req.UnusedTags, req.BuildCache)
	if err != nil {
		writeSSHJSONError(w, 400, err.Error())
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	json.NewEncoder(w).Encode(map[string]interface{}{
		"success": true,
		"message": result.Message,
		"output":  result.Output,
	})
}

func handleSSHDockerAction(w http.ResponseWriter, r *http.Request, sshMgr *terminal.Manager) {
	if r.Method != http.MethodPost {
		writeSSHJSONError(w, 405, "Method not allowed")
		return
	}
	var req struct {
		SessionID string `json:"session_id"`
		ID        string `json:"id"`
		Name      string `json:"name"`
		Kind      string `json:"kind"`
		Action    string `json:"action"`
		Replicas  int    `json:"replicas"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeSSHJSONError(w, 400, "请求体格式错误")
		return
	}
	if req.SessionID == "" {
		writeSSHJSONError(w, 400, "session_id 不能为空")
		return
	}
	if req.Kind == "" {
		writeSSHJSONError(w, 400, "kind 不能为空")
		return
	}
	if req.Action != "start" && req.Action != "stop" && req.Action != "restart" && req.Action != "delete" {
		writeSSHJSONError(w, 400, "action 须为 start、stop、restart 或 delete")
		return
	}
	if err := sshMgr.ControlDockerService(req.SessionID, req.ID, req.Name, req.Kind, req.Action, req.Replicas); err != nil {
		writeSSHJSONError(w, 400, err.Error())
		return
	}
	msg := "服务已启动"
	switch req.Action {
	case "stop":
		msg = "服务已停止"
	case "restart":
		msg = "服务已重启"
	case "delete":
		msg = "容器已删除"
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	json.NewEncoder(w).Encode(map[string]interface{}{
		"success": true,
		"message": msg,
	})
}

func handleSSHDocker(w http.ResponseWriter, r *http.Request, sshMgr *terminal.Manager) {
	if r.Method != http.MethodGet {
		writeSSHJSONError(w, 405, "Method not allowed")
		return
	}
	sessionID := r.URL.Query().Get("session_id")
	if sessionID == "" {
		writeSSHJSONError(w, 400, "session_id 不能为空")
		return
	}
	data, err := sshMgr.GetDockerOverview(sessionID)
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

func handleSSHDockerMemory(w http.ResponseWriter, r *http.Request, sshMgr *terminal.Manager) {
	if r.Method != http.MethodGet {
		writeSSHJSONError(w, 405, "Method not allowed")
		return
	}
	sessionID := r.URL.Query().Get("session_id")
	if sessionID == "" {
		writeSSHJSONError(w, 400, "session_id 不能为空")
		return
	}
	data, err := sshMgr.GetDockerServiceMemoryStats(sessionID)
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

func handleSSHInstallPubkey(w http.ResponseWriter, r *http.Request, sshMgr *terminal.Manager) {
	if r.Method != http.MethodPost {
		writeSSHJSONError(w, 405, "Method not allowed")
		return
	}
	sessionID := r.URL.Query().Get("session_id")
	if sessionID == "" {
		writeSSHJSONError(w, 400, "session_id 不能为空")
		return
	}
	result, err := sshMgr.InstallAuthorizedPublicKey(sessionID)
	if err != nil {
		writeSSHJSONError(w, 400, err.Error())
		return
	}
	msg := fmt.Sprintf("公钥 %s 已写入 %s", result.PubKeyFile, result.RemotePath)
	if result.Already {
		msg = fmt.Sprintf("公钥 %s 已存在于 %s", result.PubKeyFile, result.RemotePath)
	}
	if result.Generated {
		msg = "已在本机生成 Ed25519 密钥对，" + msg
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	json.NewEncoder(w).Encode(map[string]interface{}{
		"success":      true,
		"message":      msg,
		"pub_key_file": result.PubKeyFile,
		"generated":    result.Generated,
		"remote_path":  result.RemotePath,
		"already":      result.Already,
	})
}

func handleSSHCreate(w http.ResponseWriter, r *http.Request, sshMgr *terminal.Manager) {
	if r.Method != http.MethodPost {
		writeSSHJSONError(w, 405, "Method not allowed")
		return
	}
	sessionID := r.URL.Query().Get("session_id")
	remoteDir := r.URL.Query().Get("dir")
	name := r.URL.Query().Get("name")
	kind := r.URL.Query().Get("type")

	var (
		created string
		err     error
	)
	switch kind {
	case "dir", "folder":
		created, err = sshMgr.CreateRemoteDir(sessionID, remoteDir, name)
	case "file":
		created, err = sshMgr.CreateRemoteFile(sessionID, remoteDir, name)
	default:
		writeSSHJSONError(w, 400, "type 须为 dir 或 file")
		return
	}
	if err != nil {
		writeSSHJSONError(w, 400, err.Error())
		return
	}
	listDir := remoteDir
	if listDir == "" || listDir == "." {
		listDir, _ = sshMgr.RefreshRemoteWD(sessionID)
	}
	files, currentPath, listErr := sshMgr.ListDir(sessionID, listDir)
	if listErr != nil {
		currentPath = listDir
		files = []terminal.FileEntry{}
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	json.NewEncoder(w).Encode(map[string]interface{}{
		"success": true,
		"message": "创建成功",
		"path":    currentPath,
		"created": created,
		"files":   files,
	})
}

func handleSSHSymlink(w http.ResponseWriter, r *http.Request, sshMgr *terminal.Manager) {
	if r.Method != http.MethodPost {
		writeSSHJSONError(w, 405, "Method not allowed")
		return
	}
	var req struct {
		SessionID string `json:"session_id"`
		RemoteDir string `json:"remote_dir"`
		Name      string `json:"name"`
		Target    string `json:"target"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeSSHJSONError(w, 400, "请求体格式错误")
		return
	}
	if req.SessionID == "" {
		writeSSHJSONError(w, 400, "session_id 不能为空")
		return
	}
	if req.RemoteDir == "" {
		writeSSHJSONError(w, 400, "remote_dir 不能为空")
		return
	}
	if req.Target == "" {
		writeSSHJSONError(w, 400, "请选择指向路径")
		return
	}
	created, err := sshMgr.CreateRemoteSymlink(req.SessionID, req.RemoteDir, req.Name, req.Target)
	if err != nil {
		writeSSHJSONError(w, 400, err.Error())
		return
	}
	files, currentPath, listErr := sshMgr.ListDir(req.SessionID, req.RemoteDir)
	if listErr != nil {
		currentPath = req.RemoteDir
		files = []terminal.FileEntry{}
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	json.NewEncoder(w).Encode(map[string]interface{}{
		"success": true,
		"message": "软连接创建成功",
		"path":    currentPath,
		"created": created,
		"files":   files,
	})
}

func handleSSHCopy(w http.ResponseWriter, r *http.Request, sshMgr *terminal.Manager) {
	if r.Method != http.MethodPost {
		writeSSHJSONError(w, 405, "Method not allowed")
		return
	}
	sessionID := r.URL.Query().Get("session_id")
	remotePath := r.URL.Query().Get("path")
	dest, err := sshMgr.CopyRemotePath(sessionID, remotePath)
	if err != nil {
		writeSSHJSONError(w, 400, err.Error())
		return
	}
	wd, _ := sshMgr.RefreshRemoteWD(sessionID)
	files, currentPath, listErr := sshMgr.ListDir(sessionID, wd)
	if listErr != nil {
		currentPath = wd
		files = []terminal.FileEntry{}
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	json.NewEncoder(w).Encode(map[string]interface{}{
		"success": true,
		"message": "复制成功",
		"dest":    dest,
		"path":    currentPath,
		"files":   files,
	})
}

func handleSSHClearDir(w http.ResponseWriter, r *http.Request, sshMgr *terminal.Manager) {
	if r.Method != http.MethodPost {
		writeSSHJSONError(w, 405, "Method not allowed")
		return
	}
	sessionID := r.URL.Query().Get("session_id")
	remoteDir := r.URL.Query().Get("dir")
	if err := sshMgr.ClearRemoteDirContents(sessionID, remoteDir); err != nil {
		writeSSHJSONError(w, 400, err.Error())
		return
	}
	files, currentPath, listErr := sshMgr.ListDir(sessionID, remoteDir)
	if listErr != nil {
		currentPath = remoteDir
		files = []terminal.FileEntry{}
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	json.NewEncoder(w).Encode(map[string]interface{}{
		"success": true,
		"message": "目录已清空",
		"path":    currentPath,
		"files":   files,
	})
}

func handleSSHMigrateBatch(w http.ResponseWriter, r *http.Request, sshMgr *terminal.Manager) {
	if r.Method != http.MethodPost {
		writeSSHJSONError(w, 405, "Method not allowed")
		return
	}
	sessionID := r.URL.Query().Get("session_id")
	if sessionID == "" {
		writeSSHJSONError(w, 400, "session_id 不能为空")
		return
	}
	var req struct {
		Paths   []string `json:"paths"`
		DestDir string   `json:"dest_dir"`
		Mode    string   `json:"mode"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeSSHJSONError(w, 400, "请求体格式错误")
		return
	}
	if len(req.Paths) == 0 {
		writeSSHJSONError(w, 400, "请至少选择一项")
		return
	}
	if strings.TrimSpace(req.DestDir) == "" {
		writeSSHJSONError(w, 400, "请选择目标目录")
		return
	}

	result, err := sshMgr.MigrateRemotePaths(sessionID, req.Paths, req.DestDir, req.Mode)
	if err != nil {
		writeSSHJSONError(w, 400, err.Error())
		return
	}

	listDir := r.URL.Query().Get("dir")
	files, currentPath, listErr := sshMgr.ListDir(sessionID, listDir)
	if listErr != nil {
		wd, _ := sshMgr.RefreshRemoteWD(sessionID)
		currentPath = wd
		files = []terminal.FileEntry{}
	}

	verb := "复制"
	if strings.ToLower(req.Mode) == "move" {
		verb = "移动"
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	json.NewEncoder(w).Encode(map[string]interface{}{
		"success": result.Failed == 0,
		"message": fmt.Sprintf("已%s %d 项", verb, result.Done),
		"done":    result.Done,
		"failed":  result.Failed,
		"errors":  result.Errors,
		"path":    currentPath,
		"files":   files,
	})
}

func handleSSHTargetSession(w http.ResponseWriter, r *http.Request, sshMgr *terminal.Manager) {
	if r.Method != http.MethodPost {
		writeSSHJSONError(w, 405, "Method not allowed")
		return
	}
	var req struct {
		ServerID int64 `json:"server_id"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeSSHJSONError(w, 400, "请求体格式错误")
		return
	}
	if req.ServerID <= 0 {
		writeSSHJSONError(w, 400, "无效的服务器 ID")
		return
	}
	srv, err := server.GetSSHByID(req.ServerID)
	if err != nil {
		writeSSHJSONError(w, 400, "服务器不存在或不是 SSH 类型")
		return
	}
	info, err := sshMgr.PrepareTargetSession(req.ServerID)
	if err != nil {
		writeSSHJSONError(w, 400, err.Error())
		return
	}
	info.ServerName = srv.Name
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	json.NewEncoder(w).Encode(map[string]interface{}{
		"success": true,
		"data":    info,
	})
}

func handleSSHInstallCrossTrust(w http.ResponseWriter, r *http.Request, sshMgr *terminal.Manager) {
	if r.Method != http.MethodPost {
		writeSSHJSONError(w, 405, "Method not allowed")
		return
	}
	sourceSessionID := r.URL.Query().Get("source_session_id")
	if sourceSessionID == "" {
		sourceSessionID = r.URL.Query().Get("session_id")
	}
	if sourceSessionID == "" {
		writeSSHJSONError(w, 400, "source_session_id 不能为空")
		return
	}
	var req struct {
		TargetServerID int64 `json:"target_server_id"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeSSHJSONError(w, 400, "请求体格式错误")
		return
	}
	if req.TargetServerID <= 0 {
		writeSSHJSONError(w, 400, "请选择目标服务器")
		return
	}
	result, err := sshMgr.InstallCrossServerTrust(sourceSessionID, req.TargetServerID)
	if err != nil {
		writeSSHJSONError(w, 400, err.Error())
		return
	}
	msg := fmt.Sprintf("已将源服务器公钥 %s 写入目标 %s", result.PubKeyFile, result.RemotePath)
	if result.Generated {
		msg = fmt.Sprintf("已在源服务器生成密钥 %s，并写入目标 %s", result.PubKeyFile, result.RemotePath)
	}
	if result.Already {
		msg = fmt.Sprintf("源服务器公钥 %s 已存在于目标 %s", result.PubKeyFile, result.RemotePath)
		if result.Generated {
			msg = fmt.Sprintf("已在源服务器生成密钥 %s，并写入目标 %s", result.PubKeyFile, result.RemotePath)
		}
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	json.NewEncoder(w).Encode(map[string]interface{}{
		"success":      true,
		"message":      msg,
		"pub_key_file": result.PubKeyFile,
		"remote_path":  result.RemotePath,
		"already":      result.Already,
		"generated":    result.Generated,
	})
}

func handleSSHCheckCrossTrust(w http.ResponseWriter, r *http.Request, sshMgr *terminal.Manager) {
	if r.Method != http.MethodPost {
		writeSSHJSONError(w, 405, "Method not allowed")
		return
	}
	sourceSessionID := r.URL.Query().Get("source_session_id")
	if sourceSessionID == "" {
		sourceSessionID = r.URL.Query().Get("session_id")
	}
	if sourceSessionID == "" {
		writeSSHJSONError(w, 400, "source_session_id 不能为空")
		return
	}
	var req struct {
		TargetServerID int64 `json:"target_server_id"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeSSHJSONError(w, 400, "请求体格式错误")
		return
	}
	if req.TargetServerID <= 0 {
		writeSSHJSONError(w, 400, "请选择目标服务器")
		return
	}
	trusted, detail, err := sshMgr.CheckCrossServerTrust(sourceSessionID, req.TargetServerID)
	if err != nil {
		writeSSHJSONError(w, 400, err.Error())
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	json.NewEncoder(w).Encode(map[string]interface{}{
		"success": true,
		"trusted": trusted,
		"detail":  detail,
		"message": trustCheckMessage(trusted),
	})
}

func trustCheckMessage(trusted bool) string {
	if trusted {
		return "当前服务器已可免密登录目标服务器"
	}
	return "当前服务器无法免密登录目标服务器，请先同步密钥"
}

func handleSSHEphemeralSession(w http.ResponseWriter, r *http.Request, sshMgr *terminal.Manager) {
	if r.Method != http.MethodDelete {
		writeSSHJSONError(w, 405, "Method not allowed")
		return
	}
	sessionID := r.URL.Query().Get("session_id")
	if sessionID == "" {
		writeSSHJSONError(w, 400, "session_id 不能为空")
		return
	}
	sshMgr.RemoveEphemeralSession(sessionID)
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	json.NewEncoder(w).Encode(map[string]interface{}{"success": true})
}

func handleSSHReplacePreview(w http.ResponseWriter, r *http.Request, sshMgr *terminal.Manager) {
	if r.Method != http.MethodPost {
		writeSSHJSONError(w, 405, "Method not allowed")
		return
	}
	sessionID := r.URL.Query().Get("session_id")
	if sessionID == "" {
		writeSSHJSONError(w, 400, "session_id 不能为空")
		return
	}
	var req struct {
		Paths        []string               `json:"paths"`
		Mode         string                 `json:"mode"`
		Search       string                 `json:"search"`
		Replace      string                 `json:"replace"`
		Replacements []terminal.ReplacePair `json:"replacements"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeSSHJSONError(w, 400, "请求体格式错误")
		return
	}
	if len(req.Paths) == 0 {
		writeSSHJSONError(w, 400, "请至少选择一项")
		return
	}

	items, err := sshMgr.PreviewReplaceRemotePaths(sessionID, req.Paths, req.Mode, req.Replacements, req.Search, req.Replace)
	if err != nil {
		writeSSHJSONError(w, 400, err.Error())
		return
	}

	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	json.NewEncoder(w).Encode(map[string]interface{}{
		"success": true,
		"items":   items,
	})
}

func handleSSHReplaceBatch(w http.ResponseWriter, r *http.Request, sshMgr *terminal.Manager) {
	if r.Method != http.MethodPost {
		writeSSHJSONError(w, 405, "Method not allowed")
		return
	}
	sessionID := r.URL.Query().Get("session_id")
	if sessionID == "" {
		writeSSHJSONError(w, 400, "session_id 不能为空")
		return
	}
	var req struct {
		Paths        []string               `json:"paths"`
		Mode         string                 `json:"mode"`
		Search       string                 `json:"search"`
		Replace      string                 `json:"replace"`
		Replacements []terminal.ReplacePair `json:"replacements"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeSSHJSONError(w, 400, "请求体格式错误")
		return
	}
	if len(req.Paths) == 0 {
		writeSSHJSONError(w, 400, "请至少选择一项")
		return
	}

	result, err := sshMgr.ReplaceRemotePaths(sessionID, req.Paths, req.Mode, req.Replacements, req.Search, req.Replace)
	if err != nil {
		writeSSHJSONError(w, 400, err.Error())
		return
	}

	listDir := r.URL.Query().Get("dir")
	files, currentPath, listErr := sshMgr.ListDir(sessionID, listDir)
	if listErr != nil {
		wd, _ := sshMgr.RefreshRemoteWD(sessionID)
		currentPath = wd
		files = []terminal.FileEntry{}
	}

	msg := fmt.Sprintf("已替换 %d 项", result.Done)
	if result.Skipped > 0 {
		msg += fmt.Sprintf("，跳过 %d 项", result.Skipped)
	}

	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	json.NewEncoder(w).Encode(map[string]interface{}{
		"success": result.Failed == 0,
		"message": msg,
		"done":    result.Done,
		"skipped": result.Skipped,
		"failed":  result.Failed,
		"errors":  result.Errors,
		"path":    currentPath,
		"files":   files,
	})
}

func handleSSHDeleteBatch(w http.ResponseWriter, r *http.Request, sshMgr *terminal.Manager) {
	if r.Method != http.MethodPost {
		writeSSHJSONError(w, 405, "Method not allowed")
		return
	}
	sessionID := r.URL.Query().Get("session_id")
	if sessionID == "" {
		writeSSHJSONError(w, 400, "session_id 不能为空")
		return
	}
	var req struct {
		Paths []string `json:"paths"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeSSHJSONError(w, 400, "请求体格式错误")
		return
	}
	if len(req.Paths) == 0 {
		writeSSHJSONError(w, 400, "请至少选择一项")
		return
	}

	result := sshMgr.DeleteRemotePaths(sessionID, req.Paths)
	listDir := r.URL.Query().Get("dir")
	files, currentPath, listErr := sshMgr.ListDir(sessionID, listDir)
	if listErr != nil {
		wd, _ := sshMgr.RefreshRemoteWD(sessionID)
		currentPath = wd
		files = []terminal.FileEntry{}
	}

	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	json.NewEncoder(w).Encode(map[string]interface{}{
		"success": true,
		"message": fmt.Sprintf("已删除 %d 项", result.Deleted),
		"deleted": result.Deleted,
		"failed":  result.Failed,
		"errors":  result.Errors,
		"path":    currentPath,
		"files":   files,
	})
}

func handleSSHDelete(w http.ResponseWriter, r *http.Request, sshMgr *terminal.Manager) {
	if r.Method != http.MethodPost {
		writeSSHJSONError(w, 405, "Method not allowed")
		return
	}
	sessionID := r.URL.Query().Get("session_id")
	remotePath := r.URL.Query().Get("path")
	if err := sshMgr.DeleteRemotePath(sessionID, remotePath); err != nil {
		writeSSHJSONError(w, 400, err.Error())
		return
	}
	wd, _ := sshMgr.RefreshRemoteWD(sessionID)
	files, currentPath, listErr := sshMgr.ListDir(sessionID, wd)
	if listErr != nil {
		currentPath = wd
		files = []terminal.FileEntry{}
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	json.NewEncoder(w).Encode(map[string]interface{}{
		"success": true,
		"message": "删除成功",
		"path":    currentPath,
		"files":   files,
	})
}

func handleSSHSync(w http.ResponseWriter, r *http.Request, sshMgr *terminal.Manager) {
	if r.Method != http.MethodPost {
		writeSSHJSONError(w, 405, "Method not allowed")
		return
	}
	sessionID := r.URL.Query().Get("session_id")
	if err := sshMgr.RequestPWDFromShell(sessionID); err != nil {
		writeSSHJSONError(w, 400, err.Error())
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	json.NewEncoder(w).Encode(map[string]interface{}{
		"success": true,
		"message": "正在同步目录，请稍候",
	})
}

func handleSSHEdit(w http.ResponseWriter, r *http.Request, sshMgr *terminal.Manager) {
	if r.Method != http.MethodPost {
		writeSSHJSONError(w, 405, "Method not allowed")
		return
	}
	sessionID := r.URL.Query().Get("session_id")
	remotePath := r.URL.Query().Get("path")
	info, err := sshMgr.OpenFileInEditor(sessionID, remotePath)
	if err != nil {
		writeSSHJSONError(w, 500, err.Error())
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	json.NewEncoder(w).Encode(map[string]interface{}{
		"success":        true,
		"message":        info.Message,
		"local_path":     info.LocalPath,
		"writable":       info.Writable,
		"requires_sudo":  info.RequiresSudo,
		"sudo_available": info.SudoAvailable,
	})
}

func handleSSHEditSave(w http.ResponseWriter, r *http.Request, sshMgr *terminal.Manager) {
	if r.Method != http.MethodPost {
		writeSSHJSONError(w, 405, "Method not allowed")
		return
	}
	sessionID := r.URL.Query().Get("session_id")
	remotePath := r.URL.Query().Get("path")
	var req struct {
		Password string `json:"password"`
	}
	if r.Body != nil {
		_ = json.NewDecoder(r.Body).Decode(&req)
	}
	if req.Password != "" {
		if err := sshMgr.SetSudoPassword(sessionID, req.Password); err != nil {
			writeSSHJSONError(w, 400, err.Error())
			return
		}
	}
	if err := sshMgr.SaveEditFile(sessionID, remotePath); err != nil {
		code := 500
		if terminal.IsSudoPasswordRequired(err) {
			code = 403
		}
		writeSSHJSONError(w, code, err.Error())
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	json.NewEncoder(w).Encode(map[string]interface{}{
		"success": true,
		"message": "已保存到远程",
	})
}

func handleSSHSudoPassword(w http.ResponseWriter, r *http.Request, sshMgr *terminal.Manager) {
	if r.Method != http.MethodPost {
		writeSSHJSONError(w, 405, "Method not allowed")
		return
	}
	sessionID := r.URL.Query().Get("session_id")
	var req struct {
		Password string `json:"password"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeSSHJSONError(w, 400, err.Error())
		return
	}
	if req.Password == "" {
		writeSSHJSONError(w, 400, "sudo 密码不能为空")
		return
	}
	if err := sshMgr.SetSudoPassword(sessionID, req.Password); err != nil {
		writeSSHJSONError(w, 400, err.Error())
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	json.NewEncoder(w).Encode(map[string]interface{}{
		"success": true,
		"message": "sudo 密码已保存（仅当前会话有效）",
	})
}

func handleSSHFiles(w http.ResponseWriter, r *http.Request, sshMgr *terminal.Manager) {
	if r.Method != http.MethodGet {
		writeSSHJSONError(w, 405, "Method not allowed")
		return
	}

	sessionID := r.URL.Query().Get("session_id")
	dir := r.URL.Query().Get("path")

	files, currentPath, err := sshMgr.ListDir(sessionID, dir)
	if err != nil {
		writeSSHJSONError(w, 400, err.Error())
		return
	}

	homePath := ""
	if sess, err := sshMgr.GetSessionHomePath(sessionID); err == nil {
		homePath = sess
	}

	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	json.NewEncoder(w).Encode(map[string]interface{}{
		"success":   true,
		"path":      currentPath,
		"home_path": homePath,
		"files":     files,
	})
}

func handleSSHUpload(w http.ResponseWriter, r *http.Request, sshMgr *terminal.Manager) {
	if r.Method != http.MethodPost {
		writeSSHJSONError(w, 405, "Method not allowed")
		return
	}

	sessionID := r.URL.Query().Get("session_id")
	remoteDir := r.URL.Query().Get("path")
	relativePath := r.URL.Query().Get("relative_path")

	if err := r.ParseMultipartForm(64 << 20); err != nil {
		writeSSHJSONError(w, 400, err.Error())
		return
	}

	file, header, err := r.FormFile("file")
	if err != nil {
		writeSSHJSONError(w, 400, "缺少上传文件")
		return
	}
	defer file.Close()

	filename := filepath.Base(header.Filename)
	if err := sshMgr.UploadFile(sessionID, remoteDir, filename, file, relativePath); err != nil {
		writeSSHJSONError(w, 500, err.Error())
		return
	}

	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	json.NewEncoder(w).Encode(map[string]interface{}{
		"success": true,
		"message": "上传成功: " + filename,
	})
}

func handleSSHChmod(w http.ResponseWriter, r *http.Request, sshMgr *terminal.Manager) {
	if r.Method != http.MethodPost {
		writeSSHJSONError(w, 405, "Method not allowed")
		return
	}
	sessionID := r.URL.Query().Get("session_id")
	remotePath := r.URL.Query().Get("path")
	mode := r.URL.Query().Get("mode")
	if mode == "" {
		writeSSHJSONError(w, 400, "mode 不能为空")
		return
	}
	if err := sshMgr.ChmodRemotePath(sessionID, remotePath, mode); err != nil {
		writeSSHJSONError(w, 400, err.Error())
		return
	}
	wd, _ := sshMgr.RefreshRemoteWD(sessionID)
	files, currentPath, listErr := sshMgr.ListDir(sessionID, wd)
	if listErr != nil {
		currentPath = wd
		files = []terminal.FileEntry{}
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	json.NewEncoder(w).Encode(map[string]interface{}{
		"success": true,
		"message": "权限已修改为 " + mode,
		"path":    currentPath,
		"files":   files,
	})
}

func handleSSHRename(w http.ResponseWriter, r *http.Request, sshMgr *terminal.Manager) {
	if r.Method != http.MethodPost {
		writeSSHJSONError(w, 405, "Method not allowed")
		return
	}
	sessionID := r.URL.Query().Get("session_id")
	remotePath := r.URL.Query().Get("path")
	newName := r.URL.Query().Get("name")
	if newName == "" {
		writeSSHJSONError(w, 400, "name 不能为空")
		return
	}
	oldPath := strings.TrimSpace(remotePath)
	dest, err := sshMgr.RenameRemotePath(sessionID, remotePath, newName)
	if err != nil {
		writeSSHJSONError(w, 400, err.Error())
		return
	}
	listDir := terminal.ResolveListDirAfterRename(oldPath, dest, r.URL.Query().Get("dir"))
	files, currentPath, listErr := sshMgr.ListDir(sessionID, listDir)
	if listErr != nil {
		parentDir := path.Dir(dest)
		if parentDir != "" && parentDir != listDir {
			files, currentPath, listErr = sshMgr.ListDir(sessionID, parentDir)
		}
	}
	resp := map[string]interface{}{
		"success": true,
		"message": "重命名成功",
		"dest":    dest,
		"path":    currentPath,
	}
	if listErr == nil {
		resp["files"] = files
	} else {
		resp["path"] = listDir
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	json.NewEncoder(w).Encode(resp)
}

func handleSSHCompress(w http.ResponseWriter, r *http.Request, sshMgr *terminal.Manager) {
	if r.Method != http.MethodPost {
		writeSSHJSONError(w, 405, "Method not allowed")
		return
	}
	sessionID := r.URL.Query().Get("session_id")
	remotePath := r.URL.Query().Get("path")
	format := r.URL.Query().Get("format")
	dest, err := sshMgr.CompressRemotePath(sessionID, remotePath, format)
	if err != nil {
		writeSSHJSONError(w, 400, err.Error())
		return
	}
	wd, _ := sshMgr.RefreshRemoteWD(sessionID)
	files, currentPath, listErr := sshMgr.ListDir(sessionID, wd)
	if listErr != nil {
		currentPath = wd
		files = []terminal.FileEntry{}
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	json.NewEncoder(w).Encode(map[string]interface{}{
		"success": true,
		"message": "压缩成功",
		"dest":    dest,
		"path":    currentPath,
		"files":   files,
	})
}

func handleSSHExtract(w http.ResponseWriter, r *http.Request, sshMgr *terminal.Manager) {
	if r.Method != http.MethodPost {
		writeSSHJSONError(w, 405, "Method not allowed")
		return
	}
	sessionID := r.URL.Query().Get("session_id")
	remotePath := r.URL.Query().Get("path")
	if err := sshMgr.ExtractRemoteArchive(sessionID, remotePath); err != nil {
		writeSSHJSONError(w, 400, err.Error())
		return
	}
	wd, _ := sshMgr.RefreshRemoteWD(sessionID)
	files, currentPath, listErr := sshMgr.ListDir(sessionID, wd)
	if listErr != nil {
		currentPath = wd
		files = []terminal.FileEntry{}
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	json.NewEncoder(w).Encode(map[string]interface{}{
		"success": true,
		"message": "解压成功",
		"path":    currentPath,
		"files":   files,
	})
}

func handleSSHDownload(w http.ResponseWriter, r *http.Request, sshMgr *terminal.Manager) {
	if r.Method != http.MethodGet {
		writeSSHJSONError(w, 405, "Method not allowed")
		return
	}
	sessionID := r.URL.Query().Get("session_id")
	remotePath := r.URL.Query().Get("path")
	if remotePath == "" {
		writeSSHJSONError(w, 400, "path 不能为空")
		return
	}

	localPath, err := sshMgr.DownloadToLocal(sessionID, remotePath)
	if err != nil {
		writeSSHJSONError(w, 400, err.Error())
		return
	}

	openFolder := r.URL.Query().Get("open_folder") != "0"
	var openErr string
	if openFolder {
		if err := dialog.OpenInFileManager(localPath); err != nil {
			openErr = err.Error()
			log.Printf("打开下载目录失败: %s (%v)", localPath, err)
		}
	}

	resp := map[string]interface{}{
		"success":    true,
		"message":    "下载成功",
		"local_path": localPath,
	}
	if openErr != "" {
		resp["open_error"] = openErr
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	json.NewEncoder(w).Encode(resp)
}

func handleSSHMonitor(w http.ResponseWriter, r *http.Request, sshMgr *terminal.Manager) {
	if r.Method != http.MethodGet {
		writeSSHJSONError(w, 405, "Method not allowed")
		return
	}
	sessionID := r.URL.Query().Get("session_id")
	stats, err := sshMgr.GetSystemStats(sessionID)
	if err != nil {
		writeSSHJSONError(w, 400, err.Error())
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	json.NewEncoder(w).Encode(map[string]interface{}{
		"success": true,
		"data":    stats,
	})
}
