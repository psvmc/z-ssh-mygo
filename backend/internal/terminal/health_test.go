package terminal

import (
	"strings"
	"testing"
	"time"
)

func healthItem(t *testing.T, r *HealthCheckResult, title string) HealthCheckItem {
	t.Helper()
	for _, item := range r.Items {
		if item.Title == title {
			return item
		}
	}
	t.Fatalf("missing health item %q", title)
	return HealthCheckItem{}
}

func TestHealthProbeParsing(t *testing.T) {
	out := strings.Join([]string{
		"__FREE__",
		"              total        used        free      shared  buff/cache   available",
		"Mem:            2000        1500         200           0         300         450",
		"Swap:           1024         900         124",
		"__DF__",
		"Filesystem      Size  Used Avail Use% Mounted on",
		"/dev/vda1      10000  9500   500  95% /",
		"__FAILED__",
		"__SYSTEMD_OK__",
		"nginx.service loaded failed failed nginx web server",
		"__ZOMBIE__",
		"__PS_OK__",
		"4321 1234 Z bash",
		"__TIME__",
		"NTP=yes",
		"NTPSynchronized=yes",
		"Timezone=Asia/Shanghai",
		"__DATE__",
		"1700000000",
		"__FIREWALL__",
		"none",
	}, "\n")
	sections := parseHealthProbe(out)
	if sections["firewall"] != "none" || !strings.HasPrefix(sections["free"], "              total") {
		t.Fatalf("unexpected sections: %#v", sections)
	}
	mem := parseFreeOutput(sections["free"])
	if mem.TotalMB != 2000 || mem.SwapTotalMB != 1024 || mem.SwapPercent < 87 || mem.SwapPercent > 89 {
		t.Fatalf("unexpected memory parse: %+v", mem)
	}
	disks := parseDiskStats(sections["df"])
	if len(disks) != 1 || disks[0].MountedOn != "/" || disks[0].UsagePercent != 95 {
		t.Fatalf("unexpected disk parse: %+v", disks)
	}
	failed, ok := parseFailedServices(sections["failed"])
	if !ok || len(failed) != 1 || failed[0] != "nginx.service" {
		t.Fatalf("unexpected failed services: %v ok=%v", failed, ok)
	}
	if _, ok := parseFailedServices("__NO_SYSTEMD__"); ok {
		t.Fatal("non-systemd host should report ok=false")
	}
	if zombies, ok := parseZombies(sections["zombie"]); !ok || len(zombies) != 1 || zombies[0].pid != 4321 || zombies[0].ppid != 1234 || zombies[0].name != "bash" {
		t.Fatalf("unexpected zombies: %+v ok=%v", zombies, ok)
	}
	if _, ok := parseZombies("__NO_PS__"); ok {
		t.Fatal("missing ps should report ok=false")
	}
	ti := TimeInfoResult{NTPEnabled: "unknown", NTPSynced: "unknown"}
	parseTimedatectlShow(sections["time"], &ti)
	if ti.NTPEnabled != "yes" || ti.NTPSynced != "yes" || ti.Timezone != "Asia/Shanghai" {
		t.Fatalf("unexpected time parse: %+v", ti)
	}
}

func TestProcStatZombieParsing(t *testing.T) {
	for _, tc := range []struct {
		name   string
		line   string
		ppid   int64
		zombie bool
		ok     bool
	}{
		{"zombie", "4321 (bash) Z 1234 1 1 0 -1 0", 1234, true, true},
		{"zombie with space in comm", "100 (my app) Z 50 1 1 0 -1 0", 50, true, true},
		{"parentheses in comm", "101 (node (worker)) Z 50 1 1 0 -1 0", 50, true, true},
		{"running", "200 (nginx) S 1 1 1 0 -1 0", 1, false, true},
		{"malformed", "not a stat line", 0, false, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, ok := parseProcStatZombie(tc.line)
			if ok != tc.ok || (ok && (got.ppid != tc.ppid || got.zombie != tc.zombie)) {
				t.Fatalf("parseProcStatZombie(%q) = %+v, %v", tc.line, got, ok)
			}
		})
	}
	if _, ok := parseProcStatZombie(""); ok {
		t.Fatal("empty proc stat should fail")
	}
}

