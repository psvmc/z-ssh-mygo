package terminal

import (
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"
)

// HealthCheckItem 主机体检单项结果。
type HealthCheckItem struct {
	Group  string `json:"group"`
	Title  string `json:"title"`
	Status string `json:"status"` // ok / warn / danger / info
	Value  string `json:"value"`
	Detail string `json:"detail,omitempty"`
	Advice string `json:"advice,omitempty"`
}

// HealthZombie 僵尸进程及其父进程信息。
type HealthZombie struct {
	PID             int    `json:"pid"`
	PPID            int    `json:"ppid"`
	Name            string `json:"name"`
	ParentName      string `json:"parent_name,omitempty"`
	ParentArgs      string `json:"parent_args,omitempty"`
	ParentExe       string `json:"parent_exe,omitempty"`
	ParentUnit      string `json:"parent_unit,omitempty"`
	ParentContainer string `json:"parent_container,omitempty"`
}

// HealthSwap Swap 状态，供界面提供启用/禁用操作。
type HealthSwap struct {
	Enabled bool    `json:"enabled"`
	TotalMB float64 `json:"total_mb"`
	UsedMB  float64 `json:"used_mb"`
	Percent float64 `json:"percent"`
}

// HealthCheckResult 主机体检汇总结果。
type HealthCheckResult struct {
	Host      SystemInfo        `json:"host"`
	Items     []HealthCheckItem `json:"items"`
	Zombies   []HealthZombie    `json:"zombies,omitempty"`
	Swap      *HealthSwap       `json:"swap,omitempty"`
	OK        int               `json:"ok"`
	Warn      int               `json:"warn"`
	Danger    int               `json:"danger"`
	CheckedAt string            `json:"checked_at"`
}

const healthProbeCommand = `echo '__FREE__'
free -m 2>/dev/null
echo '__DF__'
df -m --output=source,size,used,avail,pcent,target -x tmpfs -x devtmpfs 2>/dev/null || df -m 2>/dev/null
echo '__FAILED__'
if command -v systemctl >/dev/null 2>&1; then echo __SYSTEMD_OK__; systemctl --failed --plain --no-legend --no-pager 2>/dev/null | head -20; else echo __NO_SYSTEMD__; fi
echo '__ZOMBIE__'
if [ -r /proc/self/stat ]; then
  echo __PS_OK__
  LC_ALL=C awk '{ line=$0; sub(/^[0-9]+ \(/, "", line); j=length(line); while (j>0 && substr(line,j,2)!=") ") j--; if (j<=0) next; name=substr(line,1,j-1); rest=substr(line,j+2); split(rest,f," "); if (f[1] ~ /^Z/) printf "%s %s %s %s\n", $1, f[2], f[1], name }' /proc/[0-9]*/stat 2>/dev/null
elif command -v ps >/dev/null 2>&1 && out=$(LC_ALL=C ps -eo pid=,ppid=,stat=,comm= 2>/dev/null); then
  echo __PS_OK__
  printf '%s\n' "$out"
else
  echo __NO_PS__
fi
echo '__TIME__'
timedatectl show -p NTP -p NTPSynchronized -p Timezone 2>/dev/null
echo '__DATE__'
date -u +%s 2>/dev/null
echo '__FIREWALL__'
if command -v ufw >/dev/null 2>&1 && ufw status 2>/dev/null | grep -q '^Status: active'; then echo 'ufw:active'
elif command -v firewall-cmd >/dev/null 2>&1 && systemctl is-active --quiet firewalld 2>/dev/null; then echo 'firewalld:active'
elif systemctl is-active --quiet nftables 2>/dev/null; then echo 'nftables:active'
elif command -v iptables >/dev/null 2>&1 && [ "$(iptables -S 2>/dev/null | wc -l)" -gt 1 ]; then echo "iptables:$(iptables -S 2>/dev/null | wc -l)"
else echo 'none'; fi`

