package terminal

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"
)

const (
	shellJobBeginMarker = "__SJ_BEGIN__"
	shellJobEndMarker   = "__SJ_END__"
	shellJobListCmd     = "echo '" + shellJobBeginMarker + "'; jobs -l; echo '" + shellJobEndMarker + "'\n"
	shellJobCaptureWait = 3 * time.Second

	shellJobKindForeground = "foreground"
	shellJobKindSuspended  = "suspended"
	shellJobKindBackground = "background"
)

var shellJobLineRe = regexp.MustCompile(`^\[(\d+)\]([+\-]?)\s+(\d+)\s+(\S+(?:\s+\([^)]+\))?)\s+(.+)$`)

// ShellJobInfo shell 作业信息
type ShellJobInfo struct {
	JobNum  int    `json:"job_num"`
	PID     int64  `json:"pid"`
	State   string `json:"state"`
	Command string `json:"command"`
	Marker  string `json:"marker"`
	Kind    string `json:"kind"` // foreground | suspended | background
}

// ShellJobListResult shell 作业列表
type ShellJobListResult struct {
	TerminalBusy  bool           `json:"terminal_busy"`
	AutoSuspended bool           `json:"auto_suspended"`
	Jobs          []ShellJobInfo `json:"jobs"`
}

const shellJobSuspendWait = 350 * time.Millisecond

// ListShellJobs 在交互式 shell 中查询 jobs 并分类。
// autoSuspend 为 true 且首次查询超时时，会先 Ctrl+Z 暂停前台任务再重试。
func (m *Manager) ListShellJobs(sessionID string, autoSuspend bool) (*ShellJobListResult, error) {
	sess, err := m.getSession(sessionID)
	if err != nil {
		return nil, err
	}
	if sess.inAltScreen() {
		return nil, fmt.Errorf("终端处于全屏模式，无法查询任务")
	}

	raw, err := sess.queryShellJobs()
	autoSuspended := false
	if err != nil && autoSuspend {
		if werr := sess.suspendShellJob(); werr != nil {
			return nil, fmt.Errorf("暂停前台任务失败: %v", werr)
		}
		time.Sleep(shellJobSuspendWait)
		raw, err = sess.queryShellJobs()
		if err == nil {
			autoSuspended = true
		}
	}

	terminalBusy := err != nil
	jobs := parseShellJobsOutput(raw)

	result := &ShellJobListResult{
		TerminalBusy:  terminalBusy,
		AutoSuspended: autoSuspended,
		Jobs:          buildShellJobList(jobs, terminalBusy),
	}
	return result, nil
}

func (s *Session) queryShellJobs() (string, error) {
	return s.execShellCapture(shellJobListCmd, shellJobBeginMarker, shellJobEndMarker, shellJobCaptureWait)
}

func (s *Session) suspendShellJob() error {
	_, err := s.Stdin.Write([]byte("\x1a"))
	if err != nil {
		return fmt.Errorf("发送 Ctrl+Z 失败: %v", err)
	}
	return nil
}

// ShellJobAction 对 shell 作业执行 fg/bg/转后台
func (m *Manager) ShellJobAction(sessionID, action string, jobNum int) error {
	sess, err := m.getSession(sessionID)
	if err != nil {
		return err
	}
	if sess.inAltScreen() {
		return fmt.Errorf("终端处于全屏模式，无法操作任务")
	}

	switch action {
	case "fg":
		cmd := "fg\n"
		if jobNum > 0 {
			cmd = fmt.Sprintf("fg %%%d\n", jobNum)
		}
		_, err = sess.Stdin.Write([]byte(cmd))
	case "bg":
		cmd := "bg\n"
		if jobNum > 0 {
			cmd = fmt.Sprintf("bg %%%d\n", jobNum)
		}
		_, err = sess.Stdin.Write([]byte(cmd))
	case "to_background":
		if err = sess.suspendShellJob(); err != nil {
			return err
		}
		time.Sleep(shellJobSuspendWait)
		cmd := "bg\n"
		if jobNum > 0 {
			cmd = fmt.Sprintf("bg %%%d\n", jobNum)
		}
		_, err = sess.Stdin.Write([]byte(cmd))
	default:
		return fmt.Errorf("不支持的操作: %s", action)
	}
	if err != nil {
		return fmt.Errorf("向终端写入命令失败: %v", err)
	}
	return nil
}

func parseShellJobsOutput(raw string) []ShellJobInfo {
	raw = stripANSI(raw)
	lines := strings.Split(raw, "\n")
	out := make([]ShellJobInfo, 0)
	for _, line := range lines {
		line = strings.TrimSpace(line)
		if line == "" || line == shellJobBeginMarker || line == shellJobEndMarker {
			continue
		}
		if isShellJobNoiseLine(line) {
			continue
		}
		m := shellJobLineRe.FindStringSubmatch(line)
		if len(m) < 6 {
			continue
		}
		jobNum, _ := strconv.Atoi(m[1])
		pid, _ := strconv.ParseInt(m[3], 10, 64)
		out = append(out, ShellJobInfo{
			JobNum:  jobNum,
			PID:     pid,
			State:   m[4],
			Command: strings.TrimSpace(m[5]),
			Marker:  m[2],
		})
	}
	return out
}

func isShellJobNoiseLine(line string) bool {
	lower := strings.ToLower(strings.TrimSpace(stripANSI(line)))
	if lower == "" {
		return true
	}
	if strings.Contains(lower, "jobs -l") || strings.Contains(lower, shellJobBeginMarker) || strings.Contains(lower, shellJobEndMarker) {
		return true
	}
	if strings.HasPrefix(lower, "echo ") {
		return true
	}
	return false
}

func buildShellJobList(jobs []ShellJobInfo, terminalBusy bool) []ShellJobInfo {
	out := make([]ShellJobInfo, 0, len(jobs)+1)
	hasForeground := false

	if terminalBusy {
		out = append(out, ShellJobInfo{
			State:   "Running",
			Command: "（前台任务运行中，无法获取详情）",
			Kind:    shellJobKindForeground,
		})
	}

	for _, job := range jobs {
		switch {
		case isSuspendedShellJob(job):
			job.Kind = shellJobKindSuspended
			out = append(out, job)
		case isForegroundShellJob(job) && !hasForeground && !terminalBusy:
			job.Kind = shellJobKindForeground
			hasForeground = true
			out = append(out, job)
		default:
			job.Kind = shellJobKindBackground
			out = append(out, job)
		}
	}
	return out
}

func isSuspendedShellJob(job ShellJobInfo) bool {
	return strings.HasPrefix(job.State, "Stopped")
}

func isBackgroundRunningShellJob(job ShellJobInfo) bool {
	return job.State == "Running" && strings.HasSuffix(strings.TrimSpace(job.Command), "&")
}

func isForegroundShellJob(job ShellJobInfo) bool {
	if job.State != "Running" {
		return false
	}
	return !strings.HasSuffix(strings.TrimSpace(job.Command), "&")
}
