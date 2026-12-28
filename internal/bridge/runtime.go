package bridge

import (
	"context"
	"sync"
)

// ProcessRegistry tracks cancellation functions for active OpenCode runs.
type ProcessRegistry struct {
	mu      sync.Mutex
	running map[string]context.CancelFunc
}

func NewProcessRegistry() *ProcessRegistry {
	return &ProcessRegistry{running: map[string]context.CancelFunc{}}
}

func (r *ProcessRegistry) Set(chatID string, cancel context.CancelFunc) {
	r.mu.Lock()
	r.running[chatID] = cancel
	r.mu.Unlock()
}

func (r *ProcessRegistry) Clear(chatID string) {
	r.mu.Lock()
	delete(r.running, chatID)
	r.mu.Unlock()
}

func (r *ProcessRegistry) Get(chatID string) context.CancelFunc {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.running[chatID]
}

func (r *ProcessRegistry) IsRunning(chatID string) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	_, ok := r.running[chatID]
	return ok
}

func (r *ProcessRegistry) Count() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return len(r.running)
}
