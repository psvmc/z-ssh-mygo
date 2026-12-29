package terminal

import (
	"log"
	"time"

	"github.com/gorilla/websocket"
	"golang.org/x/crypto/ssh"
)

const (
	sshKeepaliveInterval = 30 * time.Second
	wsPingInterval       = 25 * time.Second
	wsPongWait           = 60 * time.Second
)

func startSSHKeepalive(client *ssh.Client, stop <-chan struct{}) {
	if client == nil {
		return
	}
	go func() {
		ticker := time.NewTicker(sshKeepaliveInterval)
		defer ticker.Stop()
		for {
			select {
			case <-stop:
				return
			case <-ticker.C:
				_, _, err := client.SendRequest("keepalive@openssh.com", true, nil)
				if err != nil {
					log.Printf("SSH keepalive 失败: %v", err)
					return
				}
			}
		}
	}()
}

func startWebSocketKeepalive(conn *websocket.Conn, stop <-chan struct{}) {
	if conn == nil {
		return
	}
	_ = conn.SetReadDeadline(time.Now().Add(wsPongWait))
	conn.SetPongHandler(func(string) error {
		return conn.SetReadDeadline(time.Now().Add(wsPongWait))
	})

	go func() {
		ticker := time.NewTicker(wsPingInterval)
		defer ticker.Stop()
		for {
			select {
			case <-stop:
				return
			case <-ticker.C:
				if err := conn.WriteControl(
					websocket.PingMessage,
					nil,
					time.Now().Add(10*time.Second),
				); err != nil {
					return
				}
			}
		}
	}()
}
