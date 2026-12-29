package status

import (
	"fmt"
	"io"
	"net"
	"strconv"
	"strings"
	"sync"
	"time"

	"z-ssh-mygo/backend/internal/models"
	"z-ssh-mygo/backend/internal/server"
)

const (
	dialTimeout = 5 * time.Second
	readTimeout = 5 * time.Second
)

// RDP Connection Request + RDP Negotiation Request
var rdpConnectionRequest = []byte{
	0x03, 0x00, 0x00, 0x13,
	0x0e, 0xe0, 0x00, 0x00, 0x00, 0x00, 0x00,
	0x01, 0x00, 0x08, 0x00, 0x03, 0x00, 0x00, 0x00,
}

func normalizeHostPort(host string, port int, serverType string) (string, int) {
	host = strings.TrimSpace(host)
	if host == "" {
		return "", port
	}
	if strings.Contains(host, ":") {
		if h, p, err := net.SplitHostPort(host); err == nil {
			host = h
			if pi, convErr := strconv.Atoi(p); convErr == nil && pi > 0 {
				port = pi
			}
		}
	}
	if port <= 0 {
		if serverType == "rdp" {
			port = 3389
		} else {
			port = 22
		}
	}
	return host, port
}

func formatAddr(host string, port int) string {
	return net.JoinHostPort(host, strconv.Itoa(port))
}

func offlineStatus(s models.ServerStatusTarget, host string, port int, message string) models.ServerStatus {
	addr := formatAddr(host, port)
	return models.ServerStatus{
		ID: s.ID, GroupName: s.GroupName, Name: s.Name, Host: host, Port: port, Type: s.Type,
		Status: "offline", Message: fmt.Sprintf("%s（%s）", message, addr),
	}
}

func onlineStatus(s models.ServerStatusTarget, host string, port int, message string) models.ServerStatus {
	addr := formatAddr(host, port)
	return models.ServerStatus{
		ID: s.ID, GroupName: s.GroupName, Name: s.Name, Host: host, Port: port, Type: s.Type,
		Status: "online", Message: fmt.Sprintf("%s（%s）", message, addr),
	}
}

func useRDPProbe(serverType string, port int) bool {
	if serverType == "rdp" {
		return true
	}
	return serverType != "ssh" && port == 3389
}

func useSSHProbe(serverType string, port int) bool {
	if serverType == "rdp" {
		return false
	}
	if serverType == "ssh" {
		return true
	}
	return port == 22
}

func isRDPResponse(data []byte) bool {
	if len(data) < 6 {
		return false
	}
	if data[0] != 0x03 || data[1] != 0x00 {
		return false
	}
	switch data[5] {
	case 0xd0, 0x80:
		return true
	default:
		return false
	}
}

func verifyRDP(conn net.Conn) (bool, string) {
	defer conn.Close()

	deadline := time.Now().Add(readTimeout)
	if err := conn.SetDeadline(deadline); err != nil {
		return false, "设置超时失败"
	}

	if _, err := conn.Write(rdpConnectionRequest); err != nil {
		return false, "RDP 探测失败"
	}

	buf := make([]byte, 512)
	n, err := conn.Read(buf)
	if err != nil || n == 0 {
		if err == io.EOF {
			return false, "连接被对端关闭"
		}
		if ne, ok := err.(net.Error); ok && ne.Timeout() {
			return false, "未收到 RDP 响应"
		}
		return false, "RDP 探测失败"
	}

	if isRDPResponse(buf[:n]) {
		if buf[5] == 0xd0 {
			return true, "RDP 服务响应正常"
		}
		return true, "RDP 服务可达"
	}
	return false, "端口开放但非 RDP 服务"
}

func verifySSH(conn net.Conn) (bool, string) {
	defer conn.Close()

	if err := conn.SetReadDeadline(time.Now().Add(readTimeout)); err != nil {
		return false, "设置读取超时失败"
	}

	buf := make([]byte, 512)
	n, err := conn.Read(buf)
	if n > 0 {
		if strings.HasPrefix(string(buf[:n]), "SSH-") {
			return true, "SSH 服务响应正常"
		}
		return false, "端口开放但非 SSH 服务"
	}
	if err == nil {
		return false, "连接无响应"
	}
	if ne, ok := err.(net.Error); ok && ne.Timeout() {
		return false, "未收到 SSH 服务响应"
	}
	if err == io.EOF {
		return false, "连接被对端关闭"
	}
	return false, "连接异常"
}

func verifyGeneric(conn net.Conn) (bool, string) {
	defer conn.Close()

	if err := conn.SetReadDeadline(time.Now().Add(readTimeout)); err != nil {
		return false, "设置读取超时失败"
	}

	buf := make([]byte, 512)
	n, err := conn.Read(buf)
	if n > 0 {
		return true, "端口有服务响应"
	}
	if err == nil {
		return false, "连接无响应"
	}
	if ne, ok := err.(net.Error); ok && ne.Timeout() {
		if tcpConnStillOpen(conn) {
			return true, "端口可达"
		}
		return false, "连接已断开"
	}
	if err == io.EOF {
		return false, "连接被对端关闭"
	}
	return false, "连接异常"
}

func verifyConnection(conn net.Conn, serverType string, port int) (bool, string) {
	switch {
	case useRDPProbe(serverType, port):
		return verifyRDP(conn)
	case useSSHProbe(serverType, port):
		return verifySSH(conn)
	default:
		return verifyGeneric(conn)
	}
}

func tcpConnStillOpen(conn net.Conn) bool {
	if err := conn.SetReadDeadline(time.Now().Add(200 * time.Millisecond)); err != nil {
		return false
	}
	buf := make([]byte, 1)
	_, err := conn.Read(buf)
	if err == nil {
		return true
	}
	if ne, ok := err.(net.Error); ok && ne.Timeout() {
		return true
	}
	return false
}

func checkServer(s models.ServerStatusTarget) models.ServerStatus {
	host, port := normalizeHostPort(s.Host, s.Port, s.Type)
	if host == "" {
		return offlineStatus(s, s.Host, port, "主机地址为空")
	}

	addr := formatAddr(host, port)
	conn, err := net.DialTimeout("tcp", addr, dialTimeout)
	if err != nil {
		return offlineStatus(s, host, port, "无法连接")
	}

	ok, message := verifyConnection(conn, s.Type, port)
	if ok {
		return onlineStatus(s, host, port, message)
	}
	return offlineStatus(s, host, port, message)
}

// CheckOne 检测单台服务器可达性
func CheckOne(id int64) (*models.ServerStatus, error) {
	s, err := server.GetStatusTarget(id)
	if err != nil {
		return nil, err
	}
	st := checkServer(s)
	return &st, nil
}

// CheckAll 检测所有服务器（并发探测）
func CheckAll() ([]models.ServerStatus, error) {
	list, err := server.ListStatusTargets()
	if err != nil {
		return nil, err
	}
	if len(list) == 0 {
		return []models.ServerStatus{}, nil
	}

	statuses := make([]models.ServerStatus, len(list))
	var wg sync.WaitGroup
	for i, s := range list {
		wg.Add(1)
		go func(i int, s models.ServerStatusTarget) {
			defer wg.Done()
			statuses[i] = checkServer(s)
		}(i, s)
	}
	wg.Wait()
	return statuses, nil
}
