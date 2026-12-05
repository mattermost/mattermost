// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package model

import (
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestCreateTask(t *testing.T) {
	TaskName := "Test Task"
	TaskTime := time.Second * 2

	executionCount := new(int32)
	testFunc := func() {
		atomic.AddInt32(executionCount, 1)
	}

	task := CreateTask(TaskName, testFunc, TaskTime)
	assert.EqualValues(t, 0, atomic.LoadInt32(executionCount))

	time.Sleep(TaskTime + time.Second)

	assert.EqualValues(t, 1, atomic.LoadInt32(executionCount))
	assert.Equal(t, TaskName, task.Name)
	assert.Equal(t, TaskTime, task.Interval)
	assert.False(t, task.Recurring)
}

func TestCreateRecurringTask(t *testing.T) {
	TaskName := "Test Recurring Task"
	TaskTime := time.Second * 2

	executionCount := new(int32)
	testFunc := func() {
		atomic.AddInt32(executionCount, 1)
	}

	task := CreateRecurringTask(TaskName, testFunc, TaskTime)
	assert.EqualValues(t, 0, atomic.LoadInt32(executionCount))

	time.Sleep(TaskTime + time.Second)

	assert.EqualValues(t, 1, atomic.LoadInt32(executionCount))

	time.Sleep(TaskTime)

	assert.EqualValues(t, 2, atomic.LoadInt32(executionCount))
	assert.Equal(t, TaskName, task.Name)
	assert.Equal(t, TaskTime, task.Interval)
	assert.True(t, task.Recurring)

	task.Cancel()
}

func TestCancelTask(t *testing.T) {
	TaskName := "Test Task"
	TaskTime := time.Second

	executionCount := new(int32)
	testFunc := func() {
		atomic.AddInt32(executionCount, 1)
	}

	task := CreateTask(TaskName, testFunc, TaskTime)
	assert.EqualValues(t, 0, atomic.LoadInt32(executionCount))
	task.Cancel()

	time.Sleep(TaskTime + time.Second)
	assert.EqualValues(t, 0, atomic.LoadInt32(executionCount))
}

func TestCreateRecurringTaskFromNextIntervalTime(t *testing.T) {
	taskName := "Test Recurring Task starting from next interval time"
	taskTime := time.Second * 3

	var executionTime time.Time
	var mu sync.Mutex
	testFunc := func() {
		mu.Lock()
		executionTime = time.Now()
		mu.Unlock()
	}

	task := CreateRecurringTaskFromNextIntervalTime(taskName, testFunc, taskTime)
	defer task.Cancel()

	time.Sleep(taskTime)
	mu.Lock()
	expectedSeconds := executionTime.Second()
	mu.Unlock()
	// Ideally we would expect 0, but in busy CI environments it can lag
	// by a second. If we see a lag of more than a second, we would need to disable
	// the test entirely.
	assert.LessOrEqual(t, expectedSeconds%3, 1)

	assert.Equal(t, taskName, task.Name)
	assert.Equal(t, taskTime, task.Interval)
	assert.True(t, task.Recurring)
}

// steppableClock is a wall clock that can be stepped away from the monotonic clock that timers use.
type steppableClock struct {
	offset atomic.Int64
}

func (c *steppableClock) now() time.Time {
	return time.Now().Add(time.Duration(c.offset.Load()))
}

func (c *steppableClock) step(d time.Duration) {
	c.offset.Add(int64(d))
}

// startIntervalTask runs a recurring interval-mark task and returns the wall-clock time of each run
// seen within the given duration. The wall clock is stepped by step once, stepDelay after the first
// run starts, or during that run if stepDelay is 0.
func startIntervalTask(t *testing.T, interval, step, stepDelay, duration time.Duration) []time.Time {
	t.Helper()

	clock := &steppableClock{}
	var mu sync.Mutex
	var runs []time.Time
	task := createTask("test", func() {
		mu.Lock()
		defer mu.Unlock()
		runs = append(runs, clock.now())
		if len(runs) != 1 {
			return
		}
		if stepDelay == 0 {
			clock.step(step)
		} else {
			time.AfterFunc(stepDelay, func() { clock.step(step) })
		}
	}, interval, true, true, clock.now)

	time.Sleep(duration)
	task.Cancel()

	mu.Lock()
	defer mu.Unlock()
	return runs
}

func TestCreateRecurringTaskFromNextIntervalTimeWithClockSteps(t *testing.T) {
	const interval = 2 * time.Second
	const duration = 3*interval + interval/2

	// Each run must be on a later wall-clock mark than the run before it. A run that starts before
	// its mark lands in the previous interval, so it shows up as a repeat of the earlier mark. Lag
	// is not checked, so a busy CI environment can't fail this.
	assertRunsOnDistinctMarks := func(t *testing.T, runs []time.Time) {
		t.Helper()
		for i := 1; i < len(runs); i++ {
			assert.True(t, runs[i].Truncate(interval).After(runs[i-1].Truncate(interval)), "run %d at %s repeated an earlier mark", i, runs[i].Format(time.StampMilli))
		}
	}

	t.Run("wall clock stepped back after a run", func(t *testing.T) {
		t.Parallel()
		runs := startIntervalTask(t, interval, -interval/4, 0, duration)

		assert.GreaterOrEqual(t, len(runs), 2)
		assertRunsOnDistinctMarks(t, runs)
	})

	t.Run("wall clock stepped back while waiting", func(t *testing.T) {
		t.Parallel()
		runs := startIntervalTask(t, interval, -interval/4, interval/4, duration)

		assert.GreaterOrEqual(t, len(runs), 2)
		assertRunsOnDistinctMarks(t, runs)
	})

	t.Run("wall clock stepped forward by less than an interval", func(t *testing.T) {
		t.Parallel()
		runs := startIntervalTask(t, interval, interval/4, 0, duration)

		assert.GreaterOrEqual(t, len(runs), 3)
		assertRunsOnDistinctMarks(t, runs)
	})

	t.Run("wall clock stepped forward by more than an interval", func(t *testing.T) {
		t.Parallel()
		runs := startIntervalTask(t, interval, 2*interval+3*interval/4, 0, duration)

		assert.GreaterOrEqual(t, len(runs), 2)
		assertRunsOnDistinctMarks(t, runs)
	})

	t.Run("wall clock stepped back by an hour", func(t *testing.T) {
		t.Parallel()
		runs := startIntervalTask(t, interval, -time.Hour, 0, duration)

		assert.GreaterOrEqual(t, len(runs), 2, "task stalled after the wall clock stepped back")
		assertRunsOnDistinctMarks(t, runs[1:])
	})
}

func TestCreateTaskWithNonPositiveInterval(t *testing.T) {
	for _, interval := range []time.Duration{0, -time.Second} {
		assert.Panics(t, func() { CreateTask("test", func() {}, interval) })
		assert.Panics(t, func() { CreateRecurringTask("test", func() {}, interval) })
		assert.Panics(t, func() { CreateRecurringTaskFromNextIntervalTime("test", func() {}, interval) })
	}
}

func TestCancelTaskFromNextIntervalTime(t *testing.T) {
	executionCount := new(int32)
	task := CreateRecurringTaskFromNextIntervalTime("test", func() {
		atomic.AddInt32(executionCount, 1)
	}, time.Hour)

	cancelled := make(chan struct{})
	go func() {
		task.Cancel()
		close(cancelled)
	}()

	select {
	case <-cancelled:
	case <-time.After(time.Second):
		require.FailNow(t, "Cancel did not return while the task was waiting for its next mark")
	}
	assert.EqualValues(t, 0, atomic.LoadInt32(executionCount))
}
