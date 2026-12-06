package background

import (
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/require"
)

func TestNewTimingWheel_RejectsInvalidConfig(t *testing.T) {
	_, err := newTimingWheel(0, 4)
	require.Error(t, err)
	_, err = newTimingWheel(time.Second, 0)
	require.Error(t, err)
}

func newTestTimingWheel(t *testing.T) *TimingWheelService {
	t.Helper()
	svc, err := newTimingWheel(time.Second, 4)
	require.NoError(t, err)
	t.Cleanup(svc.Stop)
	return svc
}

func TestTimingWheelService_ScheduleExecutesOnce(t *testing.T) {
	for _, tc := range []struct {
		name  string
		delay time.Duration
		wait  time.Duration
	}{
		{name: "sub-tick", delay: time.Millisecond, wait: time.Second},
		{name: "whole rotation", delay: 4 * time.Second, wait: 4 * time.Second},
		{name: "multiple rotations", delay: 11 * time.Second, wait: 11 * time.Second},
	} {
		t.Run(tc.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				svc := newTestTimingWheel(t)
				fired := make(chan struct{}, 4)
				svc.Schedule("once", tc.delay, func() { fired <- struct{}{} })

				time.Sleep(tc.wait - time.Nanosecond)
				synctest.Wait()
				require.Empty(t, fired)
				time.Sleep(time.Nanosecond)
				synctest.Wait()
				require.Len(t, fired, 1)
				<-fired
				time.Sleep(8 * time.Second)
				synctest.Wait()
				require.Empty(t, fired)
			})
		})
	}
}

func TestTimingWheelService_CancelAndReplacePending(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		svc := newTestTimingWheel(t)
		fired := make(chan string, 4)
		svc.Schedule("cancel", 2*time.Second, func() { fired <- "cancelled" })
		svc.Cancel("cancel")
		svc.Schedule("replace", 2*time.Second, func() { fired <- "old" })
		svc.Schedule("replace", time.Second, func() { fired <- "new" })
		svc.Schedule("replace", 0, func() { fired <- "invalid" })
		svc.Schedule("replace", time.Second, nil)

		time.Sleep(time.Second)
		synctest.Wait()
		require.Len(t, fired, 1)
		require.Equal(t, "new", <-fired)
		time.Sleep(6 * time.Second)
		synctest.Wait()
		require.Empty(t, fired)
	})
}

func TestTimingWheelService_RecurringWaitsForCallback(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		svc := newTestTimingWheel(t)
		release := make(chan struct{}, 1)
		defer close(release)
		var runs atomic.Int32
		svc.ScheduleRecurring("recurring", time.Second, func() {
			if runs.Add(1) == 1 {
				<-release
			}
		})

		time.Sleep(3500 * time.Millisecond)
		synctest.Wait()
		require.EqualValues(t, 1, runs.Load())
		release <- struct{}{}
		synctest.Wait()
		require.EqualValues(t, 1, runs.Load())
		time.Sleep(500 * time.Millisecond)
		synctest.Wait()
		require.EqualValues(t, 2, runs.Load())
		time.Sleep(time.Second)
		synctest.Wait()
		require.EqualValues(t, 3, runs.Load())
	})
}

func TestTimingWheelService_ChangeDuringRecurringCallback(t *testing.T) {
	for _, action := range []string{"cancel", "replace"} {
		t.Run(action, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				svc := newTestTimingWheel(t)
				release := make(chan struct{}, 1)
				defer close(release)
				var runs atomic.Int32
				svc.ScheduleRecurring("recurring", time.Second, func() {
					if runs.Add(1) == 1 {
						<-release
					}
				})
				time.Sleep(time.Second)
				synctest.Wait()
				require.EqualValues(t, 1, runs.Load())

				replacement := make(chan struct{}, 1)
				if action == "cancel" {
					svc.Cancel("recurring")
				} else {
					svc.Schedule("recurring", 3*time.Second, func() { replacement <- struct{}{} })
				}
				release <- struct{}{}
				time.Sleep(2 * time.Second)
				synctest.Wait()
				require.Empty(t, replacement)
				time.Sleep(time.Second)
				synctest.Wait()
				if action == "replace" {
					require.Len(t, replacement, 1)
				}
				require.EqualValues(t, 1, runs.Load())
			})
		})
	}
}

func TestTimingWheelService_StopDiscardsPendingTasks(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		svc := newTestTimingWheel(t)
		stopped := make(chan struct{})
		fired := make(chan struct{}, 4)
		svc.ScheduleRecurring("stop", time.Second, func() {
			svc.Stop()
			close(stopped)
		})
		svc.Schedule("same tick", time.Second, func() { fired <- struct{}{} })
		svc.Schedule("later", 2*time.Second, func() { fired <- struct{}{} })

		time.Sleep(time.Second)
		synctest.Wait()
		select {
		case <-stopped:
		default:
			t.Fatal("callback could not stop the timing wheel")
		}
		svc.Stop()
		svc.Schedule("after stop", time.Second, func() { fired <- struct{}{} })
		svc.ScheduleRecurring("recurring after stop", time.Second, func() { fired <- struct{}{} })
		svc.Cancel("after stop")
		time.Sleep(2 * time.Second)
		synctest.Wait()
		require.Empty(t, fired)
	})
}

func TestTimingWheelService_PanicDoesNotStopOtherTasks(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		svc := newTestTimingWheel(t)
		var runs atomic.Int32
		fired := make(chan struct{}, 1)
		svc.ScheduleRecurring("panic", time.Second, func() {
			runs.Add(1)
			panic("test callback")
		})
		svc.Schedule("survives", time.Second, func() { fired <- struct{}{} })

		time.Sleep(3 * time.Second)
		synctest.Wait()
		require.Len(t, fired, 1)
		require.EqualValues(t, 1, runs.Load())
	})
}
