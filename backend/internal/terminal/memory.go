package terminal

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

// MemoryOverview 内存与 Swap 概览（单位 MB）
type MemoryOverview struct {
	TotalMB      float64 `json:"total_mb"`
	UsedMB       float64 `json:"used_mb"`
	FreeMB       float64 `json:"free_mb"`
	SharedMB     float64 `json:"shared_mb"`
	BuffCacheMB  float64 `json:"buff_cache_mb"`
	AvailableMB  float64 `json:"available_mb"`
	SwapTotalMB  float64 `json:"swap_total_mb"`
	SwapUsedMB   float64 `json:"swap_used_mb"`
	SwapFreeMB   float64 `json:"swap_free_mb"`
	UsagePercent float64 `json:"usage_percent"`
	SwapPercent  float64 `json:"swap_percent"`
}

// SwapEntry Swap 分区/文件明细
type SwapEntry struct {
	Filename string  `json:"filename"`
	Type     string  `json:"type"`
	SizeMB   float64 `json:"size_mb"`
	UsedMB   float64 `json:"used_mb"`
	Priority int     `json:"priority"`
}

// OOMEvent OOM Killer 事件
type OOMEvent struct {
	Time    string `json:"time"`
	Process string `json:"process"`
	PID     int    `json:"pid"`
	Detail  string `json:"detail"`
}

// MemoryDiagnoseResult 内存/Swap/OOM 诊断结果
type MemoryDiagnoseResult struct {
	Overview   MemoryOverview `json:"overview"`
	Swaps      []SwapEntry    `json:"swaps"`
	OOMEvents  []OOMEvent     `json:"oom_events"`
	TopMemory  []ProcessStats `json:"top_memory"`
	Swappiness int            `json:"swappiness"`
	RawFree    string         `json:"raw_free"`
	RawSwapon  string         `json:"raw_swapon"`
	RawOOM     string         `json:"raw_oom"`
	CanSudo    bool           `json:"can_sudo"`
}

var (
	oomProcessRe = regexp.MustCompile(`Killed process\s+(\d+)\s+\(([^)]+)\)`)
	oomTimeRe    = regexp.MustCompile(`^\[?((?:[A-Z][a-z]{2}\s+[A-Z][a-z]{2}\s+\d+\s+\d{2}:\d{2}:\d{2}(?:\s+\d{4})?)|(?:\d{4}-\d{2}-\d{2}[T ]\d{2}:\d{2}:\d{2}))`)
)

// GetMemoryDiagnose 汇总内存、Swap、OOM 事件与内存占用 Top 进程
func (m *Manager) GetMemoryDiagnose(sessionID string) (*MemoryDiagnoseResult, error) {
	sess, err := m.getSession(sessionID)
	if err != nil {
		return nil, err
	}
	return diagnoseMemory(sess), nil
}

func diagnoseMemory(sess *Session) *MemoryDiagnoseResult {
	result := &MemoryDiagnoseResult{
		Swaps:      []SwapEntry{},
		OOMEvents:  []OOMEvent{},
		TopMemory:  []ProcessStats{},
		Swappiness: -1,
	}

	freeOut := runCommandOutput(sess, "free -m")
	result.RawFree = freeOut
	result.Overview = parseFreeOutput(freeOut)

	swaponOut := runCommandOutput(sess, "swapon -s 2>/dev/null || swapon --show=NAME,TYPE,SIZE,USED,PRIO 2>/dev/null")
	result.RawSwapon = swaponOut
	result.Swaps = parseSwaponOutput(swaponOut)

	oomOut := readOOMEventsBestEffort(sess)
	result.RawOOM = oomOut
	result.OOMEvents = parseOOMEvents(oomOut)

	result.TopMemory = getTopMemoryProcesses(sess, 10)
	if swappinessOut := runCommandOutput(sess, "sysctl -n vm.swappiness 2>/dev/null"); swappinessOut != "" {
		if v, err := strconv.Atoi(strings.TrimSpace(swappinessOut)); err == nil {
			result.Swappiness = v
		}
	}
	_, canSudoErr := sess.RunCommand("sudo -n true")
	result.CanSudo = canSudoErr == nil
	return result
}

func parseFreeOutput(out string) MemoryOverview {
	var ov MemoryOverview
	for _, line := range strings.Split(out, "\n") {
		fields := strings.Fields(line)
		if len(fields) < 3 {
			continue
		}
		switch strings.TrimSuffix(fields[0], ":") {
		case "Mem":
			ov.TotalMB = parseFloat(fields[1])
			ov.UsedMB = parseFloat(fields[2])
			ov.FreeMB = parseFloat(fields[3])
			if len(fields) > 4 {
				ov.SharedMB = parseFloat(fields[4])
			}
			if len(fields) > 5 {
				ov.BuffCacheMB = parseFloat(fields[5])
			}
			if len(fields) > 6 {
				ov.AvailableMB = parseFloat(fields[6])
			} else {
				ov.AvailableMB = ov.FreeMB + ov.BuffCacheMB
			}
			if ov.TotalMB > 0 {
				base := ov.TotalMB - ov.AvailableMB
				if base < 0 {
					base = ov.UsedMB
				}
				ov.UsagePercent = round2(base / ov.TotalMB * 100)
			}
		case "Swap":
			ov.SwapTotalMB = parseFloat(fields[1])
			ov.SwapUsedMB = parseFloat(fields[2])
			ov.SwapFreeMB = parseFloat(fields[3])
			if ov.SwapTotalMB > 0 {
				ov.SwapPercent = round2(ov.SwapUsedMB / ov.SwapTotalMB * 100)
			}
		}
	}
	return ov
}

