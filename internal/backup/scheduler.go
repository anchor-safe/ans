package backup

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"github.com/robfig/cron/v3"
)

// ScheduledService is the subset of the backup service used by the scheduler.
type ScheduledService interface {
	Start(ctx context.Context) error
	Cancel()
	Running() bool
	SetNextRun(next time.Time)
}

// Scheduler runs backups on the Raft leader only.
type Scheduler struct {
	service ScheduledService
	leader  func() bool
	logger  *slog.Logger
	cron    *cron.Cron
	entry   cron.EntryID
}

// NewScheduler parses a standard five-field cron expression in UTC.
func NewScheduler(service ScheduledService, leader func() bool, schedule string, logger *slog.Logger) (*Scheduler, error) {
	if service == nil {
		return nil, errors.New("backup scheduler: service is required")
	}
	if leader == nil {
		return nil, errors.New("backup scheduler: leader check is required")
	}
	if logger == nil {
		logger = slog.Default()
	}
	s := &Scheduler{
		service: service,
		leader:  leader,
		logger:  logger,
		cron:    cron.New(cron.WithLocation(time.UTC)),
	}
	id, err := s.cron.AddFunc(schedule, s.scheduled)
	if err != nil {
		return nil, err
	}
	s.entry = id
	return s, nil
}

// Start begins the schedule.
func (s *Scheduler) Start() {
	s.cron.Start()
	s.updateNext()
}

// Stop stops the schedule and returns the context that completes when running
// jobs finish.
func (s *Scheduler) Stop() context.Context { return s.cron.Stop() }

func (s *Scheduler) scheduled() {
	defer s.updateNext()
	if !s.leader() {
		s.logger.Debug("backup skipped: not the leader")
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	if err := s.service.Start(ctx); err != nil {
		cancel()
		if !errors.Is(err, ErrBusy) {
			s.logger.Warn("scheduled backup failed to start", "error", err)
		}
		return
	}
	go s.watchLeader(ctx, cancel)
}

func (s *Scheduler) watchLeader(ctx context.Context, cancel context.CancelFunc) {
	defer cancel()
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			if !s.leader() {
				s.logger.Warn("aborting backup after leadership loss")
				s.service.Cancel()
				return
			}
			if !s.service.Running() {
				return
			}
		}
	}
}

func (s *Scheduler) updateNext() {
	entry := s.cron.Entry(s.entry)
	if !entry.Next.IsZero() {
		s.service.SetNextRun(entry.Next)
	}
}