var healthProbeMarkers = map[string]string{
	"__FREE__":     "free",
	"__DF__":       "df",
	"__FAILED__":   "failed",
	"__ZOMBIE__":   "zombie",
	"__TIME__":     "time",
	"__DATE__":     "date",
	"__FIREWALL__": "firewall",
}

// GetHealthCheck 汇总主机资源、服务、进程与系统配置状态。
func (m *Manager) GetHealthCheck(sessionID string) (*HealthCheckResult, error) {
	sess, err := m.getSession(sessionID)
	if err != nil {
		return nil, err
	}
	return collectHealthCheck(sess, time.Now()), nil
}

func collectHealthCheck(sess *Session, now time.Time) *HealthCheckResult {
	host := getSystemInfo(sess)
	cpu, topCPU, cpuErr := sampleCPU(sess)
	sections := parseHealthProbe(runCommandOutput(sess, healthProbeCommand))

	mem := parseFreeOutput(sections["free"])
	memOK := strings.TrimSpace(sections["free"]) != "" && mem.TotalMB > 0
	disks := parseDiskStats(sections["df"])
	failedServices, systemdOK := parseFailedServices(sections["failed"])
	zombies, zombiesOK := parseZombies(sections["zombie"])
	if zombiesOK {
		fillZombieParents(sess, zombies)
	}

	timeInfo := TimeInfoResult{NTPEnabled: "unknown", NTPSynced: "unknown"}
	parseTimedatectlShow(sections["time"], &timeInfo)
	timeOK := timeInfo.NTPEnabled != "unknown" || timeInfo.Timezone != ""
	remoteEpoch := parseInt64(strings.TrimSpace(sections["date"]))
	var clockOffset int64
	if remoteEpoch > 0 {
		clockOffset = remoteEpoch - now.Unix()
	}
	firewall := strings.TrimSpace(sections["firewall"])
	return evaluateHealth(*host, cpu, topCPU, cpuErr == nil, mem, memOK, disks,
		failedServices, systemdOK, zombies, zombiesOK,
		timeInfo, timeOK, clockOffset, firewall, firewall != "", now)
}

func parseHealthProbe(out string) map[string]string {
	sections := map[string]string{}
	current := ""
	var lines []string
	flush := func() {
		if current != "" {
			sections[current] = strings.TrimRight(strings.Join(lines, "\n"), "\n")
		}
	}
	for _, line := range strings.Split(out, "\n") {
		if key, ok := healthProbeMarkers[strings.TrimSpace(line)]; ok {
			flush()
			current = key
			lines = nil
			continue
		}
		if current != "" {
			lines = append(lines, line)
		}
	}
	flush()
	return sections
}

func parseFailedServices(out string) ([]string, bool) {
	var failed []string
	systemdOK := false
	for _, line := range strings.Split(out, "\n") {
		line = strings.TrimSpace(line)
		switch line {
		case "", "__SYSTEMD_OK__":
			if line == "__SYSTEMD_OK__" {
				systemdOK = true
			}
			continue
		case "__NO_SYSTEMD__":
			return nil, false
		}
		if !systemdOK {
			systemdOK = true
		}
		fields := strings.Fields(strings.TrimPrefix(line, "● "))
		if len(fields) > 0 {
			failed = append(failed, fields[0])
		}
	}
	return failed, systemdOK
}

type zombieProc struct {
	pid, ppid       int
	name            string
	parentName      string
	parentArgs      string
	parentExe       string
	parentUnit      string
	parentContainer string
}

// containerIDFromUnit 从 Docker/containerd 的 cgroup systemd 单元名中提取容器 ID。
func containerIDFromUnit(unit string) string {
	u := strings.TrimSpace(unit)
	if u == "" {
		return ""
	}
	for _, prefix := range []string{"docker-", "cri-containerd-", "containerd-", "libpod-"} {
		u = strings.TrimPrefix(u, prefix)
	}
	u = strings.TrimSuffix(u, ".scope")
	if len(u) < 12 || len(u) > 64 {
		return ""
	}
	for _, c := range u {
		if !((c >= '0' && c <= '9') || (c >= 'a' && c <= 'f')) {
			return ""
		}
	}
	return u
}

