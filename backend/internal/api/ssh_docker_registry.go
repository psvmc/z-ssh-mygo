package api

import (
	"net/http"

	"z-ssh-mygo/backend/internal/terminal"
)

// RegisterSSHDockerMirrorRoutes 注册 Docker 镜像源查看/设置路由
func RegisterSSHDockerMirrorRoutes(mux *http.ServeMux, sshMgr *terminal.Manager) {
	mux.HandleFunc("/api/ssh/docker/mirrors", func(w http.ResponseWriter, r *http.Request) {
		handleSSHDockerMirrors(w, r, sshMgr)
	})
	mux.HandleFunc("/api/ssh/docker/mirrors/set", func(w http.ResponseWriter, r *http.Request) {
		handleSSHDockerMirrorsSet(w, r, sshMgr)
	})
	mux.HandleFunc("/api/ssh/docker/mirrors/test", func(w http.ResponseWriter, r *http.Request) {
		handleSSHDockerMirrorsTest(w, r, sshMgr)
	})
	mux.HandleFunc("/api/ssh/docker/mirrors/check", func(w http.ResponseWriter, r *http.Request) {
		handleSSHDockerMirrorsCheck(w, r, sshMgr)
	})
}

func handleSSHDockerMirrors(w http.ResponseWriter, r *http.Request, sshMgr *terminal.Manager) {
	if !requirePostMethod(w, r) {
		return
	}
	var req struct {
		SessionID string `json:"session_id"`
	}
	if !decodeSSHUserBody(w, r, &req) {
		return
	}
	info, err := sshMgr.GetDockerMirrorInfo(req.SessionID)
	if err != nil {
		writeSSHUserError(w, err)
		return
	}
	writeSSHUserSuccess(w, map[string]interface{}{
		"docker_installed":    info.DockerInstalled,
		"config_path":         info.ConfigPath,
		"config_exists":       info.ConfigExists,
		"config_readable":     info.ConfigReadable,
		"config_valid":        info.ConfigValid,
		"registry_mirrors":    info.RegistryMirrors,
		"effective_mirrors":   info.EffectiveMirrors,
		"insecure_registries": info.InsecureRegistries,
		"systemd_mirrors":     info.SystemdMirrors,
		"other_keys":          info.OtherKeys,
		"raw_config":          info.RawConfig,
		"can_sudo":            info.CanSudo,
	})
}

func handleSSHDockerMirrorsSet(w http.ResponseWriter, r *http.Request, sshMgr *terminal.Manager) {
	if !requirePostMethod(w, r) {
		return
	}
	var req struct {
		SessionID string   `json:"session_id"`
		Mirrors   []string `json:"mirrors"`
		Restart   bool     `json:"restart"`
	}
	if !decodeSSHUserBody(w, r, &req) {
		return
	}
	msg, report, err := sshMgr.SetDockerMirrors(req.SessionID, req.Mirrors, req.Restart)
	if err != nil {
		writeSSHUserError(w, err)
		return
	}
	resp := map[string]interface{}{"message": msg}
	if report != nil {
		resp["restart_report"] = report
	}
	writeSSHUserSuccess(w, resp)
}

func handleSSHDockerMirrorsTest(w http.ResponseWriter, r *http.Request, sshMgr *terminal.Manager) {
	if !requirePostMethod(w, r) {
		return
	}
	var req struct {
		SessionID string `json:"session_id"`
		Image     string `json:"image"`
	}
	if !decodeSSHUserBody(w, r, &req) {
		return
	}
	result, err := sshMgr.TestDockerPull(req.SessionID, req.Image)
	if err != nil {
		writeSSHUserError(w, err)
		return
	}
	writeSSHUserSuccess(w, map[string]interface{}{
		"result": result,
		"image":  req.Image,
	})
}

func handleSSHDockerMirrorsCheck(w http.ResponseWriter, r *http.Request, sshMgr *terminal.Manager) {
	if !requirePostMethod(w, r) {
		return
	}
	var req struct {
		SessionID string `json:"session_id"`
		Mirror    string `json:"mirror"`
		Image     string `json:"image"`
	}
	if !decodeSSHUserBody(w, r, &req) {
		return
	}
	result, err := sshMgr.TestDockerMirrorPull(req.SessionID, req.Mirror, req.Image)
	if err != nil {
		writeSSHUserError(w, err)
		return
	}
	writeSSHUserSuccess(w, map[string]interface{}{
		"result": result,
	})
}
