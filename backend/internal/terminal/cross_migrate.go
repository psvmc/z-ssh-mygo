package terminal

import (
	"fmt"
	"strings"

	"z-ssh-mygo/backend/internal/server"
)

const crossTrustCheckMarker = "ZLINK_TRUST_OK"

// TargetSessionInfo 目标服务器会话信息
type TargetSessionInfo struct {
	SessionID  string `json:"session_id"`
	HomePath   string `json:"home_path"`
	ServerName string `json:"server_name"`
	Ephemeral  bool   `json:"ephemeral"`
}

// getOrCreateSessionForServer 获取已有会话，或新建仅 SFTP 用的临时会话
func (m *Manager) getOrCreateSessionForServer(serverID int64) (string, bool, error) {
	if serverID <= 0 {
		return "", false, fmt.Errorf("无效的服务器 ID")
	}

	m.mu.RLock()
	for id, sess := range m.sessions {
		if sess != nil && sess.ServerID == serverID && sess.SFTP != nil {
			m.mu.RUnlock()
			return id, false, nil
		}
	}
	m.mu.RUnlock()

	sessionID := NewSessionID(serverID)
	if err := m.PrepareSession(sessionID, serverID); err != nil {
		return "", false, err
	}
	return sessionID, true, nil
}

// RemoveEphemeralSession 关闭无 WebSocket 的临时会话
func (m *Manager) RemoveEphemeralSession(sessionID string) {
	m.mu.RLock()
	sess, ok := m.sessions[sessionID]
	ephemeral := ok && sess != nil && sess.WebSocket == nil
	m.mu.RUnlock()
	if ephemeral {
		m.removeSession(sessionID)
	}
}

// PrepareTargetSession 为目标服务器准备 SFTP 会话（供跨服务器迁移浏览目录）
func (m *Manager) PrepareTargetSession(serverID int64) (TargetSessionInfo, error) {
	info := TargetSessionInfo{}
	sessionID, ephemeral, err := m.getOrCreateSessionForServer(serverID)
	if err != nil {
		return info, err
	}
	sess, err := m.getSession(sessionID)
	if err != nil {
		if ephemeral {
			m.removeSession(sessionID)
		}
		return info, err
	}
	home, _ := m.GetSessionHomePath(sessionID)
	info.SessionID = sessionID
	info.HomePath = home
	info.Ephemeral = ephemeral
	if sess != nil {
		info.ServerName = fmt.Sprintf("%s@%s", sess.ServerUser, sess.ServerHost)
	}
	return info, nil
}

// CheckCrossServerTrust 检测源会话所在服务器能否免密 SSH 登录目标服务器
func (m *Manager) CheckCrossServerTrust(sourceSessionID string, targetServerID int64) (bool, string, error) {
	srcSess, err := m.getSession(sourceSessionID)
	if err != nil {
		return false, "", err
	}
	if targetServerID <= 0 {
		return false, "", fmt.Errorf("请选择目标服务器")
	}
	if srcSess.ServerID == targetServerID {
		return false, "", fmt.Errorf("源服务器与目标服务器不能相同")
	}

	srv, err := server.GetSSHByID(targetServerID)
	if err != nil {
		return false, "", err
	}
	user := strings.TrimSpace(srv.Username)
	if user == "" {
		user = "root"
	}
	host := strings.TrimSpace(srv.Host)
	if host == "" {
		return false, "", fmt.Errorf("目标服务器地址无效")
	}
	port := srv.Port
	if port <= 0 {
		port = 22
	}

	portFlag := ""
	if port != 22 {
		portFlag = fmt.Sprintf("-p %d ", port)
	}
	remote := fmt.Sprintf("%s@%s", user, host)
	cmd := fmt.Sprintf(
		`ssh -o BatchMode=yes -o StrictHostKeyChecking=no -o ConnectTimeout=8 %s%s 'echo %s'`,
		portFlag,
		remote,
		crossTrustCheckMarker,
	)
	out, err := runCommandCombined(srcSess, cmd)
	if err != nil {
		detail := strings.TrimSpace(out)
		if detail == "" {
			detail = err.Error()
		}
		return false, detail, nil
	}
	return strings.Contains(out, crossTrustCheckMarker), out, nil
}
