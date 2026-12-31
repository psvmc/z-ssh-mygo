package terminal

import (
	"errors"
	"sort"
	"strconv"
	"strings"
)

// 在远端同一个采样窗口读取整机与进程计数。只传回有 CPU 增量的进程。
// stat 的 comm 可能含空格和右括号，从最后一个 ") " 后开始取字段。
const cpuSampleCommand = `printf '%s\n' /proc/[0-9]*/stat | LC_ALL=C awk -v shell="$$" '
function snapshot(pass,    i,file,line,a,n,total,idle,cores,pid,used,name) {
    file="/proc/stat"
    if ((getline line < file) <= 0) exit 1
    split(line,a)
    for (i=2; i<=9; i++) total+=a[i]
    idle=a[5]+a[6]
    while ((getline line < file)>0 && line ~ /^cpu[0-9]/) cores++
    close(file)
    if (!pass) { base=total; rest=idle }
    else printf "cpu %.0f %.0f %d\n",total-base,idle-rest,cores
    for (i=1; i<=count; i++) {
        file=files[i]
        n=(getline line < file)
        close(file)
        if (n<=0) continue
        pid=line+0
        if (pid==self || pid==shell) continue
        name=line
        if (!sub(/^[0-9]+ \(.*\) /,"",line) || split(line,a)<20) continue
        used=a[12]+a[13]
        if (!pass) { start[pid]=a[20]; ticks[pid]=used; continue }
        if (pid in start && start[pid]==a[20] && used>ticks[pid]) {
            name=substr(name,1,length(name)-length(line)-2)
            sub(/^[0-9]+ \(/,"",name)
            printf "%d %.0f %s\n",pid,used-ticks[pid],name
        }
    }
}
{ files[++count]=$0 }
END {
    if ((getline line < "/proc/self/stat")<=0) exit 1
    self=line+0
    snapshot(0)
    if (system("sleep 1")!=0) exit 1
    snapshot(1)
}'`

func sampleCPU(sess *Session) (CPUStats, []ProcessStats, error) {
	cpu, rows, pids, err := parseCPUSample(runCommandOutput(sess, cpuSampleCommand))
	if err != nil || len(pids) == 0 {
		return cpu, rows, err
	}
	// 采样完成后才查询前十名的命令行，不让查询进程参与排名。
	ids := make([]string, len(pids))
	for i, pid := range pids {
		ids[i] = strconv.FormatInt(pid, 10)
	}
	out := runCommandOutput(sess, "ps -ww -o pid=,args= -p "+strings.Join(ids, ","))
	for _, line := range strings.Split(out, "\n") {
		id, command, ok := strings.Cut(strings.TrimSpace(line), " ")
		if !ok {
			continue
		}
		for i, pid := range ids {
			if pid == id {
				rows[i].Command = strings.TrimSpace(command)
				break
			}
		}
	}
	return cpu, attachProcessExePaths(sess, rows, pids), nil
}

func parseCPUSample(out string) (CPUStats, []ProcessStats, []int64, error) {
	header, body, _ := strings.Cut(out, "\n")
	fields := strings.Fields(header)
	invalid := errors.New("无法读取远程 CPU 采样数据")
	if len(fields) != 4 || fields[0] != "cpu" {
		return CPUStats{}, nil, nil, invalid
	}
	total, e1 := strconv.ParseInt(fields[1], 10, 64)
	idle, e2 := strconv.ParseInt(fields[2], 10, 64)
	cores, e3 := strconv.Atoi(fields[3])
	if e1 != nil || e2 != nil || e3 != nil || total <= 0 || cores <= 0 {
		return CPUStats{}, nil, nil, invalid
	}
	cpu := CPUStats{UsagePercent: 100 * float64(total-min(total, max(0, idle))) / float64(total)}
	type sample struct {
		pid, ticks int64
		name       string
	}
	var samples []sample
	for _, line := range strings.Split(body, "\n") {
		f := strings.SplitN(line, " ", 3)
		if len(f) != 3 {
			continue
		}
		pid, err := strconv.ParseInt(f[0], 10, 64)
		if err != nil || pid <= 0 {
			continue
		}
		ticks, err := strconv.ParseInt(f[1], 10, 64)
		if err == nil && ticks > 0 {
			samples = append(samples, sample{pid, ticks, f[2]})
		}
	}
	sort.SliceStable(samples, func(i, j int) bool { return samples[i].ticks > samples[j].ticks })
	n := min(topProcessLimit, len(samples))
	rows := make([]ProcessStats, n)
	pids := make([]int64, n)
	for i, p := range samples[:n] {
		// 进程按单核 100% 显示，多线程进程可以超过 100%。
		rows[i] = ProcessStats{Name: p.name, CPUPercent: 100 * float64(p.ticks) * float64(cores) / float64(total)}
		pids[i] = p.pid
	}
	return cpu, rows, pids, nil
}
