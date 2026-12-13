package investigate

import (
	"cmp"
	"context"
	"errors"
	"slices"
	"strconv"

	orb "github.com/orbcorp/orb-go"
	"github.com/vicentereig/orb/internal/orbclient"
)

type fetchPage func(context.Context, orbclient.Query) (orbclient.Records, error)

type issue struct {
	Currency       string `json:"currency,omitempty"`
	Reason         string `json:"reason"`
	SubscriptionID string `json:"subscription_id,omitempty"`
}

type section struct {
	Scope   string  `json:"scope"`
	State   string  `json:"state"`
	Count   int     `json:"count"`
	Issues  []issue `json:"issues,omitempty"`
	Items   []any   `json:"items"`
	records []orbclient.Record
	pages   int
}

func (s *section) gap(reason, sub string) {
	s.addIssue(issue{Reason: reason, SubscriptionID: sub})
}

func (s *section) addIssue(item issue) {
	if !slices.Contains(s.Issues, item) {
		s.Issues = append(s.Issues, item)
	}
}

func (s *section) finish() {
	slices.SortStableFunc(s.records, func(a, b orbclient.Record) int {
		if d := a.At.Compare(b.At); d != 0 {
			return d
		}
		if d := cmp.Compare(a.SubscriptionID, b.SubscriptionID); d != 0 {
			return d
		}
		return cmp.Compare(a.ID, b.ID)
	})
	s.Items = make([]any, 0, len(s.records))
	for _, r := range s.records {
		s.Items = append(s.Items, r.Data)
	}
	s.Count = len(s.Items)
	switch {
	case len(s.Issues) > 0 && s.pages == 0:
		s.State = "unavailable"
	case len(s.Issues) > 0:
		s.State = "partial"
	case s.pages == 0:
		s.State = "skipped"
	default:
		s.State = "complete"
	}
}

func reason(ctx context.Context, err error) string {
	var api *orb.Error
	switch {
	case errors.Is(err, orbclient.ErrOwnership):
		return "ownership_mismatch"
	case errors.As(err, &api) && api.StatusCode == 401:
		return "authentication_failed"
	case errors.Is(context.Cause(ctx), orbclient.ErrBudget):
		return "request_budget"
	case errors.Is(ctx.Err(), context.DeadlineExceeded):
		return "deadline"
	case ctx.Err() != nil:
		return "canceled"
	case errors.As(err, &api):
		return "http_" + strconv.Itoa(api.StatusCode)
	default:
		return "invalid_or_failed_response"
	}
}

// collect retains successfully read pages even if the next page fails. Each
// collection has an independent cursor chain. Alerts can share IDs across chains.
func (r *report) collect(s *section, q orbclient.Query, fetch fetchPage) {
	if r.fatal != "" {
		return
	}
	gap := func(code string) {
		s.addIssue(issue{Reason: code, SubscriptionID: q.SubscriptionID, Currency: q.Currency})
	}
	cursors := map[string]bool{}
	seen := map[string]bool{}
	for _, v := range s.records {
		seen[v.ID] = true
	}
	for page := 1; ; page++ {
		if r.ctx.Err() != nil {
			gap(reason(r.ctx, r.ctx.Err()))
			return
		}
		batch, err := fetch(r.ctx, q)
		if err != nil {
			code := reason(r.ctx, err)
			if code == "authentication_failed" || code == "ownership_mismatch" {
				r.fatal = code
			}
			gap(code)
			return
		}
		s.pages++
		for _, v := range batch.Items {
			if v.ID == "" {
				gap("missing_id")
				continue
			}
			if seen[v.ID] {
				continue
			}
			seen[v.ID] = true
			s.records = append(s.records, v)
		}
		if !batch.HasMore {
			return
		}
		if batch.NextCursor == "" || cursors[batch.NextCursor] {
			gap("invalid_cursor")
			return
		}
		if page >= r.maxPages {
			gap("page_limit")
			return
		}
		q.Cursor = batch.NextCursor
		cursors[q.Cursor] = true
	}
}
