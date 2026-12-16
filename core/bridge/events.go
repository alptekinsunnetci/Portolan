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

// maxTerminalBacklog is how much output of one terminal may wait in the
// queue. A terminal with more waiting stops reading from the server until
// the app has taken the events, so the server slows down instead of the
// core filling memory (e.g. cat of a huge file).
const maxTerminalBacklog = 256 << 10

// eventQueue is a goroutine-safe queue of events. Snapshots ("session",
// "transfers", "sync", "rdpFrame", "update") replace an older snapshot of the same session that
// is still waiting, so only the latest state is delivered. Terminal output
// is appended to the waiting output of the same terminal.
type eventQueue struct {
	mu    sync.Mutex
	items []Event
	wake  chan struct{} // closed (and replaced) on every push

	termBytes map[string]int // terminal output waiting in items, by terminal
	drained   chan struct{}  // closed (and replaced) when next takes the items
}

func newEventQueue() *eventQueue {
	return &eventQueue{wake: make(chan struct{}), termBytes: map[string]int{}, drained: make(chan struct{})}
}

func isSnapshot(t string) bool {
	return t == EventTransfers || t == EventSync || t == EventSession || t == EventRDPFrame || t == EventUpdate
}

func (q *eventQueue) push(ev Event) {
	q.mu.Lock()
	defer q.mu.Unlock()
	if ev.Type == EventTerminalOutput && ev.Terminal != nil {
		id := ev.Terminal.TerminalID
		q.termBytes[id] += len(ev.Terminal.Data)
		for i := len(q.items) - 1; i >= 0; i-- {
			if old := q.items[i]; old.Type == EventTerminalOutput && old.Terminal.TerminalID == id {
				old.Terminal.Data = append(old.Terminal.Data, ev.Terminal.Data...)
				q.signal()
				return
			}
		}
	}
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
	q.signal()
}

func (q *eventQueue) signal() {
	close(q.wake)
	q.wake = make(chan struct{})
}

// waitTerminalRoom waits until less than maxTerminalBacklog of the output
// of terminal id waits in the queue. It returns false if stop is closed
// first.
func (q *eventQueue) waitTerminalRoom(id string, stop <-chan struct{}) bool {
	for {
		q.mu.Lock()
		if q.termBytes[id] < maxTerminalBacklog {
			q.mu.Unlock()
			return true
		}
		drained := q.drained
		q.mu.Unlock()
		select {
		case <-drained:
		case <-stop:
			return false
		}
	}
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
		case EventPrompt, EventPromptClosed, EventSession, EventTerminalOutput, EventTerminalClosed:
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
			if len(q.termBytes) > 0 {
				q.termBytes = map[string]int{}
			}
			close(q.drained)
			q.drained = make(chan struct{})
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
