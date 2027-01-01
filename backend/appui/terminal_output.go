package appui

import (
	"sync"
	"time"
)

const (
	// terminalReadBufSize 单次从 SSH PTY 读取的缓冲区大小。
	terminalReadBufSize = 32 * 1024
	// terminalFlushInterval 两次屏幕刷新之间的最小间隔，约 60 帧/秒。
	terminalFlushInterval = 16 * time.Millisecond
	// terminalFlushMaxBytes 待刷新数据达到该大小时立即刷新，避免高吞吐下延迟过高。
	terminalFlushMaxBytes = 128 * 1024
	// terminalDirPollInterval 轮询远程工作目录的变化间隔（仅在原生终端下使用）。
	terminalDirPollInterval = 200 * time.Millisecond
)

// outputCoalescer 合并高频的终端输出，把多次 PTY 读取合并为一次主线程调度与屏幕重绘。
// 同一时刻最多只有一个待执行的刷新任务；刷新间隔不小于 interval，数据量达到
// maxBytes 时立即刷新。flush 与 stop 的回调都在 schedule 指定的线程执行。
type outputCoalescer struct {
	interval time.Duration
	maxBytes int
	schedule func(func())
	apply    func([]byte)

	mu        sync.Mutex
	pending   []byte
	scheduled bool
	gen       uint64
	lastFlush time.Time
	timer     *time.Timer
	stopped   bool
	now       func() time.Time
}

func newOutputCoalescer(schedule func(func()), apply func([]byte)) *outputCoalescer {
	return &outputCoalescer{
		interval: terminalFlushInterval,
		maxBytes: terminalFlushMaxBytes,
		schedule: schedule,
		apply:    apply,
		now:      time.Now,
	}
}

// push 追加一段输出，并按节流间隔安排一次合并刷新。
func (c *outputCoalescer) push(data []byte) {
	if len(data) == 0 {
		return
	}
	c.mu.Lock()
	if c.stopped {
		c.mu.Unlock()
		return
	}
	c.pending = append(c.pending, data...)
	if c.scheduled {
		c.mu.Unlock()
		return
	}
	c.scheduled = true
	c.gen++
	gen := c.gen
	delay := c.interval - c.now().Sub(c.lastFlush)
	if len(c.pending) >= c.maxBytes {
		delay = 0
	}
	if c.timer != nil {
		c.timer.Stop()
		c.timer = nil
	}
	if delay <= 0 {
		c.mu.Unlock()
		c.schedule(func() { c.flush(gen) })
		return
	}
	c.timer = time.AfterFunc(delay, func() {
		c.schedule(func() { c.flush(gen) })
	})
	c.mu.Unlock()
}

func (c *outputCoalescer) flush(gen uint64) {
	c.mu.Lock()
	if c.stopped || gen != c.gen {
		c.mu.Unlock()
		return
	}
	c.scheduled = false
	if c.timer != nil {
		c.timer.Stop()
		c.timer = nil
	}
	data := c.pending
	c.pending = nil
	if len(data) > 0 {
		c.lastFlush = c.now()
	}
	c.mu.Unlock()
	if len(data) > 0 {
		c.apply(data)
	}
}

// stop 停止节流，把尚未刷新的输出与后续清理按顺序交给 schedule 执行。
func (c *outputCoalescer) stop(onDone func()) {
	c.mu.Lock()
	if c.stopped {
		c.mu.Unlock()
		return
	}
	c.stopped = true
	c.scheduled = false
	c.gen++
	if c.timer != nil {
		c.timer.Stop()
		c.timer = nil
	}
	data := c.pending
	c.pending = nil
	c.mu.Unlock()
	c.schedule(func() {
		if len(data) > 0 {
			c.apply(data)
		}
		if onDone != nil {
			onDone()
		}
	})
}
