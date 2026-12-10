package refresh

import (
	"time"

	"github.com/anchor-safe/ans/internal/audit"
	"github.com/anchor-safe/ans/internal/store"
)

func (c *Coordinator) emitAudit(app store.AppRef, change Change, decision string, duration time.Duration) {
	if c.opts.Audit == nil {
		return
	}
	event := audit.Event{
		Time:         c.opts.Now().UTC().Format(time.RFC3339Nano),
		Op:           "argo_refresh",
		Application:  app.AppName,
		AppNamespace: app.AppNamespace,
		Project:      change.Project,
		Env:          change.Env,
		Secret:       change.Secret,
		Field:        change.Field,
		Decision:     decision,
		Caller:       change.Actor,
		CallerID:     change.CallerID,
		RequestID:    change.RequestID,
		DurationMS:   duration.Milliseconds(),
	}
	if err := c.opts.Audit.AppendAudit(c.ctx, []audit.Event{event}, c.opts.Retention); err != nil {
		c.opts.Logger.Error("append refresh audit", "error", err, "application", app.AppName)
	}
}
