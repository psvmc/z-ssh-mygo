package terminal

import (
	"encoding/json"
	"fmt"
	"strings"
)

type HostService struct {
	Name        string `json:"name"`
	Address     string `json:"address"`
	State       string `json:"state"`
	SubState    string `json:"sub_state,omitempty"`
	Description string `json:"description,omitempty"`
	Manager     string `json:"manager"`
}

type listUnitsEntry struct {
	Unit        string
	Load        string
	Active      string
	Sub         string
	Description string
}

func (m *Manager) ListHostServices(sessionID string) ([]HostService, error) {
	sess, err := m.getSession(sessionID)
	if err != nil {
		return nil, err
	}
	items, err := listSystemdServices(sess)
	if err != nil {
		return nil, err
	}
	if items == nil {
		items = []HostService{}
	}
	return items, nil
}

func (m *Manager) ControlHostService(sessionID, name, action string) error {
	sess, err := m.getSession(sessionID)
	if err != nil {
		return err
	}
	if !isValidServiceName(name) {
		return fmt.Errorf("无效的服务名")
	}
	return controlSystemdService(sess, name, action)
}

func listSystemdServices(sess *Session) ([]HostService, error) {
	out := runCommandOutput(sess, `systemctl list-units --type=service --all --output=json --no-pager 2>/dev/null`)
	entries := parseSystemctlListUnitsJSON(out)
	if len(entries) == 0 {
		out = runCommandOutput(sess, `systemctl list-units --type=service --all --no-legend --no-pager --plain --full 2>/dev/null`)
		entries = parseSystemctlListUnitsPlain(out)
	}
	if len(entries) == 0 {
		return nil, fmt.Errorf("systemctl 不可用或无服务数据")
	}

	paths := fetchSystemdFragmentPaths(sess, entries)
	var items []HostService
	for _, e := range entries {
		if strings.EqualFold(e.Load, "not-found") || e.Unit == "" {
			continue
		}
		fp := strings.TrimSpace(paths[e.Unit])
		if fp == "" {
			fp = "-"
		}
		if isSystemBuiltinService(e.Unit, fp) {
			continue
		}
		items = append(items, HostService{
			Name:        e.Unit,
			Address:     fp,
			State:       normalizeServiceState(e.Active, e.Sub),
			SubState:    e.Sub,
			Description: e.Description,
			Manager:     "systemd",
		})
	}
	return items, nil
}

func parseSystemctlListUnitsJSON(out string) []listUnitsEntry {
	out = strings.TrimSpace(out)
	if out == "" || !strings.HasPrefix(out, "[") {
		return nil
	}
	var raw []map[string]string
	if err := json.Unmarshal([]byte(out), &raw); err != nil {
		return nil
	}
	entries := make([]listUnitsEntry, 0, len(raw))
	for _, item := range raw {
		unit := strings.TrimSpace(item["unit"])
		if unit == "" {
			continue
		}
		entries = append(entries, listUnitsEntry{
			Unit:        unit,
			Load:        strings.TrimSpace(item["load"]),
			Active:      strings.TrimSpace(item["active"]),
			Sub:         strings.TrimSpace(item["sub"]),
			Description: strings.TrimSpace(item["description"]),
		})
	}
	return entries
}

func parseSystemctlListUnitsPlain(out string) []listUnitsEntry {
	if out == "" {
		return nil
	}
	var entries []listUnitsEntry
	for _, line := range strings.Split(out, "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) < 4 {
			continue
		}
		desc := strings.TrimSpace(strings.TrimPrefix(line, strings.Join(fields[:4], " ")))
		entries = append(entries, listUnitsEntry{
			Unit:        fields[0],
			Load:        fields[1],
			Active:      fields[2],
			Sub:         fields[3],
			Description: desc,
		})
	}
	return entries
}

