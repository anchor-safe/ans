package api

import (
	"context"

	"github.com/anchor-safe/ans/internal/model"
	"github.com/anchor-safe/ans/internal/refresh"
)

// notifyChange enqueues a committed, value-free write event for refresh
// targeting. It never blocks or fails the write path.
func (s *Server) notifyChange(ctx context.Context, change refresh.Change) {
	if s.refresh == nil {
		return
	}
	principal := principalFrom(ctx)
	change.Actor = principal.Name
	change.CallerID = principal.ID
	change.RequestID = requestIDFrom(ctx)
	change.At = s.now().UTC()
	s.refresh.Enqueue(change)
}

func sameFields(old map[string]model.FieldEntry, next map[string]string) bool {
	if len(old) != len(next) {
		return false
	}
	for name, value := range next {
		entry, ok := old[name]
		if !ok || entry.Value != value {
			return false
		}
	}
	return true
}
