package orbclient

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"sync"
	"time"
)

// InvestigationBudget counts transport attempts, including the SDK's own retries.
// A separate instance is used for each report.
type InvestigationBudget struct {
	mu            sync.Mutex
	attempts      int
	nextAnalytics time.Time
	cancel        context.CancelCauseFunc
}

const MaxAttempts = 50

var ErrBudget = errors.New("investigation request budget exhausted")

func NewInvestigationClient(key, baseURL string, cancel context.CancelCauseFunc) (*Client, *InvestigationBudget) {
	b := &InvestigationBudget{cancel: cancel}
	return newClient(key, baseURL, b), b
}

func (b *InvestigationBudget) Attempts() int {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.attempts
}

func (b *InvestigationBudget) RoundTrip(req *http.Request) (*http.Response, error) {
	b.mu.Lock()
	if b.attempts >= MaxAttempts {
		b.mu.Unlock()
		b.cancel(ErrBudget)
		return nil, ErrBudget
	}
	// Reserve one analytics start per second across both usage and costs.
	path := req.URL.Path
	if strings.HasSuffix(path, "/usage") || strings.HasSuffix(path, "/costs") {
		start := time.Now()
		if start.Before(b.nextAnalytics) {
			start = b.nextAnalytics
		}
		b.nextAnalytics = start.Add(time.Second)
		if wait := time.Until(start); wait > 0 {
			b.mu.Unlock()
			select {
			case <-req.Context().Done():
				return nil, req.Context().Err()
			case <-time.After(wait):
			}
			b.mu.Lock()
		}
	}
	if err := req.Context().Err(); err != nil {
		b.mu.Unlock()
		return nil, err
	}
	if b.attempts >= MaxAttempts {
		b.mu.Unlock()
		b.cancel(ErrBudget)
		return nil, ErrBudget
	}
	b.attempts++
	b.mu.Unlock()
	return http.DefaultTransport.RoundTrip(req)
}
