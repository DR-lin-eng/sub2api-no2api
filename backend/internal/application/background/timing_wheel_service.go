package background

import (
	"container/list"
	"fmt"
	"runtime/debug"
	"sync"
	"time"

	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/logger"
)

// TimingWheelService schedules named background tasks on a single ticker.
type TimingWheelService struct {
	tickInterval time.Duration
	startedAt    time.Time
	stop         chan struct{}
	done         chan struct{}
	stopOnce     sync.Once

	mu       sync.Mutex
	lastTick uint64
	slots    []list.List
	tasks    map[string]*timingWheelTask
}

type timingWheelTask struct {
	name     string
	fn       func()
	interval time.Duration
	dueTick  uint64
	element  *list.Element
}

// NewTimingWheelService creates and starts the shared timing wheel.
func NewTimingWheelService() (*TimingWheelService, error) {
	return newTimingWheel(time.Second, 3600)
}

func newTimingWheel(tickInterval time.Duration, slotCount int) (*TimingWheelService, error) {
	if tickInterval <= 0 || slotCount <= 0 {
		return nil, fmt.Errorf("invalid timing wheel configuration: tick %s, slots %d", tickInterval, slotCount)
	}
	s := &TimingWheelService{
		tickInterval: tickInterval,
		startedAt:    time.Now(),
		stop:         make(chan struct{}),
		done:         make(chan struct{}),
		slots:        make([]list.List, slotCount),
		tasks:        make(map[string]*timingWheelTask),
	}
	go s.run(time.NewTicker(tickInterval))
	return s, nil
}

// Start logs startup. The constructor starts the ticker.
func (s *TimingWheelService) Start() {
	logger.LegacyPrintf("service.timing_wheel", "[TimingWheel] Started")
}

// Stop discards pending tasks and lets callbacks already running finish.
func (s *TimingWheelService) Stop() {
	s.stopOnce.Do(func() {
		s.mu.Lock()
		s.tasks = nil
		s.slots = nil
		close(s.stop)
		s.mu.Unlock()
		<-s.done
		logger.LegacyPrintf("service.timing_wheel", "[TimingWheel] Stopped")
	})
}

// Schedule replaces any task with the same name with a one-time callback.
func (s *TimingWheelService) Schedule(name string, delay time.Duration, fn func()) {
	s.schedule(name, delay, 0, fn)
}

// ScheduleRecurring replaces any task with the same name and schedules the next
// run after the callback returns.
func (s *TimingWheelService) ScheduleRecurring(name string, interval time.Duration, fn func()) {
	s.schedule(name, interval, interval, fn)
}

// Cancel removes a pending task or prevents a running task from recurring.
func (s *TimingWheelService) Cancel(name string) {
	s.mu.Lock()
	s.removeTaskLocked(name)
	s.mu.Unlock()
}

func (s *TimingWheelService) schedule(name string, delay, interval time.Duration, fn func()) {
	if delay <= 0 || fn == nil {
		logger.LegacyPrintf("service.timing_wheel", "[TimingWheel] Invalid delay or callback for %q", name)
		return
	}
	s.mu.Lock()
	if s.tasks == nil {
		s.mu.Unlock()
		logger.LegacyPrintf("service.timing_wheel", "[TimingWheel] Cannot schedule %q after stop", name)
		return
	}
	s.removeTaskLocked(name)
	task := &timingWheelTask{name: name, fn: fn, interval: interval}
	s.tasks[name] = task
	s.enqueueLocked(task, delay)
	s.mu.Unlock()
}

func (s *TimingWheelService) removeTaskLocked(name string) {
	if task := s.tasks[name]; task != nil {
		if task.element != nil {
			s.slot(task.dueTick).Remove(task.element)
			task.element = nil
		}
		delete(s.tasks, name)
	}
}

func (s *TimingWheelService) enqueueLocked(task *timingWheelTask, delay time.Duration) {
	// Count whole ticks from the current tick, with a minimum delay of one tick.
	if delay < s.tickInterval {
		delay = s.tickInterval
	}
	task.dueTick = s.elapsedTicks() + uint64(delay/s.tickInterval)
	task.element = s.slot(task.dueTick).PushBack(task)
}

func (s *TimingWheelService) elapsedTicks() uint64 {
	return uint64(time.Since(s.startedAt) / s.tickInterval)
}

func (s *TimingWheelService) slot(tick uint64) *list.List {
	return &s.slots[tick%uint64(len(s.slots))]
}

func (s *TimingWheelService) run(ticker *time.Ticker) {
	defer close(s.done)
	defer ticker.Stop()
	for {
		select {
		case <-s.stop:
			return
		case <-ticker.C:
			s.advance()
		}
	}
}

func (s *TimingWheelService) advance() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.tasks == nil {
		return
	}

	// A ticker can drop ticks under load. Visit each missed slot at most once.
	currentTick := s.elapsedTicks()
	firstTick := s.lastTick + 1
	if slotCount := uint64(len(s.slots)); currentTick > s.lastTick+slotCount {
		firstTick = currentTick - slotCount + 1
	}
	for tick := firstTick; tick <= currentTick; tick++ {
		slot := s.slot(tick)
		var ready []*timingWheelTask
		for e := slot.Front(); e != nil; {
			task, _ := e.Value.(*timingWheelTask)
			next := e.Next()
			if task.dueTick <= currentTick {
				slot.Remove(e)
				task.element = nil
				ready = append(ready, task)
			}
			e = next
		}
		if len(ready) > 0 {
			go s.runReady(ready)
		}
	}
	s.lastTick = currentTick
}

func (s *TimingWheelService) runReady(ready []*timingWheelTask) {
	for _, task := range ready {
		s.runTask(task)
	}
}

func (s *TimingWheelService) runTask(task *timingWheelTask) {
	s.mu.Lock()
	if s.tasks[task.name] != task {
		s.mu.Unlock()
		return
	}
	if task.interval == 0 {
		delete(s.tasks, task.name)
	}
	s.mu.Unlock()

	completed := false
	defer func() {
		if recovered := recover(); recovered != nil {
			logger.LegacyPrintf("service.timing_wheel", "[TimingWheel] Task %q panicked: %v\n%s", task.name, recovered, debug.Stack())
		}
		if task.interval == 0 {
			return
		}
		s.mu.Lock()
		defer s.mu.Unlock()
		// A cancellation, replacement, or stop may have happened during the callback.
		if s.tasks[task.name] != task {
			return
		}
		if completed {
			s.enqueueLocked(task, task.interval)
		} else {
			delete(s.tasks, task.name)
		}
	}()
	task.fn()
	completed = true
}
