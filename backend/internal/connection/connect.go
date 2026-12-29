package connection

import (
	"fmt"

	"z-ssh-mygo/backend/internal/connlog"
	"z-ssh-mygo/backend/internal/models"
	"z-ssh-mygo/backend/internal/server"
)

// ConnectRDP 连接 RDP 服务器（启动系统 RDP 客户端）
func ConnectRDP(id int64) (models.Server, error) {
	s, err := server.GetRDPByID(id)
	if err != nil {
		return s, err
	}
	addr := fmt.Sprintf("%s:%d", s.Host, s.Port)
	if err := LaunchRDP(s); err != nil {
		connlog.Add(s.ID, s.Name, addr, "rdp", "failed", err.Error())
		return s, err
	}
	connlog.Add(s.ID, s.Name, addr, "rdp", "success", "RDP客户端已启动")
	return s, nil
}

// ConnectSSH 连接 SSH 服务器（启动系统 SSH 客户端）
func ConnectSSH(id int64) (models.Server, error) {
	s, err := server.GetSSHByID(id)
	if err != nil {
		return s, err
	}
	if err := LaunchSSH(s); err != nil {
		return s, err
	}
	return s, nil
}

// ConnectByType 按协议类型连接（异步）
func ConnectByType(id int64, connType string) (models.Server, error) {
	if connType == "rdp" {
		return ConnectRDP(id)
	}
	return ConnectSSH(id)
}
