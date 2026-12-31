package terminal

import (
	"net"
	"strconv"
	"strings"
)

type SystemStats struct {
	CPU                CPUStats       `json:"cpu"`
	Memory             MemoryStats    `json:"memory"`
	Disks              []DiskStats    `json:"disks"`
	TopMemoryProcesses []ProcessStats `json:"top_memory_processes"`
	TopCPUProcesses    []ProcessStats `json:"top_cpu_processes"`
}

type CPUStats struct {
	UsagePercent float64 `json:"usage_percent"`
}

type MemoryStats struct {
	TotalMB      int64   `json:"total_mb"`
	UsedMB       int64   `json:"used_mb"`
	FreeMB       int64   `json:"free_mb"`
	UsagePercent float64 `json:"usage_percent"`
}

type DiskStats struct {
	Filesystem   string  `json:"filesystem"`
	SizeMB       int64   `json:"size_mb"`
	UsedMB       int64   `json:"used_mb"`
	AvailMB      int64   `json:"avail_mb"`
	UsagePercent float64 `json:"usage_percent"`
	MountedOn    string  `json:"mounted_on"`
}

type ProcessStats struct {
	Name          string  `json:"name"`
	Command       string  `json:"command,omitempty"`
	ExePath       string  `json:"exe_path,omitempty"`
	MemoryMB      float64 `json:"memory_mb,omitempty"`
	MemoryPercent float64 `json:"memory_percent,omitempty"`
	CPUPercent    float64 `json:"cpu_percent,omitempty"`
}

type IPAddressInfo struct {
	Interface string `json:"interface"`
	Family    string `json:"family"`
	IPType    string `json:"ip_type"`
	Address   string `json:"address"`
}

const topProcessLimit = 10

func (m *Manager) GetSystemStats(sessionID string) (*SystemStats, error) {
	sess, err := m.getSession(sessionID)
	if err != nil {
		return nil, err
	}

	stats := &SystemStats{}

	stats.CPU = getCPUStats(sess)
	stats.Memory = getMemoryStats(sess)
	stats.Disks = getDiskStats(sess)
	stats.TopMemoryProcesses = getTopMemoryProcesses(sess, topProcessLimit)
	stats.TopCPUProcesses = getTopCPUProcesses(sess, topProcessLimit)

	return stats, nil
}

func (m *Manager) GetIPAddresses(sessionID string) ([]IPAddressInfo, error) {
	sess, err := m.getSession(sessionID)
	if err != nil {
		return nil, err
	}
	out := runCommandOutput(sess, `ip -o addr show scope global 2>/dev/null || ip -o addr show 2>/dev/null`)
	items := parseIPAddrOutput(out)
	if len(items) > 0 {
		return items, nil
	}

	fallback := runCommandOutput(sess, `hostname -I 2>/dev/null`)
	items = parseHostnameIOutput(fallback)
	if items == nil {
		items = []IPAddressInfo{}
	}
	return items, nil
}

func runCommandOutput(sess *Session, cmd string) string {
	session, err := sess.Conn.NewSession()
	if err != nil {
		return ""
	}
	defer session.Close()
	out, err := session.Output(cmd)
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
}

func parseIPAddrOutput(out string) []IPAddressInfo {
	if out == "" {
		return nil
	}
	seen := map[string]bool{}
	var items []IPAddressInfo
	for _, line := range strings.Split(out, "\n") {
		fields := strings.Fields(strings.TrimSpace(line))
		if len(fields) < 4 {
			continue
		}
		family := fields[2]
		if family != "inet" && family != "inet6" {
			continue
		}
		iface := strings.TrimSuffix(strings.Split(fields[1], "@")[0], ":")
		if iface == "lo" {
			continue
		}
		address := strings.Split(fields[3], "/")[0]
		if address == "" {
			continue
		}
		key := iface + "|" + family + "|" + address
		if seen[key] {
			continue
		}
		seen[key] = true
		items = append(items, IPAddressInfo{
			Interface: iface,
			Family:    family,
			IPType:    classifyIPAddress(iface, family, address),
			Address:   address,
		})
	}
	if items == nil {
		return []IPAddressInfo{}
	}
	return items
}

