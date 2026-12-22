// Package report routes application diagnostics to the configured logging adapter.
package report

import (
	"context"
	"log/slog"
	"sync/atomic"
)

type Reporter func(context.Context, string, string, error)

var sink atomic.Pointer[Reporter]

func SetReporter(fn Reporter) { sink.Store(&fn) }

func Failure(ctx context.Context, component, operation string, err error) {
	if err == nil {
		return
	}
	if fn := sink.Load(); fn != nil {
		(*fn)(ctx, component, operation, err)
		return
	}
	slog.ErrorContext(ctx, operation, "component", component, "error", err)
}

// IndexError reports a secondary failure after the primary write has committed.
// Returning it to the caller would encourage a duplicate write.
func IndexError(ctx context.Context, err error) {
	Failure(ctx, "search", "synchronize index", err)
}
