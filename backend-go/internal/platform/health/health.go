// Package health answers whether the process runs and whether it can serve.
package health

import (
	"context"
	"log/slog"
	"net/http"
	"sync"
	"time"

	"starterkit/internal/platform/httpx"
)

// Check is one thing the application depends on.
type Check struct {
	Name string
	Run  func(context.Context) error
}

// Report is the answer of both addresses.
type Report struct {
	Status string            `json:"status"`
	Checks map[string]string `json:"checks,omitempty"`
}

const (
	ok          = "ok"
	unavailable = "unavailable"
)

// Live answers as long as the process can answer at all.
func Live(w http.ResponseWriter, _ *http.Request) { httpx.JSON(w, http.StatusOK, Report{Status: ok}) }

// Ready runs every check. Reasons are logged, not sent: the address is open to anyone.
func Ready(logger *slog.Logger, timeout time.Duration, checks ...Check) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), timeout)
		defer cancel()

		report := Report{Status: ok, Checks: make(map[string]string, len(checks))}
		var lock sync.Mutex
		var wait sync.WaitGroup
		for _, check := range checks {
			wait.Go(func() {
				err := check.Run(ctx)
				lock.Lock()
				defer lock.Unlock()
				report.Checks[check.Name] = ok
				if err != nil {
					report.Checks[check.Name] = unavailable
					report.Status = unavailable
					logger.WarnContext(r.Context(), "not ready", "check", check.Name, "error", err.Error())
				}
			})
		}
		wait.Wait()

		status := http.StatusOK
		if report.Status != ok {
			status = http.StatusServiceUnavailable
		}
		httpx.JSON(w, status, report)
	}
}
