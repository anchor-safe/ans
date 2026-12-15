package refresh

import (
	"context"
	"errors"
	"log/slog"
	"sync"
	"time"

	"github.com/anchor-safe/ans/internal/audit"
	"github.com/anchor-safe/ans/internal/store"
)

// Options configures the refresh coordinator.
type Options struct {
	Store                 store.ReferenceStore
	Argo                  Refresher
	Audit                 store.AuditStore
	Retention             audit.Retention
	Debounce              time.Duration
	Concurrency           int
	Timeout               time.Duration
	Retries               int
	Sync                  bool
	SyncTimeout           time.Duration
	ReconcileInterval     time.Duration
	DisableReconciliation bool
	LeaderCheck           func() bool
	Logger                *slog.Logger
	Now                   func() time.Time
}

type pendingApp struct {
	app    store.AppRef
	change Change
	due    time.Time
}

type job struct {
	app    store.AppRef
	change Change
}

// Coordinator maps changes to applications, debounces them and calls Argo.
type Coordinator struct {
	opts Options

	changes chan Change
	wake    chan struct{}
	jobs    chan job

	mu      sync.Mutex
	pending map[string]pendingApp
	started bool
	ctx     context.Context
	cancel  context.CancelFunc
	wg      sync.WaitGroup
	once    sync.Once

	leaderPoll time.Duration
}

// New returns a coordinator. Start must be called before Enqueue has effect.
func New(opts Options) *Coordinator {
	if opts.Debounce <= 0 {
		opts.Debounce = 10 * time.Second
	}
	if opts.Concurrency <= 0 {
		opts.Concurrency = 4
	}
	if opts.Timeout <= 0 {
		opts.Timeout = 30 * time.Second
	}
	if opts.SyncTimeout <= 0 {
		opts.SyncTimeout = 5 * time.Minute
	}
	if opts.Retries < 0 {
		opts.Retries = 0
	}
	if opts.ReconcileInterval <= 0 {
		opts.ReconcileInterval = 100 * time.Millisecond
	}
	if opts.Logger == nil {
		opts.Logger = slog.New(slog.NewTextHandler(discardWriter{}, nil))
	}
	if opts.Now == nil {
		opts.Now = time.Now
	}
	return &Coordinator{
		opts:       opts,
		changes:    make(chan Change, 256),
		wake:       make(chan struct{}, 1),
		jobs:       make(chan job, opts.Concurrency*2),
		pending:    map[string]pendingApp{},
		leaderPoll: time.Second,
	}
}

type discardWriter struct{}

func (discardWriter) Write(p []byte) (int, error) { return len(p), nil }

// Start launches the dispatcher, scheduler, workers and startup reconciliation.
func (c *Coordinator) Start(ctx context.Context) {
	c.mu.Lock()
	if c.started {
		c.mu.Unlock()
		return
	}
	c.ctx, c.cancel = context.WithCancel(ctx)
	c.started = true
	c.mu.Unlock()

	workers := 2 + c.opts.Concurrency
	if !c.opts.DisableReconciliation {
		workers++
	}
	c.wg.Add(workers)
	go c.dispatchLoop()
	go c.scheduleLoop()
	for i := 0; i < c.opts.Concurrency; i++ {
		go c.worker()
	}
	if !c.opts.DisableReconciliation {
		go c.reconcile()
	}
}

// Close stops workers and waits for in-flight refreshes to finish.
func (c *Coordinator) Close() {
	c.once.Do(func() {
		c.mu.Lock()
		cancel := c.cancel
		c.mu.Unlock()
		if cancel != nil {
			cancel()
		}
		c.wg.Wait()
	})
}

// Enqueue records a committed change. It is non-blocking when the bounded
// channel is full; the refresh is best-effort and never holds the write path.
func (c *Coordinator) Enqueue(change Change) {
	c.mu.Lock()
	ctx := c.ctx
	c.mu.Unlock()
	if ctx == nil {
		return
	}
	select {
	case c.changes <- change:
	case <-ctx.Done():
	default:
		c.opts.Logger.Warn("refresh queue is full; dropping change", "kind", change.Kind, "project", change.Project, "secret", change.Secret, "field", change.Field)
	}
}

func (c *Coordinator) dispatchLoop() {
	defer c.wg.Done()
	for {
		select {
		case <-c.ctx.Done():
			return
		case change := <-c.changes:
			apps, err := c.appsFor(change)
			if err != nil {
				c.opts.Logger.Error("resolve refresh targets", "error", err, "kind", change.Kind)
				continue
			}
			for _, app := range apps {
				c.schedule(app, change, c.opts.Debounce)
			}
		}
	}
}

