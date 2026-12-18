// Package scheduler: work the server does on its own clock rather than for a request.
package scheduler

import (
	"context"
	"log/slog"
	"time"
)

// Job does one round of work and reports how much of it there was.
type Job func(ctx context.Context, now time.Time) (int, error)

// Every runs job at once and then on each interval, until ctx ends. A failed round is
// logged and tried again on the next one.
func Every(ctx context.Context, interval time.Duration, name string, log *slog.Logger, job Job) {
	log = log.With(slog.String("job", name))
	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	for {
		count, err := job(ctx, time.Now())
		if err != nil && ctx.Err() == nil {
			log.Warn("scheduled job had failures", slog.Any("error", err))
		}
		if count > 0 {
			log.Info("scheduled job done", slog.Int("count", count))
		}

		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}
