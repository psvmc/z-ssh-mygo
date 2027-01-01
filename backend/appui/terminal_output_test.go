package appui

import (
	"bytes"
	"sync"
	"testing"
	"time"
)

type coalescerScheduler struct {
	mu  sync.Mutex
	fns []func()
}

func (s *coalescerScheduler) post(fn func()) {
	s.mu.Lock()
	s.fns = append(s.fns, fn)
	s.mu.Unlock()
}

func (s *coalescerScheduler) pending() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.fns)
}

func (s *coalescerScheduler) run() {
	for {
		s.mu.Lock()
		if len(s.fns) == 0 {
			s.mu.Unlock()
			return
		}
		fn := s.fns[0]
		s.fns = s.fns[1:]
		s.mu.Unlock()
		fn()
	}
}

type coalescerRecorder struct {
	mu     sync.Mutex
	chunks [][]byte
}

func (r *coalescerRecorder) apply(data []byte) {
	r.mu.Lock()
	r.chunks = append(r.chunks, append([]byte(nil), data...))
	r.mu.Unlock()
}

func (r *coalescerRecorder) all() [][]byte {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([][]byte(nil), r.chunks...)
}

func TestOutputCoalescerMergesBurst(t *testing.T) {
	sched := &coalescerScheduler{}
	rec := &coalescerRecorder{}
	c := newOutputCoalescer(sched.post, rec.apply)
	c.interval = time.Hour

	for i := 0; i < 1000; i++ {
		c.push([]byte("0123456789"))
	}
	if got := sched.pending(); got != 1 {
		t.Fatalf("expected 1 scheduled flush, got %d", got)
	}
	sched.run()
	chunks := rec.all()
	if len(chunks) != 1 {
		t.Fatalf("expected 1 applied batch, got %d", len(chunks))
	}
	if !bytes.Equal(chunks[0], bytes.Repeat([]byte("0123456789"), 1000)) {
		t.Fatalf("unexpected merged payload length %d", len(chunks[0]))
	}

	c.push([]byte("tail"))
	if got := sched.pending(); got != 0 {
		t.Fatalf("second burst should wait for throttle timer, got %d queued", got)
	}
	c.stop(nil)
	sched.run()
}

func TestOutputCoalescerMaxBytesFlushesImmediately(t *testing.T) {
	sched := &coalescerScheduler{}
	rec := &coalescerRecorder{}
	c := newOutputCoalescer(sched.post, rec.apply)
	c.interval = time.Hour
	c.maxBytes = 8

	c.push([]byte("first"))
	sched.run()
	c.push([]byte("12345678"))
	if got := sched.pending(); got != 1 {
		t.Fatalf("expected immediate flush on maxBytes, got %d queued", got)
	}
	sched.run()
	chunks := rec.all()
	if len(chunks) != 2 || string(chunks[1]) != "12345678" {
		t.Fatalf("unexpected batches: %q", chunks)
	}
	c.stop(nil)
	sched.run()
}

func TestOutputCoalescerThrottleInterval(t *testing.T) {
	sched := &coalescerScheduler{}
	rec := &coalescerRecorder{}
	c := newOutputCoalescer(sched.post, rec.apply)
	c.interval = 20 * time.Millisecond

	c.push([]byte("a"))
	sched.run()
	c.push([]byte("b"))
	c.push([]byte("c"))
	if got := sched.pending(); got != 0 {
		t.Fatalf("expected throttled flush, got %d queued", got)
	}
	deadline := time.Now().Add(time.Second)
	for sched.pending() == 0 && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}
	sched.run()
	chunks := rec.all()
	if len(chunks) != 2 || string(chunks[1]) != "bc" {
		t.Fatalf("unexpected throttled batches: %q", chunks)
	}
	c.stop(nil)
	sched.run()
}

func TestOutputCoalescerStopFlushesPendingBeforeDone(t *testing.T) {
	sched := &coalescerScheduler{}
	rec := &coalescerRecorder{}
	c := newOutputCoalescer(sched.post, rec.apply)
	c.interval = time.Hour

	c.push([]byte("first"))
	sched.run()
	c.push([]byte("pending"))
	order := make(chan string, 2)
	c.stop(func() { order <- "done" })
	c.push([]byte("ignored"))
	sched.run()
	chunks := rec.all()
	if len(chunks) != 2 || string(chunks[1]) != "pending" {
		t.Fatalf("pending data not flushed on stop: %q", chunks)
	}
	if got := <-order; got != "done" {
		t.Fatalf("expected done callback, got %q", got)
	}
	// stop 之后再次调用不会重复触发回调。
	c.stop(func() { order <- "again" })
	sched.run()
	select {
	case extra := <-order:
		t.Fatalf("unexpected extra callback %q", extra)
	default:
	}
}
