package terminal

import (
	"regexp"
	"sort"
	"strconv"
	"strings"
)

type PortInfo struct {
	Protocol  string `json:"protocol"`
	LocalAddr string `json:"local_addr"`
	Port      int    `json:"port"`
	State     string `json:"state"`
	Process   string `json:"process"`
	PID       int    `json:"pid"`
}

var ssUsersRe = regexp.MustCompile(`users:\(\("([^"]*)",pid=(\d+)`)

func (m *Manager) GetListeningPorts(sessionID string) ([]PortInfo, error) {
	sess, err := m.getSession(sessionID)
	if err != nil {
		return nil, err
	}

	out := runCommandOutput(sess, `ss -H -tunlp 2>/dev/null`)
	items := parseSSPortOutput(out)
	if len(items) > 0 {
		return items, nil
	}

	out = runCommandOutput(sess, `netstat -tunlp 2>/dev/null`)
	items = parseNetstatPortOutput(out)
	if items == nil {
		items = []PortInfo{}
	}
	return items, nil
}

func parseSSPortOutput(out string) []PortInfo {
	if out == "" {
		return nil
	}
	seen := map[string]bool{}
	var items []PortInfo
	for _, line := range strings.Split(out, "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) < 5 {
			continue
		}
		proto := strings.ToUpper(fields[0])
		if proto != "TCP" && proto != "UDP" {
			continue
		}
		state := fields[1]
		if !isPortQueryState(proto, state) {
			continue
		}
		localAddr, port := splitHostPort(fields[4])
		if port <= 0 {
			continue
		}
		process, pid := parseSSProcess(line)
		key := proto + "|" + localAddr + "|" + strconv.Itoa(port) + "|" + state + "|" + process + "|" + strconv.Itoa(pid)
		if seen[key] {
			continue
		}
		seen[key] = true
		items = append(items, PortInfo{
			Protocol:  proto,
			LocalAddr: localAddr,
			Port:      port,
			State:     state,
			Process:   process,
			PID:       pid,
		})
	}
	return sortPortInfos(items)
}

func parseNetstatPortOutput(out string) []PortInfo {
	if out == "" {
		return nil
	}
	seen := map[string]bool{}
	var items []PortInfo
	for _, line := range strings.Split(out, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "Active") || strings.HasPrefix(line, "Proto") {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) < 6 {
			continue
		}
		protoField := strings.ToLower(fields[0])
		var proto, state, localField string
		var processFields []string
		switch {
		case strings.HasPrefix(protoField, "tcp"):
			proto = "TCP"
			if len(fields) < 7 {
				continue
			}
			localField = fields[3]
			state = fields[5]
			processFields = fields[6:]
		case strings.HasPrefix(protoField, "udp"):
			proto = "UDP"
			if len(fields) < 6 {
				continue
			}
			localField = fields[3]
			state = "UNCONN"
			processFields = fields[5:]
		default:
			continue
		}
		if !isPortQueryState(proto, state) {
			continue
		}
		localAddr, port := splitHostPort(localField)
		if port <= 0 {
			continue
		}
		process, pid := parseNetstatProcess(processFields)
		key := proto + "|" + localAddr + "|" + strconv.Itoa(port) + "|" + state + "|" + process + "|" + strconv.Itoa(pid)
		if seen[key] {
			continue
		}
		seen[key] = true
		items = append(items, PortInfo{
			Protocol:  proto,
			LocalAddr: localAddr,
			Port:      port,
			State:     state,
			Process:   process,
			PID:       pid,
		})
	}
	return sortPortInfos(items)
}

func isPortQueryState(proto, state string) bool {
	state = strings.ToUpper(strings.TrimSpace(state))
	switch proto {
	case "TCP":
		return state == "LISTEN"
	case "UDP":
		return state == "UNCONN" || state == "" || state == "-"
	default:
		return false
	}
}

func splitHostPort(raw string) (string, int) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", 0
	}
	if strings.HasPrefix(raw, "[") {
		end := strings.LastIndex(raw, "]:")
		if end < 0 {
			return raw, 0
		}
		host := raw[1:end]
		portStr := raw[end+2:]
		port, _ := strconv.Atoi(portStr)
		return host, port
	}
	idx := strings.LastIndex(raw, ":")
	if idx < 0 {
		return raw, 0
	}
	host := raw[:idx]
	port, _ := strconv.Atoi(raw[idx+1:])
	if host == "" || host == "*" {
		host = "0.0.0.0"
	}
	return host, port
}

func parseSSProcess(line string) (string, int) {
	m := ssUsersRe.FindStringSubmatch(line)
	if len(m) < 3 {
		return "", 0
	}
	pid, _ := strconv.Atoi(m[2])
	return m[1], pid
}

func parseNetstatProcess(fields []string) (string, int) {
	if len(fields) == 0 {
		return "", 0
	}
	last := fields[len(fields)-1]
	if !strings.Contains(last, "/") {
		return "", 0
	}
	parts := strings.SplitN(last, "/", 2)
	pid, _ := strconv.Atoi(parts[0])
	return parts[1], pid
}

func sortPortInfos(items []PortInfo) []PortInfo {
	if len(items) == 0 {
		return nil
	}
	sort.Slice(items, func(i, j int) bool {
		if items[i].Port != items[j].Port {
			return items[i].Port < items[j].Port
		}
		if items[i].Protocol != items[j].Protocol {
			return items[i].Protocol < items[j].Protocol
		}
		if items[i].LocalAddr != items[j].LocalAddr {
			return items[i].LocalAddr < items[j].LocalAddr
		}
		return items[i].Process < items[j].Process
	})
	return items
}
