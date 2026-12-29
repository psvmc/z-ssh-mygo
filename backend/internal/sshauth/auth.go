package sshauth

import (
	"fmt"
	"strings"

	"golang.org/x/crypto/ssh"

	"z-ssh-mygo/backend/internal/models"
)

// AuthMethods 根据服务器配置构建 SSH 认证方式
func AuthMethods(srv models.Server) ([]ssh.AuthMethod, error) {
	if srv.AuthMethod == "key" {
		keyPEM := strings.TrimSpace(srv.PrivateKey)
		if keyPEM == "" {
			return nil, fmt.Errorf("未配置登录私钥")
		}
		signer, err := parsePrivateKey(keyPEM)
		if err != nil {
			return nil, fmt.Errorf("私钥格式无效: %v", err)
		}
		return []ssh.AuthMethod{ssh.PublicKeys(signer)}, nil
	}
	if strings.TrimSpace(srv.Password) == "" {
		return nil, fmt.Errorf("未配置登录密码")
	}
	return []ssh.AuthMethod{ssh.Password(srv.Password)}, nil
}

func parsePrivateKey(pem string) (ssh.Signer, error) {
	if signer, err := ssh.ParsePrivateKey([]byte(pem)); err == nil {
		return signer, nil
	}
	raw, err := ssh.ParseRawPrivateKey([]byte(pem))
	if err != nil {
		return nil, err
	}
	return ssh.NewSignerFromKey(raw)
}