func parseDockerContainers(out string) map[string]string {
	containers := map[string]string{}
	for _, line := range strings.Split(out, "\n") {
		fields := strings.Fields(line)
		if len(fields) >= 2 {
			containers[fields[0]] = fields[1]
		}
	}
	return containers
}

func matchContainerName(id string, containers map[string]string) string {
	if id == "" {
		return ""
	}
	for cid, name := range containers {
		n := min(len(id), len(cid))
		if n >= 12 && id[:n] == cid[:n] {
			return name
		}
	}
	return ""
}

// resolveParentContainers 根据父进程 cgroup 中的容器 ID 反查 Docker 容器名。
func resolveParentContainers(sess *Session, zombies []zombieProc) {
	need := false
	for _, z := range zombies {
		if containerIDFromUnit(z.parentUnit) != "" {
			need = true
			break
		}
	}
	if !need {
		return
	}
	out := runCommandOutput(sess, `if command -v docker >/dev/null 2>&1; then docker ps -a --no-trunc --format '{{.ID}} {{.Names}}' 2>/dev/null; fi`)
	containers := parseDockerContainers(out)
	if len(containers) == 0 {
		return
	}
	for i := range zombies {
		if id := containerIDFromUnit(zombies[i].parentUnit); id != "" {
			zombies[i].parentContainer = matchContainerName(id, containers)
		}
	}
}

// parseParentOrigins 解析父进程来源：systemd unit/容器 cgroup 与可执行文件路径。
func parseParentOrigins(out string) map[int][2]string {
	origins := map[int][2]string{}
	for _, line := range strings.Split(out, "\n") {
		if !strings.HasPrefix(line, "ORIGIN\t") {
			continue
		}
		parts := strings.Split(line, "\t")
		if len(parts) < 4 {
			continue
		}
		pid, err := strconv.Atoi(parts[1])
		if err != nil {
			continue
		}
		unit, exe := parts[2], strings.TrimSpace(strings.Join(parts[3:], "\t"))
		if unit == "-" {
			unit = ""
		}
		if exe == "-" {
			exe = ""
		}
		origins[pid] = [2]string{unit, exe}
	}
	return origins
}

// fillZombieParents 批量查询僵尸进程父进程的名称、命令行、可执行路径与 cgroup 来源。
func fillZombieParents(sess *Session, zombies []zombieProc) {
	if len(zombies) == 0 {
		return
	}
	seen := map[int]bool{}
	var ids []string
	for _, z := range zombies {
		if z.ppid > 1 && !seen[z.ppid] {
			seen[z.ppid] = true
			ids = append(ids, strconv.Itoa(z.ppid))
		}
	}
	if len(ids) == 0 {
		return
	}
	joined := strings.Join(ids, ",")
	out := runCommandOutput(sess, "ps -o pid=,comm=,args= -p "+joined)
	type parentInfo struct{ name, args, unit, exe string }
	parents := map[int]parentInfo{}
	for _, line := range strings.Split(out, "\n") {
		fields := strings.Fields(strings.TrimSpace(line))
		if len(fields) < 2 {
			continue
		}
		pid, err := strconv.Atoi(fields[0])
		if err != nil {
			continue
		}
		parents[pid] = parentInfo{name: fields[1], args: strings.Join(fields[2:], " ")}
	}
	originCmd := "for p in " + strings.Join(ids, " ") + `; do u=$(head -1 /proc/$p/cgroup 2>/dev/null | cut -d: -f3- | sed 's#.*/##'); [ -n "$u" ] || u=-; e=$(readlink /proc/$p/exe 2>/dev/null); [ -n "$e" ] || e=-; printf 'ORIGIN\t%s\t%s\t%s\n' "$p" "$u" "$e"; done`
	origins := parseParentOrigins(runCommandOutput(sess, originCmd))
	for pid, info := range parents {
		if origin, ok := origins[pid]; ok {
			info.unit, info.exe = origin[0], origin[1]
			parents[pid] = info
		}
	}
	for i := range zombies {
		if p, ok := parents[zombies[i].ppid]; ok {
			zombies[i].parentName = p.name
			zombies[i].parentArgs = p.args
			zombies[i].parentExe = p.exe
			zombies[i].parentUnit = p.unit
		}
	}
	resolveParentContainers(sess, zombies)
}

