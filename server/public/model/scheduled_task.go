// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package model

import (
	"fmt"
	"time"
)

type TaskFunc func()

type ScheduledTask struct {
	Name                 string        `json:"name"`
	Interval             time.Duration `json:"interval"`
	Recurring            bool          `json:"recurring"`
	function             func()
	cancel               chan struct{}
	cancelled            chan struct{}
	fromNextIntervalTime bool
}

func CreateTask(name string, function TaskFunc, timeToExecution time.Duration) *ScheduledTask {
	return createTask(name, function, timeToExecution, false, false, time.Now)
}

func CreateRecurringTask(name string, function TaskFunc, interval time.Duration) *ScheduledTask {
	return createTask(name, function, interval, true, false, time.Now)
}

func CreateRecurringTaskFromNextIntervalTime(name string, function TaskFunc, interval time.Duration) *ScheduledTask {
	return createTask(name, function, interval, true, true, time.Now)
}

func createTask(name string, function TaskFunc, interval time.Duration, recurring bool, fromNextIntervalTime bool, now func() time.Time) *ScheduledTask {
	if interval <= 0 {
		panic(fmt.Sprintf("scheduled task %q: non-positive interval %s", name, interval))
	}

	task := &ScheduledTask{
		Name:                 name,
		Interval:             interval,
		Recurring:            recurring,
		function:             function,
		cancel:               make(chan struct{}),
		cancelled:            make(chan struct{}),
		fromNextIntervalTime: fromNextIntervalTime,
	}

	go func() {
		defer close(task.cancelled)

		if task.fromNextIntervalTime {
			task.runAtIntervalMarks(now)
			return
		}

		ticker := time.NewTicker(interval)
		defer ticker.Stop()

		for {
			select {
			case <-ticker.C:
				function()
			case <-task.cancel:
				return
			}

			if !task.Recurring {
				break
			}
		}
	}()

	return task
}

// runAtIntervalMarks runs the task at wall-clock multiples of its interval. Timers measure
// monotonic time, which drifts from the wall clock whenever the wall clock is stepped, so every
// wait targets an absolute wall-clock mark and is re-checked against the wall clock on wake-up.
// A run therefore never starts before its mark. The wall clock is only read when a timer fires,
// so a forward step during a wait delays that run by the size of the step.
func (task *ScheduledTask) runAtIntervalMarks(now func() time.Time) {
	current := now()
	next := current.Truncate(task.Interval)
	if next.Before(current) {
		next = next.Add(task.Interval)
	}

	for {
		var ok bool
		if next, ok = task.waitForMark(next, now); !ok {
			return
		}

		task.function()

		if !task.Recurring {
			return
		}

		next = next.Add(task.Interval)
		if current := now(); !next.After(current) {
			next = current.Truncate(task.Interval).Add(task.Interval)
		}
	}
}

// waitForMark blocks until the wall clock reaches mark, returning the mark it waited for, or
// false if the task was cancelled first.
func (task *ScheduledTask) waitForMark(mark time.Time, now func() time.Time) (time.Time, bool) {
	for {
		current := now()
		wait := mark.Sub(current)
		if wait <= 0 {
			return mark, true
		}
		if wait > 2*task.Interval {
			// The wall clock stepped back past the previous mark by more than an interval; resume
			// from the next mark instead of stalling until the old one.
			mark = current.Truncate(task.Interval).Add(task.Interval)
			wait = mark.Sub(current)
		}

		timer := time.NewTimer(wait)
		select {
		case <-timer.C:
		case <-task.cancel:
			timer.Stop()
			return mark, false
		}
	}
}

func (task *ScheduledTask) Cancel() {
	close(task.cancel)
	<-task.cancelled
}

func (task *ScheduledTask) String() string {
	return fmt.Sprintf(
		"%s\nInterval: %s\nRecurring: %t\n",
		task.Name,
		task.Interval.String(),
		task.Recurring,
	)
}
