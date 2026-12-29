package terminal

import "testing"

func TestParseShellJobsOutput(t *testing.T) {
	raw := `__SJ_BEGIN__
[1]+ 12345 Running                 sleep 100 &
[2]- 12346 Stopped (tty input)     vim file.txt
[3]  12347 Running                 ./server
__SJ_END__`

	jobs := parseShellJobsOutput(raw)
	if len(jobs) != 3 {
		t.Fatalf("parseShellJobsOutput() len = %d, want 3", len(jobs))
	}
	if jobs[0].JobNum != 1 || jobs[0].PID != 12345 || jobs[0].Marker != "+" {
		t.Fatalf("job[0] = %+v, want job_num=1 marker=+", jobs[0])
	}
	if jobs[1].State != "Stopped (tty input)" || jobs[1].Marker != "-" {
		t.Fatalf("job[1] = %+v, want Stopped (tty input) marker=-", jobs[1])
	}
	if jobs[2].Command != "./server" {
		t.Fatalf("job[2].Command = %q, want ./server", jobs[2].Command)
	}
}

func TestBuildShellJobList(t *testing.T) {
	t.Run("mixed jobs", func(t *testing.T) {
		jobs := []ShellJobInfo{
			{JobNum: 1, State: "Running", Command: "sleep 100 &", Marker: "+"},
			{JobNum: 2, State: "Stopped", Command: "vim a.txt", Marker: "-"},
			{JobNum: 3, State: "Running", Command: "./server", Marker: ""},
		}
		list := buildShellJobList(jobs, false)
		if len(list) != 3 {
			t.Fatalf("len = %d, want 3", len(list))
		}
		kinds := map[string]int{}
		for _, j := range list {
			kinds[j.Kind]++
		}
		if kinds[shellJobKindBackground] != 1 || kinds[shellJobKindSuspended] != 1 || kinds[shellJobKindForeground] != 1 {
			t.Fatalf("kinds = %v, want 1 each", kinds)
		}
	})

	t.Run("terminal busy adds placeholder", func(t *testing.T) {
		jobs := []ShellJobInfo{
			{JobNum: 1, State: "Running", Command: "sleep 100 &", Marker: "+"},
			{JobNum: 2, State: "Stopped (tty input)", Command: "vim a.txt", Marker: "-"},
		}
		list := buildShellJobList(jobs, true)
		if len(list) != 3 {
			t.Fatalf("len = %d, want 3", len(list))
		}
		if list[0].Kind != shellJobKindForeground || list[0].JobNum != 0 {
			t.Fatalf("first = %+v, want foreground placeholder", list[0])
		}
	})

	t.Run("stopped is suspended kind", func(t *testing.T) {
		job := ShellJobInfo{State: "Stopped (tty input)", Command: "vim a.txt"}
		if !isSuspendedShellJob(job) {
			t.Fatalf("should be suspended")
		}
	})
}

func TestIsShellJobNoiseLine(t *testing.T) {
	tests := []struct {
		line string
		want bool
	}{
		{"echo '__SJ_BEGIN__'", true},
		{"jobs -l", true},
		{"[1]+ 12345 Running sleep 100 &", false},
	}
	for _, tt := range tests {
		if got := isShellJobNoiseLine(tt.line); got != tt.want {
			t.Fatalf("isShellJobNoiseLine(%q) = %v, want %v", tt.line, got, tt.want)
		}
	}
}