// HandleZombieProcess 处理僵尸进程：notify 通知父进程回收（SIGCHLD），terminate 结束父进程（SIGTERM）。
func (m *Manager) HandleZombieProcess(sessionID string, zombiePID, parentPID int64, action string) (string, error) {
	if zombiePID <= 1 || parentPID <= 1 {
		return "", fmt.Errorf("无效的进程 ID 或父进程为系统 init")
	}
	sess, err := m.getSession(sessionID)
	if err != nil {
		return "", err
	}
	check, ok := readProcStatZombie(sess, zombiePID)
	if !ok || !check.zombie || check.ppid != parentPID {
		return "", fmt.Errorf("僵尸进程已不存在或父进程已变化，请重新检查")
	}
	var sig, msg string
	switch action {
	case "notify":
		sig, msg = "CHLD", fmt.Sprintf("已通知父进程 PID %d 回收僵尸进程", parentPID)
	case "terminate":
		sig, msg = "TERM", fmt.Sprintf("已结束父进程 PID %d", parentPID)
	default:
		return "", fmt.Errorf("不支持的处理动作")
	}
	out, err := runCommandCombined(sess, fmt.Sprintf(`kill -%s %d 2>&1`, sig, parentPID))
	if err != nil {
		if text := strings.TrimSpace(out); text != "" {
			return "", fmt.Errorf("%s", text)
		}
		return "", err
	}
	return msg, nil
}

// zombieState 解析 /proc/<pid>/stat 中的进程状态与父进程 ID。
type zombieState struct {
	ppid   int64
	zombie bool
}

func parseProcStatZombie(line string) (zombieState, bool) {
	line = strings.TrimSpace(line)
	idx := strings.LastIndex(line, ") ")
	if idx < 0 {
		return zombieState{}, false
	}
	fields := strings.Fields(line[idx+2:])
	if len(fields) < 2 {
		return zombieState{}, false
	}
	ppid, err := strconv.ParseInt(fields[1], 10, 64)
	if err != nil {
		return zombieState{}, false
	}
	return zombieState{ppid: ppid, zombie: strings.HasPrefix(fields[0], "Z")}, true
}

func readProcStatZombie(sess *Session, pid int64) (zombieState, bool) {
	if out := runCommandOutput(sess, fmt.Sprintf("cat /proc/%d/stat 2>/dev/null", pid)); out != "" {
		return parseProcStatZombie(out)
	}
	// 非 Linux 主机回退到 ps。
	out := runCommandOutput(sess, fmt.Sprintf(`LC_ALL=C ps -o stat=,ppid= -p %d 2>/dev/null`, pid))
	fields := strings.Fields(out)
	if len(fields) < 2 {
		return zombieState{}, false
	}
	ppid, err := strconv.ParseInt(fields[1], 10, 64)
	if err != nil {
		return zombieState{}, false
	}
	return zombieState{ppid: ppid, zombie: strings.HasPrefix(fields[0], "Z")}, true
}

func parseZombies(out string) ([]zombieProc, bool) {
	var list []zombieProc
	ok := false
	for _, line := range strings.Split(out, "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		switch line {
		case "__NO_PS__":
			return nil, false
		case "__PS_OK__":
			ok = true
			continue
		}
		fields := strings.Fields(line)
		if len(fields) < 4 {
			continue
		}
		pid, err1 := strconv.Atoi(fields[0])
		ppid, err2 := strconv.Atoi(fields[1])
		if err1 != nil || err2 != nil || !strings.HasPrefix(fields[2], "Z") {
			continue
		}
		ok = true
		list = append(list, zombieProc{pid: pid, ppid: ppid, name: strings.Join(fields[3:], " ")})
	}
	return list, ok
}

