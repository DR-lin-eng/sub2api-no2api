package gateway

import (
	"sync"
)

type openAIWSPassthroughTurnLifecycle struct {
	mu       sync.Mutex
	inFlight bool
}

// openAIWSPassthroughTurnHookGate keeps relay shutdown from racing an
// in-progress follow-up admission hook that may still acquire concurrency slots.
type openAIWSPassthroughTurnHookGate struct {
	mu     sync.Mutex
	closed bool
	active chan struct{}
}

func (g *openAIWSPassthroughTurnHookGate) begin() (func(), bool) {
	if g == nil {
		return nil, false
	}
	g.mu.Lock()
	if g.closed || g.active != nil {
		g.mu.Unlock()
		return nil, false
	}
	done := make(chan struct{})
	g.active = done
	g.mu.Unlock()

	var once sync.Once
	return func() {
		once.Do(func() {
			g.mu.Lock()
			if g.active == done {
				g.active = nil
				close(done)
			}
			g.mu.Unlock()
		})
	}, true
}

func (g *openAIWSPassthroughTurnHookGate) closeAndWait() {
	if g == nil {
		return
	}
	g.mu.Lock()
	g.closed = true
	done := g.active
	g.mu.Unlock()
	if done != nil {
		<-done
	}
}

func newOpenAIWSPassthroughTurnLifecycle(inFlight bool) *openAIWSPassthroughTurnLifecycle {
	return &openAIWSPassthroughTurnLifecycle{inFlight: inFlight}
}

func (l *openAIWSPassthroughTurnLifecycle) beginResponseCreate(onAccepted func()) bool {
	if l == nil {
		return false
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.inFlight {
		return false
	}
	l.inFlight = true
	if onAccepted != nil {
		onAccepted()
	}
	return true
}

func (l *openAIWSPassthroughTurnLifecycle) cancelResponseCreate() {
	if l == nil {
		return
	}
	l.mu.Lock()
	l.inFlight = false
	l.mu.Unlock()
}

func (l *openAIWSPassthroughTurnLifecycle) beginTerminalWrite() {
	if l != nil {
		l.mu.Lock()
	}
}

func (l *openAIWSPassthroughTurnLifecycle) finishTerminalWrite(succeeded bool, onSucceeded func()) {
	if l == nil {
		return
	}
	if succeeded {
		if onSucceeded != nil {
			onSucceeded()
		}
		l.inFlight = false
	}
	l.mu.Unlock()
}
