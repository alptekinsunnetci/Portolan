// Copyright (c) 2026 <Alptekin Sünnetci - https://alptekin.sunnetci.net>

package bridge

import (
	"sync"
	"time"
)

// maxQueuedEvents bounds the queue, so an app that stops reading events
// cannot make the core use more and more memory. Log lines are dropped
// first; prompts and connection states are kept.
const maxQueuedEvents = 5000

// eventQueue is a goroutine-safe queue of events. Snapshots ("session",
// "transfers", "sync") replace an older snapshot of the same session that
// is still waiting, so only the latest state is delivered.
type eventQueue struct {
	mu    sync.Mutex
	items []Event
	wake  chan struct{} // closed (and replaced) on every push
}

func newEventQueue() *eventQueue { return &eventQueue{wake: make(chan struct{})} }

func isSnapshot(t string) bool {
	return t == EventTransfers || t == EventSync || t == EventSession
}

func (q *eventQueue) push(ev Event) {
	q.mu.Lock()
	defer q.mu.Unlock()
	if isSnapshot(ev.Type) {
		for i, old := range q.items {
			if old.Type == ev.Type && old.SessionID == ev.SessionID {
				q.items = append(q.items[:i], q.items[i+1:]...)
				break
			}
		}
	}
	q.items = append(q.items, ev)
	if len(q.items) > maxQueuedEvents {
		q.dropOne()
	}
	close(q.wake)
	q.wake = make(chan struct{})
}

// dropOne removes the oldest log line, or else the oldest event that is
// not a prompt or a connection state.
func (q *eventQueue) dropOne() {
	for i, ev := range q.items {
		if ev.Type == EventLog {
			q.items = append(q.items[:i], q.items[i+1:]...)
			return
		}
	}
	for i, ev := range q.items {
		switch ev.Type {
		case EventPrompt, EventPromptClosed, EventSession:
			continue
		}
		q.items = append(q.items[:i], q.items[i+1:]...)
		return
	}
}

// next returns everything queued, waiting up to timeout for the first
// event. It returns nil on timeout.
func (q *eventQueue) next(timeout time.Duration) []Event {
	var timer *time.Timer
	defer func() {
		if timer != nil {
			timer.Stop()
		}
	}()
	for {
		q.mu.Lock()
		if len(q.items) > 0 {
			items := q.items
			q.items = nil
			q.mu.Unlock()
			return items
		}
		wake := q.wake
		q.mu.Unlock()
		if timeout <= 0 {
			return nil
		}
		if timer == nil {
			timer = time.NewTimer(timeout)
		}
		select {
		case <-wake:
		case <-timer.C:
			return nil
		}
	}
}