func parseSwaponOutput(out string) []SwapEntry {
	var entries []SwapEntry
	for _, line := range strings.Split(out, "\n") {
		fields := strings.Fields(line)
		if len(fields) < 4 {
			continue
		}
		if strings.EqualFold(fields[0], "Filename") || strings.EqualFold(fields[0], "NAME") {
			continue
		}
		sizeKB := parseFloat(fields[2])
		usedKB := parseFloat(fields[3])
		prio := 0
		if len(fields) > 4 {
			prio, _ = strconv.Atoi(fields[4])
		}
		entries = append(entries, SwapEntry{
			Filename: fields[0],
			Type:     fields[1],
			SizeMB:   round2(sizeKB / 1024),
			UsedMB:   round2(usedKB / 1024),
			Priority: prio,
		})
	}
	return entries
}

const oomGrep = `grep -iE 'out of memory|oom-kill|killed process' | tail -n 50`

// readOOMEventsBestEffort 尽力读取 dmesg/journalctl，不触发交互式 sudo 密码提示
func readOOMEventsBestEffort(sess *Session) string {
	cmds := []string{
		fmt.Sprintf(`dmesg -T 2>/dev/null | %s`, oomGrep),
		fmt.Sprintf(`journalctl -k --no-pager -n 500 2>/dev/null | %s`, oomGrep),
	}
	for _, cmd := range cmds {
		if out := runCommandOutput(sess, cmd); out != "" {
			return out
		}
	}
	for _, cmd := range cmds {
		if sess.getSudoPassword() != "" {
			if out, err := runElevated(sess, cmd); err == nil && strings.TrimSpace(out) != "" {
				return strings.TrimSpace(out)
			}
		} else if out, err := sess.RunCommand("sudo -n -p '' sh -c " + shellQuote(cmd)); err == nil && strings.TrimSpace(out) != "" {
			return strings.TrimSpace(out)
		}
	}
	return ""
}

func parseOOMEvents(out string) []OOMEvent {
	var events []OOMEvent
	lines := strings.Split(out, "\n")
	// dmesg/journalctl 为时间正序，展示时最新的在前
	for i := len(lines) - 1; i >= 0; i-- {
		line := strings.TrimSpace(lines[i])
		if line == "" {
			continue
		}
		ev := OOMEvent{Detail: line}
		if loc := oomTimeRe.FindStringSubmatchIndex(line); loc != nil {
			ev.Time = strings.TrimSpace(line[loc[2]:loc[3]])
		}
		if m := oomProcessRe.FindStringSubmatch(line); len(m) == 3 {
			ev.PID, _ = strconv.Atoi(m[1])
			ev.Process = m[2]
		}
		events = append(events, ev)
	}
	return events
}

func parseFloat(s string) float64 {
	v, _ := strconv.ParseFloat(strings.TrimSpace(s), 64)
	return v
}

func round2(v float64) float64 {
	return float64(int(v*100+0.5)) / 100
}

// DropCaches 清理页缓存/目录项/inode 缓存（level: 1/2/3）
func (m *Manager) DropCaches(sessionID string, level int) (string, error) {
	if level < 1 || level > 3 {
		return "", fmt.Errorf("清理级别仅支持 1（页缓存）、2（目录项/inode）、3（全部）")
	}
	cmd := fmt.Sprintf("sync; echo %d > /proc/sys/vm/drop_caches", level)
	if _, err := m.RunElevatedCommand(sessionID, cmd); err != nil {
		return "", fmt.Errorf("清理缓存失败: %w", err)
	}
	return "内存缓存已清理", nil
}

// ControlSwap 开启/关闭所有 Swap，并可同时设置 vm.swappiness
func (m *Manager) ControlSwap(sessionID, action string, swappiness *int) (string, error) {
	var cmds []string
	switch action {
	case "swapoff":
		cmds = append(cmds, "swapoff -a")
	case "swapon":
		cmds = append(cmds, "swapon -a")
	case "", "swappiness":
	default:
		return "", fmt.Errorf("不支持的 Swap 操作: %s", action)
	}
	if swappiness != nil {
		if *swappiness < 0 || *swappiness > 200 {
			return "", fmt.Errorf("swappiness 取值范围为 0~200")
		}
		cmds = append(cmds, fmt.Sprintf("sysctl -w vm.swappiness=%d", *swappiness))
	}
	if len(cmds) == 0 {
		return "", fmt.Errorf("没有需要执行的操作")
	}
	for _, cmd := range cmds {
		if _, err := m.RunElevatedCommand(sessionID, cmd); err != nil {
			return "", fmt.Errorf("执行 %s 失败: %w", cmd, err)
		}
	}
	if action == "swapon" {
		if sess, err := m.getSession(sessionID); err == nil {
			active := strings.TrimSpace(runCommandOutput(sess, `awk 'NR>1 {print $1}' /proc/swaps 2>/dev/null`))
			if active == "" {
				return "", fmt.Errorf("已执行 swapon -a，但系统没有可启用的 Swap 分区或文件；请先创建 Swap 并写入 /etc/fstab 后重试")
			}
		}
	}
	return "Swap 设置已生效", nil
}
