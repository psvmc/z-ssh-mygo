package terminal

import (
	"bytes"
	"fmt"
	"strings"
	"time"
)

type shellCaptureResult struct {
	output string
	err    error
}

func (s *Session) execShellCapture(cmd, beginMarker, endMarker string, timeout time.Duration) (string, error) {
	if s.inAltScreen() {
		return "", fmt.Errorf("终端处于全屏模式")
	}

	resultCh := make(chan shellCaptureResult, 1)

	s.outMu.Lock()
	if s.shellCapActive {
		s.outMu.Unlock()
		return "", fmt.Errorf("正在执行其他 shell 查询")
	}
	s.shellCapActive = true
	s.shellCapSuppress = false
	s.shellCapBegin = beginMarker
	s.shellCapEnd = endMarker
	s.shellCapBuf = nil
	s.shellCapCollect = false
	s.shellCapOut.Reset()
	s.shellCapResult = resultCh
	s.shellCapGen++
	gen := s.shellCapGen
	s.outMu.Unlock()

	finish := func(output string, err error) {
		s.outMu.Lock()
		defer s.outMu.Unlock()
		if !s.shellCapActive || s.shellCapGen != gen {
			return
		}
		s.shellCapActive = false
		s.shellCapBuf = nil
		s.shellCapCollect = false
		ch := s.shellCapResult
		s.shellCapResult = nil
		if ch != nil {
			select {
			case ch <- shellCaptureResult{output: output, err: err}:
			default:
			}
		}
	}

	timer := time.AfterFunc(timeout, func() {
		s.outMu.Lock()
		output := s.shellCapOut.String()
		s.outMu.Unlock()
		finish(output, fmt.Errorf("查询超时，终端可能正在执行前台任务"))
	})
	defer timer.Stop()

	if _, err := s.Stdin.Write([]byte(cmd)); err != nil {
		finish("", fmt.Errorf("向终端写入命令失败: %v", err))
		return "", fmt.Errorf("向终端写入命令失败: %v", err)
	}

	select {
	case res := <-resultCh:
		return res.output, res.err
	case <-time.After(timeout + 500*time.Millisecond):
		return "", fmt.Errorf("查询超时")
	}
}

func (s *Session) processShellCapture(data []byte) []byte {
	if !s.shellCapActive {
		return data
	}

	s.shellCapBuf = append(s.shellCapBuf, data...)
	var forward bytes.Buffer

	for {
		idx := nextLineBreak(s.shellCapBuf)
		if idx < 0 {
			break
		}
		lineBytes := s.shellCapBuf[:idx+1]
		line := string(s.shellCapBuf[:idx])
		s.shellCapBuf = s.shellCapBuf[idx+1:]

		plain := strings.TrimSpace(stripANSI(line))
		if plain == s.shellCapBegin {
			s.shellCapCollect = true
			continue
		}
		if plain == s.shellCapEnd {
			s.completeShellCapture("", nil)
			continue
		}
		if !s.shellCapCollect {
			if isShellJobNoiseLine(line) {
				continue
			}
			if !s.shellCapSuppress {
				forward.Write(lineBytes)
			}
			continue
		}

		s.shellCapOut.WriteString(line)
		s.shellCapOut.WriteByte('\n')
		if !s.shellCapSuppress {
			forward.Write(lineBytes)
		}
	}

	if s.shellCapSuppress {
		return forward.Bytes()
	}
	return data
}

func (s *Session) completeShellCapture(extra string, err error) {
	if extra != "" {
		s.shellCapOut.WriteString(extra)
	}
	output := s.shellCapOut.String()
	ch := s.shellCapResult
	gen := s.shellCapGen

	s.shellCapActive = false
	s.shellCapBuf = nil
	s.shellCapCollect = false
	s.shellCapResult = nil

	if ch != nil {
		select {
		case ch <- shellCaptureResult{output: output, err: err}:
		default:
		}
	}
	_ = gen
}
