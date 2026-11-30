package ingest

import (
	"context"
	"sync/atomic"
	"testing"
	"time"
)

type countingTask struct {
	calls atomic.Int32
	first chan struct{}
}

func (t *countingTask) Run(context.Context) error {
	if t.calls.Add(1) == 1 {
		close(t.first)
	}
	return nil
}

func TestRunnerRunsImmediatelyThenStops(t *testing.T) {
	task := &countingTask{first: make(chan struct{})}
	runner, err := NewRunner(task, 10*time.Millisecond)
	if err != nil {
		t.Fatal(err)
	}
	go runner.Start()
	select {
	case <-task.first:
	case <-time.After(time.Second):
		t.Fatal("runner did not execute immediately")
	}
	deadline := time.After(time.Second)
	for task.calls.Load() < 2 {
		select {
		case <-deadline:
			t.Fatal("runner did not execute on ticker")
		default:
			time.Sleep(time.Millisecond)
		}
	}
	runner.Stop()
	count := task.calls.Load()
	time.Sleep(30 * time.Millisecond)
	if got := task.calls.Load(); got != count {
		t.Fatalf("task ran after Stop: calls %d -> %d", count, got)
	}
}

func TestNewRunnerValidatesInputs(t *testing.T) {
	if _, err := NewRunner(nil, time.Second); err == nil {
		t.Fatal("NewRunner accepted nil task")
	}
	if _, err := NewRunner(&countingTask{first: make(chan struct{})}, 0); err == nil {
		t.Fatal("NewRunner accepted non-positive interval")
	}
}