func (c *Coordinator) appsFor(change Change) ([]store.AppRef, error) {
	if c.opts.Store == nil {
		return nil, errors.New("reference store is not configured")
	}
	switch change.Kind {
	case KindFieldSet, KindFieldDelete:
		return c.opts.Store.AppsForField(c.ctx, change.Project, change.Env, change.Secret, change.Field)
	case KindSecretChange, KindSecretDelete:
		return c.opts.Store.AppsForSecret(c.ctx, change.Project, change.Env, change.Secret)
	case KindEnvDelete:
		return c.opts.Store.AppsForEnv(c.ctx, change.Project, change.Env)
	case KindProjectDelete:
		return c.opts.Store.AppsForProject(c.ctx, change.Project)
	default:
		return nil, nil
	}
}

func (c *Coordinator) schedule(app store.AppRef, change Change, delay time.Duration) {
	now := c.opts.Now()
	c.mu.Lock()
	key := app.Key()
	if current, ok := c.pending[key]; ok {
		current.app = app
		current.change = change
		current.due = now.Add(delay)
		c.pending[key] = current
	} else {
		c.pending[key] = pendingApp{app: app, change: change, due: now.Add(delay)}
	}
	c.mu.Unlock()
	select {
	case c.wake <- struct{}{}:
	default:
	}
}

func (c *Coordinator) scheduleLoop() {
	defer c.wg.Done()
	timer := time.NewTimer(time.Hour)
	defer timer.Stop()
	for {
		delay := c.nextDelay()
		if delay < 0 {
			select {
			case <-c.ctx.Done():
				return
			case <-c.wake:
				continue
			}
		}
		if delay <= 0 {
			c.releaseDue()
			continue
		}
		if !timer.Stop() {
			select {
			case <-timer.C:
			default:
			}
		}
		timer.Reset(delay)
		select {
		case <-c.ctx.Done():
			return
		case <-c.wake:
		case <-timer.C:
		}
	}
}

func (c *Coordinator) nextDelay() time.Duration {
	c.mu.Lock()
	defer c.mu.Unlock()
	if len(c.pending) == 0 {
		return -1
	}
	now := c.opts.Now()
	var next time.Duration
	for _, item := range c.pending {
		delay := item.due.Sub(now)
		if delay < 0 {
			delay = 0
		}
		if next == 0 || delay < next {
			next = delay
		}
	}
	return next
}

func (c *Coordinator) releaseDue() {
	now := c.opts.Now()
	c.mu.Lock()
	due := make([]job, 0)
	for key, item := range c.pending {
		if !item.due.After(now) {
			due = append(due, job{app: item.app, change: item.change})
			delete(c.pending, key)
		}
	}
	c.mu.Unlock()
	for _, item := range due {
		select {
		case c.jobs <- item:
		case <-c.ctx.Done():
			return
		}
	}
}

func (c *Coordinator) worker() {
	defer c.wg.Done()
	for {
		select {
		case <-c.ctx.Done():
			return
		case item := <-c.jobs:
			c.refresh(item.app, item.change)
		}
	}
}

func (c *Coordinator) refresh(app store.AppRef, change Change) {
	if c.opts.LeaderCheck != nil && !c.opts.LeaderCheck() {
		c.opts.Logger.Debug("skipping refresh on a non-leader", "application", app.AppName)
		return
	}
	// Hard refresh first: Argo CD caches rendered manifests by Git revision,
	// while the ans plugin reads values from the backend. NoCache=true on the
	// hard refresh forces a fresh render and refreshes Argo's manifest cache
	// before sync reads it.
	start := c.opts.Now()
	err := c.refreshOnce(app)
	if err != nil {
		c.opts.Logger.Warn("argo refresh failed", "application", app.AppName, "namespace", app.AppNamespace, "error", err)
		c.emitAudit(app, change, "argo_refresh", "error", c.opts.Now().Sub(start))
		return
	}
	if !c.opts.Sync || change.Kind == KindReconcile {
		c.emitAudit(app, change, "argo_refresh", "allow", c.opts.Now().Sub(start))
		return
	}
	syncStart := c.opts.Now()
	syncErr := c.syncOnce(app)
	syncDecision := "allow"
	if syncErr != nil {
		syncDecision = "error"
		c.opts.Logger.Warn("argo sync failed", "application", app.AppName, "namespace", app.AppNamespace, "error", syncErr)
	}
	c.emitAudit(app, change, "argo_sync", syncDecision, c.opts.Now().Sub(syncStart))
	// Refresh once more after the operation finishes so the Application
	// comparison/status reflects the applied Secret.
	finalStart := c.opts.Now()
	finalErr := c.refreshOnce(app)
	finalDecision := "allow"
	if finalErr != nil {
		finalDecision = "error"
		c.opts.Logger.Warn("argo refresh failed", "application", app.AppName, "namespace", app.AppNamespace, "error", finalErr)
	}
	c.emitAudit(app, change, "argo_refresh", finalDecision, c.opts.Now().Sub(finalStart))
}

