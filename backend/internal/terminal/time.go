package terminal

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// TimeInfoResult 系统时间/时区/NTP 状态
type TimeInfoResult struct {
	LocalTime              string   `json:"local_time"`
	UTCTime                string   `json:"utc_time"`
	Timezone               string   `json:"timezone"`
	RTCInLocalTZ           string   `json:"rtc_in_local_tz"`
	NTPEnabled             string   `json:"ntp_enabled"`
	NTPSynced              string   `json:"ntp_synced"`
	NTPService             string   `json:"ntp_service"`
	NTPServiceInstalled    bool     `json:"ntp_service_installed"`
	NTPServers             string   `json:"ntp_servers"`
	LastOffset             string   `json:"last_offset"`
	LocalVsServerOffsetSec int64    `json:"local_vs_server_offset_sec"`
	Timezones              []string `json:"timezones"`
	RawTimedatectl         string   `json:"raw_timedatectl"`
	RawTracking            string   `json:"raw_tracking"`
	CanSudo                bool     `json:"can_sudo"`
}

var validTimezoneName = regexp.MustCompile(`^[A-Za-z0-9_+.-]+(/[A-Za-z0-9_+.-]+)*$`)

// GetTimeInfo 读取远程系统时间、时区、NTP 状态与时钟偏差
func (m *Manager) GetTimeInfo(sessionID string) (*TimeInfoResult, error) {
	sess, err := m.getSession(sessionID)
	if err != nil {
		return nil, err
	}
	return readTimeInfo(sess), nil
}

func readTimeInfo(sess *Session) *TimeInfoResult {
	result := &TimeInfoResult{
		Timezones:    []string{},
		NTPEnabled:   "unknown",
		NTPSynced:    "unknown",
		RTCInLocalTZ: "unknown",
		NTPService:   "unknown",
	}

	result.LocalTime = runCommandOutput(sess, `date '+%Y-%m-%d %H:%M:%S %Z'`)
	result.UTCTime = runCommandOutput(sess, `date -u '+%Y-%m-%d %H:%M:%S UTC'`)

	before := time.Now().Unix()
	remoteEpoch := parseInt64(runCommandOutput(sess, "date -u +%s"))
	after := time.Now().Unix()
	if remoteEpoch > 0 {
		result.LocalVsServerOffsetSec = remoteEpoch - (before+after)/2
	}

	showOut := runCommandOutput(sess, "timedatectl show --no-pager 2>/dev/null")
	statusOut := runCommandOutput(sess, "timedatectl status --no-pager 2>/dev/null")
	if showOut != "" {
		result.RawTimedatectl = showOut
		parseTimedatectlShow(showOut, result)
	} else {
		result.RawTimedatectl = statusOut
		parseTimedatectlStatus(statusOut, result)
	}

	listOut := runCommandOutput(sess, "timedatectl list-timezones 2>/dev/null")
	for _, line := range strings.Split(listOut, "\n") {
		tz := strings.TrimSpace(line)
		if tz != "" {
			result.Timezones = append(result.Timezones, tz)
		}
	}

	tracking, offset := readNTPTracking(sess)
	result.RawTracking = tracking
	result.LastOffset = offset
	service := detectNTPService(sess)
	result.NTPServiceInstalled = service != "none"
	if service == "none" {
		result.NTPService = "none"
	} else {
		result.NTPService = service
	}
	result.NTPServers = readNTPServers(sess)

	_, canSudoErr := sess.RunCommand("sudo -n true")
	result.CanSudo = canSudoErr == nil
	return result
}

func parseTimedatectlShow(out string, result *TimeInfoResult) {
	for _, line := range strings.Split(out, "\n") {
		parts := strings.SplitN(strings.TrimSpace(line), "=", 2)
		if len(parts) != 2 {
			continue
		}
		key, val := parts[0], parts[1]
		switch key {
		case "Timezone":
			result.Timezone = val
		case "NTP", "NTPEnabled":
			result.NTPEnabled = normalizeYesNo(val)
		case "NTPSynchronized":
			result.NTPSynced = normalizeYesNo(val)
		case "NTPService":
			result.NTPService = val
		case "RTCInLocalTZ", "LocalRTC":
			result.RTCInLocalTZ = normalizeYesNo(val)
		}
	}
}

func parseTimedatectlStatus(out string, result *TimeInfoResult) {
	for _, line := range strings.Split(out, "\n") {
		parts := strings.SplitN(line, ":", 2)
		if len(parts) != 2 {
			continue
		}
		key := strings.TrimSpace(parts[0])
		val := strings.TrimSpace(parts[1])
		switch key {
		case "Time zone":
			// timedatectl status 可能返回 "Asia/Shanghai (CST, +0800)"，仅保留时区标识
			if fields := strings.Fields(val); len(fields) > 0 {
				result.Timezone = fields[0]
			}
		case "NTP enabled":
			result.NTPEnabled = normalizeYesNo(val)
		case "NTP synchronized":
			result.NTPSynced = normalizeYesNo(val)
		case "NTP service":
			result.NTPService = val
		case "RTC in local TZ":
			result.RTCInLocalTZ = normalizeYesNo(val)
		}
	}
}

