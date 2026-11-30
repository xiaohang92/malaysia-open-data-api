package ingest

import (
	"context"
	"fmt"
	"sync"
	"time"

	"github.com/zeromicro/go-zero/core/logx"
)

type Task interface {
	Run(context.Context) error
}

type Runner struct {
	task     Task
	interval time.Duration
	ctx      context.Context
	cancel   context.CancelFunc
	done     chan struct{}
	start    sync.Once
	mu       sync.Mutex
	started  bool
}

func NewRunner(task Task, interval time.Duration) (*Runner, error) {
	if task == nil {
		return nil, fmt.Errorf("ingest task is nil")
	}
	if interval <= 0 {
		return nil, fmt.Errorf("ingest interval must be positive")
	}
	ctx, cancel := context.WithCancel(context.Background())
	return &Runner{task: task, interval: interval, ctx: ctx, cancel: cancel, done: make(chan struct{})}, nil
}

func (r *Runner) Start() {
	r.start.Do(func() {
		r.mu.Lock()
		r.started = true
		r.mu.Unlock()
		defer close(r.done)
		if r.ctx.Err() != nil {
			return
		}
		r.runOnce()
		ticker := time.NewTicker(r.interval)
		defer ticker.Stop()
		for {
			select {
			case <-r.ctx.Done():
				return
			case <-ticker.C:
				if r.ctx.Err() != nil {
					return
				}
				r.runOnce()
			}
		}
	})
}

func (r *Runner) Stop() {
	r.cancel()
	r.mu.Lock()
	started := r.started
	r.mu.Unlock()
	if started {
		<-r.done
	}
}

func (r *Runner) runOnce() {
	if err := r.task.Run(r.ctx); err != nil {
		logx.WithContext(r.ctx).Errorw("ingest run failed", logx.Field("error", err))
	}
}
