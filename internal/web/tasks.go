package web

import (
	"context"
	"sync"
)

// tasks runs slow work, such as asking Claude, one task at a time in the
// background. Pages show the latest message.
type tasks struct {
	ctx context.Context // ends when the dashboard stops
	wg  sync.WaitGroup

	mu    sync.Mutex
	state taskState
}

type taskState struct {
	Running bool
	Failed  bool
	Message string // empty if nothing has run yet
	Link    string // where to see the result
}

// start runs work unless another task is running. The work may call progress,
// and returns the final message.
func (t *tasks) start(message, link string, work func(ctx context.Context, progress func(string)) (string, error)) error {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.state.Running {
		return userError{"Another task is still running. Please wait until it is finished."}
	}
	t.state = taskState{Running: true, Message: message}

	t.wg.Go(func() {
		done, err := work(t.ctx, func(message string) {
			t.mu.Lock()
			defer t.mu.Unlock()
			t.state.Message = message
		})
		t.mu.Lock()
		defer t.mu.Unlock()
		if err != nil {
			t.state = taskState{Failed: true, Message: err.Error()}
			return
		}
		t.state = taskState{Message: done, Link: link}
	})
	return nil
}

func (t *tasks) current() taskState {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.state
}

func (t *tasks) wait() { t.wg.Wait() }