func fetchSystemdFragmentPaths(sess *Session, entries []listUnitsEntry) map[string]string {
	result := make(map[string]string, len(entries))
	const batchSize = 80
	names := make([]string, 0, len(entries))
	for _, e := range entries {
		if e.Unit != "" {
			names = append(names, e.Unit)
		}
	}
	for i := 0; i < len(names); i += batchSize {
		end := i + batchSize
		if end > len(names) {
			end = len(names)
		}
		batch := names[i:end]
		cmd := "systemctl show -p Id -p FragmentPath --no-pager " + strings.Join(batch, " ")
		out := runCommandOutput(sess, cmd)
		for unit, path := range parseSystemctlFragmentPaths(out) {
			result[unit] = path
		}
	}
	return result
}

func parseSystemctlFragmentPaths(out string) map[string]string {
	result := map[string]string{}
	var unit, path string
	flush := func() {
		if unit != "" {
			result[unit] = path
		}
		unit, path = "", ""
	}
	for _, line := range strings.Split(out, "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			flush()
			continue
		}
		key, val, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		switch key {
		case "Id":
			flush()
			unit = strings.TrimSpace(val)
		case "FragmentPath":
			path = strings.TrimSpace(val)
		}
	}
	flush()
	return result
}

// isSystemBuiltinService 过滤 systemd 内置/底层系统服务，保留用户安装的 application 服务。
func isSystemBuiltinService(unit, fragmentPath string) bool {
	if isUserManagedServicePath(fragmentPath) {
		return false
	}
	return matchesSystemBuiltinName(unit)
}

func isUserManagedServicePath(fragmentPath string) bool {
	fragmentPath = strings.TrimSpace(fragmentPath)
	if fragmentPath == "" || fragmentPath == "-" {
		return false
	}
	return strings.HasPrefix(fragmentPath, "/etc/systemd/system/") ||
		strings.HasPrefix(fragmentPath, "/run/systemd/system/") ||
		strings.HasPrefix(fragmentPath, "/usr/local/lib/systemd/system/")
}

func matchesSystemBuiltinName(unit string) bool {
	name := strings.TrimSuffix(strings.ToLower(strings.TrimSpace(unit)), ".service")
	if name == "" {
		return true
	}
	prefixes := []string{
		"systemd-", "sys-", "dev-", "proc-", "tmp-", "kmod-", "modprobe@",
		"initrd-", "dracut-", "system-update-", "systemd-pstore",
		"getty@", "serial-getty@", "container-getty@", "user@",
		"dbus-org.", "polkit-", "rpm-", "dnf-", "packagekit",
	}
	for _, p := range prefixes {
		if strings.HasPrefix(name, p) {
			return true
		}
	}
	exact := []string{
		"dbus", "console-getty", "debug-shell", "emergency", "rescue",
		"reboot", "halt", "poweroff", "kexec", "quotaon", "quotaoff",
		"network-online", "systemd-remount-fs", "systemd-fsck-root",
	}
	for _, n := range exact {
		if name == n {
			return true
		}
	}
	return false
}

func normalizeServiceState(active, sub string) string {
	active = strings.ToLower(strings.TrimSpace(active))
	sub = strings.ToLower(strings.TrimSpace(sub))
	if sub == "running" || active == "active" {
		return "running"
	}
	if active == "failed" || sub == "failed" {
		return "failed"
	}
	if active == "inactive" || sub == "dead" || active == "dead" {
		return "stopped"
	}
	if active != "" {
		return active
	}
	if sub != "" {
		return sub
	}
	return "unknown"
}

func controlSystemdService(sess *Session, name, action string) error {
	if !strings.HasSuffix(name, ".service") {
		name += ".service"
	}
	if !isValidServiceName(strings.TrimSuffix(name, ".service")) {
		return fmt.Errorf("无效的服务名")
	}
	cmd := fmt.Sprintf("systemctl %s -- %s", action, shellQuote(name))
	_, err := runCommandCombined(sess, cmd)
	return err
}

func isValidServiceName(name string) bool {
	name = strings.TrimSuffix(name, ".service")
	if name == "" || len(name) > 128 {
		return false
	}
	for _, c := range name {
		switch {
		case c >= 'a' && c <= 'z', c >= 'A' && c <= 'Z', c >= '0' && c <= '9', c == '-', c == '_', c == '.':
		default:
			return false
		}
	}
	return true
}

func IsValidServiceAction(action string) bool {
	switch action {
	case "start", "stop", "restart":
		return true
	default:
		return false
	}
}