func TestResolveContainerName(t *testing.T) {
	id := "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"
	for _, unit := range []string{
		"docker-" + id + ".scope",
		"cri-containerd-" + id + ".scope",
		"libpod-" + id + ".scope",
		id,
	} {
		if got := containerIDFromUnit(unit); got != id {
			t.Fatalf("containerIDFromUnit(%q) = %q", unit, got)
		}
	}
	for _, unit := range []string{"", "nginx.service", "docker-short.scope", "docker-" + strings.Repeat("z", 64) + ".scope"} {
		if got := containerIDFromUnit(unit); got != "" {
			t.Fatalf("containerIDFromUnit(%q) should be empty, got %q", unit, got)
		}
	}
	containers := parseDockerContainers("0123456789ab\tjava-app\nffffffffffff\tmysql\nbad-line")
	if got := matchContainerName(id, containers); got != "java-app" {
		t.Fatalf("matchContainerName = %q", got)
	}
	if got := matchContainerName("", containers); got != "" {
		t.Fatalf("empty id matched %q", got)
	}
}

func TestParseZombiesFiltersNonZombieLines(t *testing.T) {
	out := "__PS_OK__\n4321 1234 Z bash\n999 1 S init\n4322 1234 Z worker thread\n# comment"
	list, ok := parseZombies(out)
	if !ok || len(list) != 2 {
		t.Fatalf("parseZombies = %+v, ok=%v", list, ok)
	}
	if list[0].pid != 4321 || list[0].ppid != 1234 || list[0].name != "bash" {
		t.Fatalf("unexpected first zombie: %+v", list[0])
	}
	if list[1].pid != 4322 || list[1].name != "worker thread" {
		t.Fatalf("unexpected second zombie: %+v", list[1])
	}
	if list, ok := parseZombies("__PS_OK__"); !ok || len(list) != 0 {
		t.Fatalf("no zombies should be ok: %+v, %v", list, ok)
	}
	if _, ok := parseZombies("__NO_PS__"); ok {
		t.Fatal("missing ps should not be ok")
	}
}

