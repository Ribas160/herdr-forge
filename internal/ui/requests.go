package ui

import (
	"context"

	tea "charm.land/bubbletea/v2"
)

type slot string

const (
	slotMe      slot = "me"
	slotList    slot = "list"
	slotRepos   slot = "repos"
	slotUsers   slot = "users"
	slotDetail  slot = "detail"
	slotChanges slot = "changes"
)

type inflight struct {
	seq    int
	cancel context.CancelFunc
}

type requestTracker struct {
	base    context.Context
	lastSeq int
	active  map[slot]inflight
}

type response[T any] struct {
	slot  slot
	seq   int
	value T
	err   error
}

type trackedResponse interface {
	requestID() (slot, int)
}

func (r response[T]) requestID() (slot, int) {
	return r.slot, r.seq
}

func newRequestTracker(base context.Context) *requestTracker {
	return &requestTracker{base: base, active: map[slot]inflight{}}
}

func issue[T any](tracker *requestTracker, s slot, call func(context.Context) (T, error)) tea.Cmd {
	ctx, seq := tracker.start(s)

	return func() tea.Msg {
		value, err := call(ctx)

		return response[T]{slot: s, seq: seq, value: value, err: err}
	}
}

func (t *requestTracker) start(s slot) (context.Context, int) {
	t.cancel(s)

	ctx, cancel := context.WithCancel(t.base)
	t.lastSeq++
	t.active[s] = inflight{seq: t.lastSeq, cancel: cancel}

	return ctx, t.lastSeq
}

func (t *requestTracker) finish(s slot, seq int) bool {
	req, ok := t.active[s]

	if !ok || req.seq != seq {
		return false
	}

	t.cancel(s)

	return true
}

func (t *requestTracker) cancel(s slot) {
	req, ok := t.active[s]

	if !ok {
		return
	}

	req.cancel()
	delete(t.active, s)
}

func (t *requestTracker) busy(s slot) bool {
	_, ok := t.active[s]

	return ok
}

func (t *requestTracker) anyBusy() bool {
	return len(t.active) > 0
}

func (t *requestTracker) cancelAll() {
	for s := range t.active {
		t.cancel(s)
	}
}