func parseHostnameIOutput(out string) []IPAddressInfo {
	if out == "" {
		return nil
	}
	seen := map[string]bool{}
	var items []IPAddressInfo
	for _, address := range strings.Fields(out) {
		family := "inet"
		if strings.Contains(address, ":") {
			family = "inet6"
		}
		key := family + "|" + address
		if seen[key] {
			continue
		}
		seen[key] = true
		items = append(items, IPAddressInfo{
			Interface: "-",
			Family:    family,
			IPType:    classifyIPAddress("", family, address),
			Address:   address,
		})
	}
	if items == nil {
		return []IPAddressInfo{}
	}
	return items
}

func classifyIPAddress(iface, family, address string) string {
	name := strings.ToLower(strings.TrimSpace(iface))
	switch {
	case strings.HasPrefix(name, "docker"),
		strings.HasPrefix(name, "br-"),
		strings.HasPrefix(name, "veth"),
		strings.HasPrefix(name, "cni"),
		strings.HasPrefix(name, "flannel"):
		return "Docker"
	}

	ip := net.ParseIP(address)
	if ip == nil {
		return "未知"
	}
	if ip.IsLoopback() {
		return "本机"
	}
	if ip.IsLinkLocalUnicast() {
		return "链路本地"
	}
	if ip.IsPrivate() {
		return "内网"
	}
	if family == "inet6" && (strings.HasPrefix(strings.ToLower(address), "fc") || strings.HasPrefix(strings.ToLower(address), "fd")) {
		return "内网"
	}
	return "公网"
}

func getCPUStats(sess *Session) CPUStats {
	out := runCommandOutput(sess, `top -bn1 | grep "Cpu(s)" | awk '{print $2+$4}'`)
	if out == "" {
		out = runCommandOutput(sess, `grep 'cpu ' /proc/stat | awk '{usage=($2+$4)*100/($2+$4+$5)} END {printf "%.1f", usage}'`)
	}
	usage, _ := strconv.ParseFloat(out, 64)
	return CPUStats{UsagePercent: usage}
}

func getMemoryStats(sess *Session) MemoryStats {
	out := runCommandOutput(sess, `free -m | grep Mem`)
	fields := strings.Fields(out)
	if len(fields) < 3 {
		return MemoryStats{}
	}
	total, _ := strconv.ParseInt(fields[1], 10, 64)
	used, _ := strconv.ParseInt(fields[2], 10, 64)
	free := total - used
	var pct float64
	if total > 0 {
		pct = float64(used) * 100 / float64(total)
	}
	return MemoryStats{
		TotalMB:      total,
		UsedMB:       used,
		FreeMB:       free,
		UsagePercent: pct,
	}
}

func getDiskStats(sess *Session) []DiskStats {
	out := runCommandOutput(sess, `df -m --output=source,size,used,avail,pcent,target -x tmpfs -x devtmpfs 2>/dev/null || df -m`)
	lines := strings.Split(out, "\n")
	var disks []DiskStats
	for i, line := range lines {
		if i == 0 {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) < 6 {
			continue
		}
		if strings.Contains(fields[0], "overlay") || strings.Contains(fields[5], "overlay2") {
			continue
		}
		size, _ := strconv.ParseInt(fields[1], 10, 64)
		used, _ := strconv.ParseInt(fields[2], 10, 64)
		avail, _ := strconv.ParseInt(fields[3], 10, 64)
		pctStr := strings.TrimSuffix(fields[4], "%")
		pct, _ := strconv.ParseFloat(pctStr, 64)
		disks = append(disks, DiskStats{
			Filesystem:   fields[0],
			SizeMB:       size,
			UsedMB:       used,
			AvailMB:      avail,
			UsagePercent: pct,
			MountedOn:    strings.Join(fields[5:], " "),
		})
	}
	return disks
}