func TestEvaluateHealth(t *testing.T) {
	host := SystemInfo{Hostname: "srv", OS: "Ubuntu 24.04", Kernel: "6.8.0", Architecture: "x86_64",
		CPUCount: 4, LoadAverage: "8.50 4.00 2.00", Uptime: "5 days", Timezone: "Asia/Shanghai"}
	now := time.Date(2026, 1, 1, 12, 0, 0, 0, time.Local)
	res := evaluateHealth(host,
		CPUStats{UsagePercent: 95}, []ProcessStats{{Name: "java", CPUPercent: 80}}, true,
		MemoryOverview{TotalMB: 4000, UsedMB: 3600, UsagePercent: 90}, true,
		[]DiskStats{{MountedOn: "/", UsagePercent: 92, UsedMB: 90000, AvailMB: 8000}, {MountedOn: "/data", UsagePercent: 50}},
		[]string{"nginx.service"}, true, []zombieProc{{pid: 4321, ppid: 1234, name: "bash"}}, true,
		TimeInfoResult{NTPEnabled: "yes", NTPSynced: "yes", Timezone: "Asia/Shanghai"}, true, 0,
		"ufw:active", true, now)

	if res.OK != 2 || res.Warn != 3 || res.Danger != 3 {
		t.Fatalf("unexpected counts ok=%d warn=%d danger=%d items=%+v", res.OK, res.Warn, res.Danger, res.Items)
	}
	if res.CheckedAt != "2026-01-01 12:00:00" {
		t.Fatalf("unexpected checked_at %q", res.CheckedAt)
	}
	if got := healthItem(t, res, "CPU 使用率"); got.Status != "danger" || !strings.Contains(got.Detail, "java") || got.Advice == "" {
		t.Fatalf("unexpected cpu item: %+v", got)
	}
	if got := healthItem(t, res, "内存使用率"); got.Status != "warn" || got.Advice == "" {
		t.Fatalf("unexpected memory item: %+v", got)
	}
	if got := healthItem(t, res, "Swap 使用"); got.Status != "info" || got.Value != "未启用" {
		t.Fatalf("unexpected swap item: %+v", got)
	}
	if got := healthItem(t, res, "磁盘空间"); got.Status != "danger" || !strings.Contains(got.Value, "/") {
		t.Fatalf("unexpected disk item: %+v", got)
	}
	if got := healthItem(t, res, "系统负载"); got.Status != "danger" {
		t.Fatalf("unexpected load item: %+v", got)
	}
	if got := healthItem(t, res, "失败服务"); got.Status != "warn" || !strings.Contains(got.Detail, "nginx.service") {
		t.Fatalf("unexpected service item: %+v", got)
	}
	if got := healthItem(t, res, "僵尸进程"); got.Status != "warn" || !strings.Contains(got.Detail, "PID 4321") || !strings.Contains(got.Detail, "父 PID 1234") || !strings.Contains(got.Detail, "bash") {
		t.Fatalf("unexpected zombie item: %+v", got)
	}
	if len(res.Zombies) != 1 || res.Zombies[0].PID != 4321 || res.Zombies[0].PPID != 1234 || res.Zombies[0].Name != "bash" {
		t.Fatalf("unexpected zombie payload: %+v", res.Zombies)
	}
	if got := healthItem(t, res, "时间同步"); got.Status != "ok" {
		t.Fatalf("unexpected time item: %+v", got)
	}
	if got := healthItem(t, res, "防火墙状态"); got.Status != "ok" {
		t.Fatalf("unexpected firewall item: %+v", got)
	}

	healthyHost := host
	healthyHost.LoadAverage = "0.50 0.40 0.30"
	healthy := evaluateHealth(healthyHost,
		CPUStats{UsagePercent: 10}, nil, true,
		MemoryOverview{TotalMB: 4000, UsedMB: 1000, UsagePercent: 25, SwapTotalMB: 1024, SwapUsedMB: 10, SwapPercent: 1}, true,
		[]DiskStats{{MountedOn: "/", UsagePercent: 30, UsedMB: 1000, AvailMB: 9000}},
		nil, true, nil, true,
		TimeInfoResult{NTPEnabled: "no", NTPSynced: "no"}, true, 0,
		"firewalld:active", true, now)
	if healthy.Warn != 1 || healthy.Danger != 0 {
		t.Fatalf("expected only ntp warning, got ok=%d warn=%d danger=%d items=%+v", healthy.OK, healthy.Warn, healthy.Danger, healthy.Items)
	}
	if got := healthItem(t, healthy, "时间同步"); got.Status != "warn" || got.Advice == "" {
		t.Fatalf("unexpected ntp item: %+v", got)
	}
}

func TestEvaluateHealthUnknowns(t *testing.T) {
	res := evaluateHealth(SystemInfo{Hostname: "srv"}, CPUStats{}, nil, false,
		MemoryOverview{}, false, nil, nil, false, nil, false,
		TimeInfoResult{NTPEnabled: "unknown", NTPSynced: "unknown"}, false, 0,
		"", false, time.Now())
	if res.OK != 0 || res.Warn != 0 || res.Danger != 0 {
		t.Fatalf("unknown checks should not count as pass/fail: %+v", res)
	}
	for _, title := range []string{"CPU 使用率", "内存使用率", "磁盘空间", "失败服务", "僵尸进程", "时间同步", "防火墙状态"} {
		if got := healthItem(t, res, title); got.Status != "info" {
			t.Fatalf("%s should be info: %+v", title, got)
		}
	}
}
