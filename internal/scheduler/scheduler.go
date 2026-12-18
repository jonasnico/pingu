package scheduler

import (
	"context"
	"log/slog"
	"sync"
	"time"

	"webwatcher/internal/checker"
	"webwatcher/internal/monitor"
	"webwatcher/internal/notifier"
	"webwatcher/internal/store"
)

type Scheduler struct {
	store    *store.Store
	checker  *checker.Checker
	notifier notifier.Notifier
	logger   *slog.Logger
	workers  int
	tick     time.Duration
}

func New(st *store.Store, ch *checker.Checker, n notifier.Notifier, logger *slog.Logger, workers int, tick time.Duration) *Scheduler {
	if workers < 1 {
		workers = 4
	}
	if tick <= 0 {
		tick = 5 * time.Second
	}
	return &Scheduler{
		store:    st,
		checker:  ch,
		notifier: n,
		logger:   logger,
		workers:  workers,
		tick:     tick,
	}
}

func (s *Scheduler) Run(ctx context.Context) {
	jobs := make(chan monitor.Monitor, s.workers*2)

	var wg sync.WaitGroup
	for range s.workers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for m := range jobs {
				if _, err := s.CheckMonitor(ctx, m); err != nil {
					s.logger.Error("check monitor failed", "monitor_id", m.ID, "err", err)
				}
			}
		}()
	}

	ticker := time.NewTicker(s.tick)
	defer ticker.Stop()

	s.enqueueDue(ctx, jobs)

	for {
		select {
		case <-ctx.Done():
			close(jobs)
			wg.Wait()
			return
		case <-ticker.C:
			s.enqueueDue(ctx, jobs)
		}
	}
}

func (s *Scheduler) enqueueDue(ctx context.Context, jobs chan<- monitor.Monitor) {
	due, err := s.store.DueMonitors(ctx, time.Now())
	if err != nil {
		s.logger.Error("query due monitors failed", "err", err)
		return
	}
	for _, m := range due {
		select {
		case jobs <- m:
		case <-ctx.Done():
			return
		}
	}
}

// CheckMonitor runs a single check, persists the result, and notifies on state changes.
func (s *Scheduler) CheckMonitor(ctx context.Context, m monitor.Monitor) (monitor.Monitor, error) {
	checkCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()

	prevState := m.LastState
	prevValue := m.LastValue
	res := s.checker.Check(checkCtx, m)

	updated, err := s.store.RecordCheck(ctx, m, res)
	if err != nil {
		return m, err
	}

	if shouldNotify(m.CheckType, prevState, updated.LastState, prevValue, updated.LastValue, res.Error) {
		if err := s.notifier.Send(ctx, updated, prevState, res); err != nil {
			s.logger.Error("send notification failed", "monitor_id", m.ID, "err", err)
		}
	}

	return updated, nil
}

func shouldNotify(checkType monitor.CheckType, prevState, nextState monitor.State, prevValue, nextValue, errMsg string) bool {
	if errMsg != "" && checkType != monitor.CheckUptime {
		return false
	}
	if checkType == monitor.CheckRSSKeyword {
		return nextState == monitor.StateAlert && (prevState != monitor.StateAlert || nextValue != prevValue)
	}
	if checkType == monitor.CheckPriceMove {
		return nextState == monitor.StateAlert && prevState != monitor.StateAlert
	}
	return nextState != prevState && !(prevState == monitor.StateUnknown && nextState == monitor.StateOK)
}
