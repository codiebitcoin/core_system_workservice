package apply

import (
	"context"
	"github.com/friddle-self-recursive-agent/core_system_workservice/internal/repository"
)

type SystemObserver func(context.Context, *repository.Object, int64, string) string
type changePlanKey struct{}

// WithChangePlan marks a write whose parent plan owns the event and receipt.
// The client-supplied field manager is never used as an authorization flag.
func WithChangePlan(ctx context.Context) context.Context {
	return context.WithValue(ctx, changePlanKey{}, true)
}
func (e *Engine) SetSystemObserver(fn SystemObserver) {
	e.observerMu.Lock()
	defer e.observerMu.Unlock()
	e.observer = fn
}
func (e *Engine) ObserveSystem(ctx context.Context, o *repository.Object, rv int64, action string) string {
	if action == "noop" || action == "dry-run" || ctx.Value(changePlanKey{}) != nil {
		return ""
	}
	e.observerMu.RLock()
	fn := e.observer
	e.observerMu.RUnlock()
	if fn == nil {
		return ""
	}
	return fn(ctx, o, rv, action)
}
