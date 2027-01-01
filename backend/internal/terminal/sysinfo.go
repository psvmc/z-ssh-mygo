package terminal

import (
	"strconv"
	"strings"
)

// SystemInfo 服务器基础信息
type SystemInfo struct {
	Hostname     string `json:"hostname"`
	OS           string `json:"os"`
	Kernel       string `json:"kernel"`
	Architecture string `json:"architecture"`
	Uptime       string `json:"uptime"`
	LoadAverage  string `json:"load_average"`
	Timezone     string `json:"timezone"`
	CPUCount     int    `json:"cpu_count"`
}

func (m *Manager) GetSystemInfo(sessionID string) (*SystemInfo, error) {
	sess, err := m.getSession(sessionID)
	if err != nil {
		return nil, err
	}
	return getSystemInfo(sess), nil
}

func getSystemInfo(sess *Session) *SystemInfo {
	info := &SystemInfo{
		Hostname: strings.TrimSpace(runCommandOutput(sess, `hostname 2>/dev/null`)),
	}

	uname := strings.Fields(runCommandOutput(sess, `uname -srm 2>/dev/null`))
	if len(uname) >= 1 {
		info.Kernel = strings.Join(uname, " ")
	}
	if len(uname) >= 2 {
		info.Architecture = uname[len(uname)-1]
	}

	osRelease := runCommandOutput(sess, `(
		. /etc/os-release 2>/dev/null
		[ -n "$PRETTY_NAME" ] && echo "$PRETTY_NAME" && exit 0
		[ -n "$NAME" ] && echo "$NAME ${VERSION_ID:-}" && exit 0
		cat /etc/redhat-release 2>/dev/null
	) | head -1`)
	info.OS = strings.TrimSpace(osRelease)

	uptimeOut := runCommandOutput(sess, `uptime -p 2>/dev/null || uptime 2>/dev/null`)
	info.Uptime = strings.TrimSpace(uptimeOut)

	loadOut := runCommandOutput(sess, `awk '{print $1" "$2" "$3}' /proc/loadavg 2>/dev/null`)
	info.LoadAverage = strings.TrimSpace(loadOut)

	tzOut := runCommandOutput(sess, `timedatectl show -p Timezone --value 2>/dev/null || date +%Z 2>/dev/null`)
	info.Timezone = strings.TrimSpace(tzOut)

	cpuOut := runCommandOutput(sess, `nproc 2>/dev/null || getconf _NPROCESSORS_ONLN 2>/dev/null || echo 1`)
	if n, err := strconv.Atoi(strings.TrimSpace(cpuOut)); err == nil && n > 0 {
		info.CPUCount = n
	} else {
		info.CPUCount = 1
	}

	if info.Hostname == "" {
		info.Hostname = "—"
	}
	if info.OS == "" {
		info.OS = "未知"
	}
	if info.Kernel == "" {
		info.Kernel = "—"
	}
	return info
}