func healthMB(mb float64) string {
	switch {
	case mb >= 1024*1024:
		return fmt.Sprintf("%.1f TB", mb/(1024*1024))
	case mb >= 1024:
		return fmt.Sprintf("%.1f GB", mb/1024)
	default:
		return fmt.Sprintf("%.0f MB", mb)
	}
}

func evaluateHealth(host SystemInfo, cpu CPUStats, topCPU []ProcessStats, cpuOK bool,
	mem MemoryOverview, memOK bool, disks []DiskStats,
	failedServices []string, systemdOK bool, zombies []zombieProc, zombiesOK bool,
	timeInfo TimeInfoResult, timeOK bool, clockOffset int64, firewall string, firewallKnown bool,
	checkedAt time.Time) *HealthCheckResult {
	result := &HealthCheckResult{Host: host, Items: []HealthCheckItem{}, CheckedAt: checkedAt.Format("2006-01-02 15:04:05")}
	for _, z := range zombies {
		result.Zombies = append(result.Zombies, HealthZombie{
			PID: z.pid, PPID: z.ppid, Name: z.name, ParentName: z.parentName, ParentArgs: z.parentArgs,
			ParentExe: z.parentExe, ParentUnit: z.parentUnit, ParentContainer: z.parentContainer,
		})
	}
	add := func(item HealthCheckItem) {
		result.Items = append(result.Items, item)
		switch item.Status {
		case "ok":
			result.OK++
		case "warn":
			result.Warn++
		case "danger":
			result.Danger++
		}
	}

	const resourceGroup, serviceGroup, configGroup = "资源使用", "服务与进程", "系统配置"

	// CPU
	if !cpuOK {
		add(HealthCheckItem{Group: resourceGroup, Title: "CPU 使用率", Status: "info", Value: "无法读取", Detail: "CPU 采样失败，请确认远程系统可读取 /proc/stat"})
	} else {
		status, advice := "ok", ""
		switch {
		case cpu.UsagePercent >= 90:
			status, advice = "danger", "检查高占用进程，必要时结束异常进程或扩容 CPU"
		case cpu.UsagePercent >= 75:
			status, advice = "warn", "关注高占用进程，确认是否影响业务"
		}
		detail := fmt.Sprintf("共 %d 核", max(1, host.CPUCount))
		if len(topCPU) > 0 && topCPU[0].Name != "" && topCPU[0].CPUPercent >= 1 {
			detail += fmt.Sprintf(" · 最高：%s %.1f%%", topCPU[0].Name, topCPU[0].CPUPercent)
		}
		add(HealthCheckItem{Group: resourceGroup, Title: "CPU 使用率", Status: status, Value: fmt.Sprintf("%.1f%%", cpu.UsagePercent), Detail: detail, Advice: advice})
	}

	// 内存
	if !memOK {
		add(HealthCheckItem{Group: resourceGroup, Title: "内存使用率", Status: "info", Value: "无法读取", Detail: "未读取到内存统计"})
	} else {
		status, advice := "ok", ""
		switch {
		case mem.UsagePercent >= 95:
			status, advice = "danger", "内存接近耗尽，立即排查高占用进程或扩容内存"
		case mem.UsagePercent >= 85:
			status, advice = "warn", "内存占用偏高，检查常驻进程或考虑扩容"
		}
		add(HealthCheckItem{Group: resourceGroup, Title: "内存使用率", Status: status,
			Value:  fmt.Sprintf("%.1f%%", mem.UsagePercent),
			Detail: fmt.Sprintf("已用 %s / 总计 %s", healthMB(mem.UsedMB), healthMB(mem.TotalMB)), Advice: advice})
	}

	// Swap
	if !memOK {
		add(HealthCheckItem{Group: resourceGroup, Title: "Swap 使用", Status: "info", Value: "无法读取", Detail: "未读取到 Swap 统计"})
	} else {
		result.Swap = &HealthSwap{Enabled: mem.SwapTotalMB > 0, TotalMB: mem.SwapTotalMB, UsedMB: mem.SwapUsedMB, Percent: mem.SwapPercent}
		if mem.SwapTotalMB <= 0 {
			add(HealthCheckItem{Group: resourceGroup, Title: "Swap 使用", Status: "info", Value: "未启用", Detail: "系统未配置 Swap，内存充足时可忽略"})
		} else {
			status, advice := "ok", ""
			switch {
			case mem.SwapPercent >= 95:
				status, advice = "danger", "Swap 接近占满，检查内存压力或扩容 Swap"
			case mem.SwapPercent >= 80:
				status, advice = "warn", "Swap 使用偏高，检查内存占用情况"
			}
			add(HealthCheckItem{Group: resourceGroup, Title: "Swap 使用", Status: status,
				Value:  fmt.Sprintf("%.1f%%", mem.SwapPercent),
				Detail: fmt.Sprintf("已用 %s / 总计 %s", healthMB(mem.SwapUsedMB), healthMB(mem.SwapTotalMB)), Advice: advice})
		}
	}

	// 磁盘空间
	if len(disks) == 0 {
		add(HealthCheckItem{Group: resourceGroup, Title: "磁盘空间", Status: "info", Value: "无法读取", Detail: "未读取到挂载点使用率"})
	} else {
		worst := disks[0]
		for _, d := range disks[1:] {
			if d.UsagePercent > worst.UsagePercent {
				worst = d
			}
		}
		status, advice := "ok", ""
		switch {
		case worst.UsagePercent >= 90:
			status, advice = "danger", "磁盘空间即将耗尽，立即清理大文件或扩容磁盘"
		case worst.UsagePercent >= 80:
			status, advice = "warn", "磁盘使用率偏高，建议清理大文件或扩容磁盘"
		}
		add(HealthCheckItem{Group: resourceGroup, Title: "磁盘空间", Status: status,
			Value:  fmt.Sprintf("%s %.0f%%", worst.MountedOn, worst.UsagePercent),
			Detail: fmt.Sprintf("已用 %s / 可用 %s · 共 %d 个挂载点", healthMB(float64(worst.UsedMB)), healthMB(float64(worst.AvailMB)), len(disks)), Advice: advice})
	}

	// 系统负载
	loadFields := strings.Fields(host.LoadAverage)
	if len(loadFields) == 0 || host.CPUCount <= 0 {
		add(HealthCheckItem{Group: resourceGroup, Title: "系统负载", Status: "info", Value: "无法读取", Detail: host.LoadAverage})
	} else if load1, err := strconv.ParseFloat(loadFields[0], 64); err != nil {
		add(HealthCheckItem{Group: resourceGroup, Title: "系统负载", Status: "info", Value: "无法读取", Detail: host.LoadAverage})
	} else {
		ratio := load1 / float64(host.CPUCount)
		status, advice := "ok", ""
		switch {
		case ratio >= 2:
			status, advice = "danger", "负载明显高于 CPU 核心数，检查高 CPU 或阻塞进程"
		case ratio >= 1:
			status, advice = "warn", "负载接近核心数，留意资源占用"
		}
		add(HealthCheckItem{Group: resourceGroup, Title: "系统负载", Status: status,
			Value:  fmt.Sprintf("%.2f / %d 核", load1, host.CPUCount),
			Detail: "平均负载 " + host.LoadAverage, Advice: advice})
	}

	// 失败服务
	if !systemdOK {
		add(HealthCheckItem{Group: serviceGroup, Title: "失败服务", Status: "info", Value: "无法检测", Detail: "未检测到 systemd 或读取失败"})
	} else if len(failedServices) > 0 {
		status := "warn"
		if len(failedServices) >= 3 {
			status = "danger"
		}
		shown := failedServices
		more := ""
		if len(shown) > 5 {
			shown = shown[:5]
			more = fmt.Sprintf(" 等 %d 个", len(failedServices))
		}
		add(HealthCheckItem{Group: serviceGroup, Title: "失败服务", Status: status,
			Value:  fmt.Sprintf("%d 个", len(failedServices)),
			Detail: strings.Join(shown, "、") + more, Advice: "在服务管理中查看并重启失败的服务"})
	} else {
		add(HealthCheckItem{Group: serviceGroup, Title: "失败服务", Status: "ok", Value: "0 个", Detail: "所有已加载服务运行正常"})
	}

	// 僵尸进程
	if !zombiesOK {
		add(HealthCheckItem{Group: serviceGroup, Title: "僵尸进程", Status: "info", Value: "无法读取", Detail: "未读取到进程状态"})
	} else if len(zombies) > 0 {
		shown := zombies
		more := ""
		if len(shown) > 5 {
			shown = shown[:5]
			more = fmt.Sprintf(" 等 %d 个", len(zombies))
		}
		parts := make([]string, 0, len(shown))
		for _, z := range shown {
			parts = append(parts, fmt.Sprintf("PID %d（父 PID %d，%s）", z.pid, z.ppid, z.name))
		}
		add(HealthCheckItem{Group: serviceGroup, Title: "僵尸进程", Status: "warn",
			Value:  fmt.Sprintf("%d 个", len(zombies)),
			Detail: strings.Join(parts, "、") + more,
			Advice: "终止或重启对应的父进程可回收僵尸进程，也可在终端执行 ps -eo pid,ppid,stat,comm,args | awk '$3 ~ /^Z/'"})
	} else {
		add(HealthCheckItem{Group: serviceGroup, Title: "僵尸进程", Status: "ok", Value: "0 个"})
	}

	// 时间同步
	timeStatus, timeValue, timeAdvice := "info", "无法确认 NTP 状态", ""
	timeDetail := ""
	if timeOK {
		timeDetail = timeInfo.Timezone
		switch {
		case timeInfo.NTPEnabled == "yes" && timeInfo.NTPSynced == "yes":
			timeStatus, timeValue = "ok", "已同步 NTP"
		case timeInfo.NTPEnabled == "no":
			timeStatus, timeValue, timeAdvice = "warn", "未启用 NTP", "启用 NTP 以保持系统时间准确"
		case timeInfo.NTPEnabled == "yes":
			timeStatus, timeValue, timeAdvice = "warn", "NTP 尚未同步", "检查 NTP 服务与上游服务器"
		}
	} else {
		timeDetail = "timedatectl 不可用"
	}
	if timeOK && clockOffset != 0 {
		if math.Abs(float64(clockOffset)) >= 1 {
			timeDetail = strings.TrimSpace(timeDetail + fmt.Sprintf(" · 与本地时钟偏差 %d 秒", clockOffset))
		}
	}
	add(HealthCheckItem{Group: configGroup, Title: "时间同步", Status: timeStatus, Value: timeValue, Detail: timeDetail, Advice: timeAdvice})

	// 防火墙
	fwStatus, fwValue, fwDetail, fwAdvice := "info", "无法读取", "", ""
	if firewallKnown {
		switch {
		case firewall == "ufw:active":
			fwStatus, fwValue = "ok", "UFW 已启用"
		case firewall == "firewalld:active":
			fwStatus, fwValue = "ok", "firewalld 运行中"
		case firewall == "nftables:active":
			fwStatus, fwValue = "ok", "nftables 运行中"
		case strings.HasPrefix(firewall, "iptables:"):
			fwStatus, fwValue = "info", "已检测到 iptables 规则"
			fwDetail = "未检测到 UFW / firewalld / nftables"
			fwAdvice = "确认当前 iptables 规则或云安全组是否满足访问控制需要"
		case firewall == "none":
			fwStatus, fwValue, fwAdvice = "warn", "未检测到启用的防火墙", "确认主机防火墙或云安全组策略，按需启用 UFW 或 firewalld"
			fwDetail = "UFW、firewalld、nftables 均未启用"
		}
	}
	add(HealthCheckItem{Group: configGroup, Title: "防火墙状态", Status: fwStatus, Value: fwValue, Detail: fwDetail, Advice: fwAdvice})

	return result
}