func getTopMemoryProcesses(sess *Session, limit int) []ProcessStats {
	out := runCommandOutput(sess, `ps -eo pid,rss,pmem,comm,args --sort=-rss --no-headers 2>/dev/null | head -`+strconv.Itoa(limit))
	processes, pids := parseMemoryProcesses(out)
	return attachProcessExePaths(sess, processes, pids)
}

func getTopCPUProcesses(sess *Session, limit int) []ProcessStats {
	out := runCommandOutput(sess, `ps -eo pid,pcpu,comm,args --sort=-%cpu --no-headers 2>/dev/null | head -`+strconv.Itoa(limit))
	processes, pids := parseCPUProcesses(out)
	return attachProcessExePaths(sess, processes, pids)
}

func attachProcessExePaths(sess *Session, processes []ProcessStats, pids []int64) []ProcessStats {
	if len(processes) == 0 {
		return processes
	}
	paths := resolveProcessExePaths(sess, pids)
	for i, pid := range pids {
		if i >= len(processes) {
			break
		}
		processes[i].ExePath = paths[pid]
	}
	return processes
}

func resolveProcessExePaths(sess *Session, pids []int64) map[int64]string {
	result := make(map[int64]string, len(pids))
	if len(pids) == 0 {
		return result
	}
	parts := make([]string, 0, len(pids))
	for _, pid := range pids {
		if pid <= 0 {
			continue
		}
		parts = append(parts, strconv.FormatInt(pid, 10))
	}
	if len(parts) == 0 {
		return result
	}
	cmd := `for pid in ` + strings.Join(parts, " ") + `; do echo -n "$pid:"; readlink -f /proc/$pid/exe 2>/dev/null || readlink /proc/$pid/exe 2>/dev/null || true; echo; done`
	out := runCommandOutput(sess, cmd)
	for _, line := range strings.Split(out, "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		colon := strings.IndexByte(line, ':')
		if colon <= 0 {
			continue
		}
		pid, err := strconv.ParseInt(line[:colon], 10, 64)
		if err != nil {
			continue
		}
		result[pid] = strings.TrimSpace(line[colon+1:])
	}
	return result
}

func parseMemoryProcesses(out string) ([]ProcessStats, []int64) {
	if out == "" {
		return []ProcessStats{}, nil
	}
	var processes []ProcessStats
	var pids []int64
	for _, line := range strings.Split(out, "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) < 4 {
			continue
		}
		pid, err := strconv.ParseInt(fields[0], 10, 64)
		if err != nil {
			continue
		}
		rss, err := strconv.ParseFloat(fields[1], 64)
		if err != nil {
			continue
		}
		pmem, err := strconv.ParseFloat(fields[2], 64)
		if err != nil {
			continue
		}
		name, command := splitProcessNameCommand(fields[3:])
		processes = append(processes, ProcessStats{
			Name:          name,
			Command:       command,
			MemoryMB:      rss / 1024,
			MemoryPercent: pmem,
		})
		pids = append(pids, pid)
	}
	if processes == nil {
		return []ProcessStats{}, nil
	}
	return processes, pids
}

func parseCPUProcesses(out string) ([]ProcessStats, []int64) {
	if out == "" {
		return []ProcessStats{}, nil
	}
	var processes []ProcessStats
	var pids []int64
	for _, line := range strings.Split(out, "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) < 3 {
			continue
		}
		pid, err := strconv.ParseInt(fields[0], 10, 64)
		if err != nil {
			continue
		}
		pcpu, err := strconv.ParseFloat(fields[1], 64)
		if err != nil {
			continue
		}
		name, command := splitProcessNameCommand(fields[2:])
		processes = append(processes, ProcessStats{
			Name:       name,
			Command:    command,
			CPUPercent: pcpu,
		})
		pids = append(pids, pid)
	}
	if processes == nil {
		return []ProcessStats{}, nil
	}
	return processes, pids
}

func splitProcessNameCommand(fields []string) (string, string) {
	if len(fields) == 0 {
		return "", ""
	}
	name := fields[0]
	command := strings.TrimSpace(strings.Join(fields[1:], " "))
	return name, command
}
