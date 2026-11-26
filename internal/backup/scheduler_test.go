package backup

import (
	"context"
	"errors"
	"testing"
	"time"
)

type fakeScheduled struct {
	started int
	running bool
	err     error
	next    time.Time
}

func (f *fakeScheduled) Start(context.Context) error {
	if f.err != nil {
		return f.err
	}
	f.started++
	f.running = true
	return nil
}

func (f *fakeScheduled) Cancel()                   { f.running = false }
func (f *fakeScheduled) Running() bool             { return f.running }
func (f *fakeScheduled) SetNextRun(next time.Time) { f.next = next }

func TestSchedulerLeaderOnly(t *testing.T) {
	service := &fakeScheduled{}
	leader := false
	scheduler, err := NewScheduler(service, func() bool { return leader }, "0 2 * * *", nil)
	if err != nil {
		t.Fatalf("NewScheduler: %v", err)
	}
	scheduler.scheduled()
	if service.started != 0 {
		t.Fatal("follower must not start a backup")
	}
	leader = true
	scheduler.scheduled()
	if service.started != 1 {
		t.Fatalf("leader started %d backups", service.started)
	}
}

func TestSchedulerBusyAndErrors(t *testing.T) {
	service := &fakeScheduled{err: ErrBusy}
	scheduler, err := NewScheduler(service, func() bool { return true }, "0 2 * * *", nil)
	if err != nil {
		t.Fatalf("NewScheduler: %v", err)
	}
	scheduler.scheduled()
	if service.started != 0 {
		t.Fatal("busy service must not be counted as started")
	}
	service.err = errors.New("boom")
	scheduler.scheduled()
	if service.started != 0 {
		t.Fatal("failing service must not be counted as started")
	}
}

func TestSchedulerRejectsInvalidSchedule(t *testing.T) {
	if _, err := NewScheduler(&fakeScheduled{}, func() bool { return true }, "not a cron", nil); err == nil {
		t.Fatal("invalid schedule must be rejected")
	}
}

func TestSchedulerSetsNextRun(t *testing.T) {
	service := &fakeScheduled{}
	scheduler, err := NewScheduler(service, func() bool { return true }, "@every 1h", nil)
	if err != nil {
		t.Fatalf("NewScheduler: %v", err)
	}
	scheduler.Start()
	defer scheduler.Stop()
	if service.next.IsZero() {
		t.Fatal("next run was not published")
	}
}