func normalizeYesNo(s string) string {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "yes", "active", "true", "1":
		return "yes"
	case "no", "inactive", "false", "0":
		return "no"
	default:
		return "unknown"
	}
}

func readNTPTracking(sess *Session) (string, string) {
	tracking := runCommandOutput(sess, "chronyc tracking 2>/dev/null")
	if tracking != "" {
		return tracking, parseChronyOffset(tracking)
	}
	status := runCommandOutput(sess, "timedatectl timesync-status --no-pager 2>/dev/null")
	if status != "" {
		return status, parseTimesyncOffset(status)
	}
	return runCommandOutput(sess, "ntpq -p 2>/dev/null"), ""
}

var chronyOffsetRe = regexp.MustCompile(`(?i)(?:Last offset|System time)\s*:\s*([+-]?[0-9.]+)\s*(seconds|secs|s|ms|milliseconds)?`)
var timesyncOffsetRe = regexp.MustCompile(`(?i)Offset:\s*([+-]?[0-9.]+)\s*([a-z]+)?`)

func parseChronyOffset(out string) string {
	if m := chronyOffsetRe.FindStringSubmatch(out); len(m) >= 2 {
		return strings.TrimSpace(m[1] + " " + m[2])
	}
	return ""
}

func parseTimesyncOffset(out string) string {
	if m := timesyncOffsetRe.FindStringSubmatch(out); len(m) >= 2 {
		return strings.TrimSpace(m[1] + " " + m[2])
	}
	return ""
}

func parseInt64(s string) int64 {
	v, _ := strconv.ParseInt(strings.TrimSpace(s), 10, 64)
	return v
}

// SetTimezone 修改远程系统时区
func (m *Manager) SetTimezone(sessionID, tz string) (string, error) {
	tz = strings.TrimSpace(tz)
	if i := strings.IndexAny(tz, " (\t"); i > 0 {
		tz = tz[:i]
	}
	if tz == "" || len(tz) > 64 || !validTimezoneName.MatchString(tz) {
		return "", fmt.Errorf("时区名称无效")
	}
	if _, err := m.RunElevatedCommand(sessionID, "timedatectl set-timezone "+shellQuote(tz)); err != nil {
		return "", fmt.Errorf("设置时区失败: %w", err)
	}
	return fmt.Sprintf("时区已设置为 %s", tz), nil
}

// SetNTPEnabled 开启/关闭远程 NTP 自动同步
func (m *Manager) SetNTPEnabled(sessionID string, enabled bool) (string, error) {
	val := "no"
	if enabled {
		val = "yes"
	}
	if _, err := m.RunElevatedCommand(sessionID, "timedatectl set-ntp "+val); err != nil {
		return "", fmt.Errorf("设置 NTP 失败: %w", err)
	}
	return fmt.Sprintf("NTP 已%s", map[bool]string{true: "开启", false: "关闭"}[enabled]), nil
}

// SyncTimeNow 立即触发远程时钟同步
func (m *Manager) SyncTimeNow(sessionID string) (string, error) {
	sess, err := m.getSession(sessionID)
	if err != nil {
		return "", err
	}
	var cmd, service string
	switch {
	case runCommandOutput(sess, "chronyc tracking 2>/dev/null") != "":
		cmd, service = "chronyc makestep", "chrony"
	case runCommandOutput(sess, "timedatectl timesync-status --no-pager 2>/dev/null") != "":
		cmd, service = "systemctl restart systemd-timesyncd", "systemd-timesyncd"
	case runCommandOutput(sess, "systemctl is-active ntpd 2>/dev/null") == "active":
		cmd, service = "systemctl restart ntpd", "ntpd"
	default:
		return "", fmt.Errorf("未检测到可用的 NTP 服务（chrony / systemd-timesyncd / ntpd），请先点击下方「一键部署自动 NTP 服务」")
	}
	if _, err := runElevated(sess, cmd); err != nil {
		return "", fmt.Errorf("触发时间同步失败: %w", err)
	}
	return fmt.Sprintf("已通过 %s 触发立即校时", service), nil
}

var validDateTimeRe = regexp.MustCompile(`^\d{4}-\d{2}-\d{2} \d{2}:\d{2}:\d{2}$`)

// SetDateTime 手动设置系统时间（需先关闭 NTP）
func (m *Manager) SetDateTime(sessionID, dateTime string) (string, error) {
	dateTime = strings.TrimSpace(dateTime)
	if !validDateTimeRe.MatchString(dateTime) {
		return "", fmt.Errorf("时间格式无效，应为 YYYY-MM-DD HH:MM:SS")
	}
	if _, err := time.Parse("2006-01-02 15:04:05", dateTime); err != nil {
		return "", fmt.Errorf("时间值无效: %w", err)
	}
	sess, err := m.getSession(sessionID)
	if err != nil {
		return "", err
	}
	if normalizeYesNo(runCommandOutput(sess, "timedatectl show -p NTP --value 2>/dev/null")) == "yes" {
		return "", fmt.Errorf("NTP 已开启，请先关闭 NTP 再手动设置时间")
	}
	if _, err := runElevated(sess, "timedatectl set-time "+shellQuote(dateTime)); err != nil {
		return "", fmt.Errorf("设置系统时间失败: %w", err)
	}
	return fmt.Sprintf("系统时间已设置为 %s", dateTime), nil
}
