package api

import (
	"encoding/json"
	"net/http"

	"z-ssh-mygo/backend/internal/terminal"
)

// RegisterSSHUserRoutes 注册远程用户/用户组管理路由
func RegisterSSHUserRoutes(mux *http.ServeMux, sshMgr *terminal.Manager) {
	mux.HandleFunc("/api/ssh/users/list", func(w http.ResponseWriter, r *http.Request) {
		handleSSHUsersList(w, r, sshMgr)
	})
	mux.HandleFunc("/api/ssh/users/add", func(w http.ResponseWriter, r *http.Request) {
		handleSSHUsersAdd(w, r, sshMgr)
	})
	mux.HandleFunc("/api/ssh/users/delete", func(w http.ResponseWriter, r *http.Request) {
		handleSSHUsersDelete(w, r, sshMgr)
	})
	mux.HandleFunc("/api/ssh/users/update", func(w http.ResponseWriter, r *http.Request) {
		handleSSHUsersUpdate(w, r, sshMgr)
	})
	mux.HandleFunc("/api/ssh/users/group-add", func(w http.ResponseWriter, r *http.Request) {
		handleSSHUsersGroupAdd(w, r, sshMgr)
	})
	mux.HandleFunc("/api/ssh/users/group-delete", func(w http.ResponseWriter, r *http.Request) {
		handleSSHUsersGroupDelete(w, r, sshMgr)
	})
}

func writeSSHUserError(w http.ResponseWriter, err error) {
	code := http.StatusBadRequest
	if terminal.IsSudoPasswordRequired(err) {
		code = http.StatusForbidden
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(code)
	json.NewEncoder(w).Encode(map[string]interface{}{
		"success":                false,
		"error":                  err.Error(),
		"sudo_password_required": terminal.IsSudoPasswordRequired(err),
	})
}

func writeSSHUserSuccess(w http.ResponseWriter, data map[string]interface{}) {
	if data == nil {
		data = map[string]interface{}{}
	}
	data["success"] = true
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	json.NewEncoder(w).Encode(data)
}

func requirePostMethod(w http.ResponseWriter, r *http.Request) bool {
	if r.Method != http.MethodPost {
		writeJSONAPIError(w, http.StatusMethodNotAllowed, "Method not allowed")
		return false
	}
	return true
}

func decodeSSHUserBody(w http.ResponseWriter, r *http.Request, dst interface{}) bool {
	if err := json.NewDecoder(r.Body).Decode(dst); err != nil {
		writeJSONAPIError(w, http.StatusBadRequest, err.Error())
		return false
	}
	return true
}

func handleSSHUsersList(w http.ResponseWriter, r *http.Request, sshMgr *terminal.Manager) {
	if !requirePostMethod(w, r) {
		return
	}
	var req struct {
		SessionID string `json:"session_id"`
	}
	if !decodeSSHUserBody(w, r, &req) {
		return
	}
	result, err := sshMgr.GetSystemUsers(req.SessionID)
	if err != nil {
		writeSSHUserError(w, err)
		return
	}
	writeSSHUserSuccess(w, map[string]interface{}{
		"users":    result.Users,
		"groups":   result.Groups,
		"can_sudo": result.CanSudo,
	})
}

func handleSSHUsersAdd(w http.ResponseWriter, r *http.Request, sshMgr *terminal.Manager) {
	if !requirePostMethod(w, r) {
		return
	}
	var req struct {
		SessionID  string `json:"session_id"`
		Username   string `json:"username"`
		Password   string `json:"password"`
		Shell      string `json:"shell"`
		Home       string `json:"home"`
		CreateHome bool   `json:"create_home"`
		Groups     string `json:"groups"`
	}
	if !decodeSSHUserBody(w, r, &req) {
		return
	}
	msg, err := sshMgr.AddSystemUser(req.SessionID, terminal.AddSystemUserRequest{
		Username:   req.Username,
		Password:   req.Password,
		Shell:      req.Shell,
		Home:       req.Home,
		CreateHome: req.CreateHome,
		Groups:     req.Groups,
	})
	if err != nil {
		writeSSHUserError(w, err)
		return
	}
	writeSSHUserSuccess(w, map[string]interface{}{"message": msg})
}

func handleSSHUsersDelete(w http.ResponseWriter, r *http.Request, sshMgr *terminal.Manager) {
	if !requirePostMethod(w, r) {
		return
	}
	var req struct {
		SessionID  string `json:"session_id"`
		Username   string `json:"username"`
		RemoveHome bool   `json:"remove_home"`
	}
	if !decodeSSHUserBody(w, r, &req) {
		return
	}
	msg, err := sshMgr.DeleteSystemUser(req.SessionID, req.Username, req.RemoveHome)
	if err != nil {
		writeSSHUserError(w, err)
		return
	}
	writeSSHUserSuccess(w, map[string]interface{}{"message": msg})
}

func handleSSHUsersUpdate(w http.ResponseWriter, r *http.Request, sshMgr *terminal.Manager) {
	if !requirePostMethod(w, r) {
		return
	}
	var req struct {
		SessionID string `json:"session_id"`
		Username  string `json:"username"`
		Action    string `json:"action"`
		Value     string `json:"value"`
	}
	if !decodeSSHUserBody(w, r, &req) {
		return
	}
	msg, err := sshMgr.UpdateSystemUser(req.SessionID, terminal.UpdateSystemUserRequest{
		Username: req.Username,
		Action:   req.Action,
		Value:    req.Value,
	})
	if err != nil {
		writeSSHUserError(w, err)
		return
	}
	writeSSHUserSuccess(w, map[string]interface{}{"message": msg})
}

func handleSSHUsersGroupAdd(w http.ResponseWriter, r *http.Request, sshMgr *terminal.Manager) {
	if !requirePostMethod(w, r) {
		return
	}
	var req struct {
		SessionID string `json:"session_id"`
		Name      string `json:"name"`
	}
	if !decodeSSHUserBody(w, r, &req) {
		return
	}
	msg, err := sshMgr.AddSystemGroup(req.SessionID, req.Name)
	if err != nil {
		writeSSHUserError(w, err)
		return
	}
	writeSSHUserSuccess(w, map[string]interface{}{"message": msg})
}

func handleSSHUsersGroupDelete(w http.ResponseWriter, r *http.Request, sshMgr *terminal.Manager) {
	if !requirePostMethod(w, r) {
		return
	}
	var req struct {
		SessionID string `json:"session_id"`
		Name      string `json:"name"`
	}
	if !decodeSSHUserBody(w, r, &req) {
		return
	}
	msg, err := sshMgr.DeleteSystemGroup(req.SessionID, req.Name)
	if err != nil {
		writeSSHUserError(w, err)
		return
	}
	writeSSHUserSuccess(w, map[string]interface{}{"message": msg})
}