func (c *Coordinator) refreshOnce(app store.AppRef) error {
	var err error
	for attempt := 0; attempt <= c.opts.Retries; attempt++ {
		if c.opts.Argo == nil {
			err = errors.New("argo refresher is not configured")
			break
		}
		ctx, cancel := context.WithTimeout(c.ctx, c.opts.Timeout)
		err = c.opts.Argo.Refresh(ctx, app)
		cancel()
		if err == nil {
			break
		}
		var appErr *RefreshError
		if errors.As(err, &appErr) {
			break
		}
		var status *StatusError
		if errors.As(err, &status) {
			if status.Status == 404 {
				if c.opts.Store != nil {
					_ = c.opts.Store.DeleteAppRefs(c.ctx, app.Key())
				}
				break
			}
			if status.Status < 500 {
				break
			}
		}
		if attempt == c.opts.Retries {
			break
		}
		if !c.waitRetry(attempt) {
			return c.ctx.Err()
		}
	}
	return err
}

func (c *Coordinator) syncOnce(app store.AppRef) error {
	syncer, ok := c.opts.Argo.(Syncer)
	if !ok {
		return errors.New("argo syncer is not configured")
	}
	var err error
	for attempt := 0; attempt <= c.opts.Retries; attempt++ {
		ctx, cancel := context.WithTimeout(c.ctx, c.opts.SyncTimeout)
		err = syncer.Sync(ctx, app)
		cancel()
		if err == nil {
			break
		}
		if isOperationInProgress(err) {
			c.opts.Logger.Info("argo sync already in progress", "application", app.AppName, "namespace", app.AppNamespace)
			return nil
		}
		if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
			break
		}
		var syncErr *SyncError
		if errors.As(err, &syncErr) {
			break
		}
		var status *StatusError
		if errors.As(err, &status) && status.Status < 500 {
			break
		}
		if attempt == c.opts.Retries {
			break
		}
		if !c.waitRetry(attempt) {
			return c.ctx.Err()
		}
	}
	return err
}

func (c *Coordinator) waitRetry(attempt int) bool {
	backoff := time.Duration(1<<attempt) * time.Second
	if backoff > 30*time.Second {
		backoff = 30 * time.Second
	}
	select {
	case <-c.ctx.Done():
		return false
	case <-time.After(backoff):
		return true
	}
}

func (c *Coordinator) reconcile() {
	defer c.wg.Done()
	if c.opts.Store == nil {
		return
	}
	reconciled := false
	for {
		if c.ctx.Err() != nil {
			return
		}
		if c.opts.LeaderCheck != nil && !c.opts.LeaderCheck() {
			// A new leader performs a fresh pass, so indexed apps that were
			// missed while this node was a follower are refreshed after failover.
			reconciled = false
			if !c.waitReconcile(c.leaderPoll) {
				return
			}
			continue
		}
		if reconciled {
			if !c.waitReconcile(c.leaderPoll) {
				return
			}
			continue
		}
		apps, err := c.opts.Store.ListAppRefs(c.ctx)
		if err != nil {
			c.opts.Logger.Warn("reconciliation is waiting for the store", "error", err)
			if !c.waitReconcile(2 * c.leaderPoll) {
				return
			}
			continue
		}
		for index, app := range apps {
			c.schedule(app, Change{Kind: KindReconcile}, time.Duration(index)*c.opts.ReconcileInterval)
		}
		reconciled = true
	}
}

func (c *Coordinator) waitReconcile(delay time.Duration) bool {
	timer := time.NewTimer(delay)
	defer timer.Stop()
	select {
	case <-c.ctx.Done():
		return false
	case <-timer.C:
		return true
	}
}
