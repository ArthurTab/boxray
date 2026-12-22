package ui

import (
	"context"
	"io"
	"sync"
)

// maxOutput is how much of the messages of a scan is kept.
const maxOutput = 16 << 10

// scans are those that the page started: they run, or failed and nobody has
// dismissed them. One that succeeds is in the store instead.
type scans struct {
	ctx    context.Context
	mu     sync.Mutex
	byName map[string]*scan
	wait   sync.WaitGroup
}

type scan struct {
	host    string
	sudo    bool
	cancel  context.CancelFunc
	running bool
	failure string
}

type runFunc = func(ctx context.Context, name, host string, sudo bool, stderr io.Writer) error

// start returns false if the machine is already being scanned.
func (s *scans) start(name, host string, sudo bool, run runFunc) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if old := s.byName[name]; old != nil && old.running {
		return false
	}
	ctx, cancel := context.WithCancel(s.ctx)
	this := &scan{host: host, sudo: sudo, cancel: cancel, running: true}
	s.byName[name] = this
	s.wait.Go(func() {
		defer cancel()
		var output tail
		err := run(ctx, name, host, sudo, &output)
		s.mu.Lock()
		defer s.mu.Unlock()
		this.running = false
		if err == nil || ctx.Err() != nil {
			delete(s.byName, name)
			return
		}
		if this.failure = string(output); this.failure == "" {
			this.failure = err.Error()
		}
	})
	return true
}

// stop ends the scan of a machine if there is one, and forgets how the last failed.
func (s *scans) stop(name string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if this := s.byName[name]; this != nil {
		this.cancel()
		if !this.running {
			delete(s.byName, name)
		}
	}
}

func (s *scans) running(name string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.byName[name] != nil && s.byName[name].running
}

func (s *scans) list() map[string]machine {
	s.mu.Lock()
	defer s.mu.Unlock()
	list := map[string]machine{}
	for name, this := range s.byName {
		list[name] = machine{
			Name: name, Host: this.host, Sudo: this.sudo, Scans: []savedScan{},
			Running: this.running, Failure: this.failure,
		}
	}
	return list
}

// Wait returns when no scan runs any more, which takes the end of their context.
func (s *Server) Wait() { s.scans.wait.Wait() }

// tail keeps the end of what is written to it.
type tail []byte

func (t *tail) Write(p []byte) (int, error) {
	*t = append(*t, p...)
	if extra := len(*t) - maxOutput; extra > 0 {
		*t = append(tail{}, (*t)[extra:]...)
	}
	return len(p), nil
}
