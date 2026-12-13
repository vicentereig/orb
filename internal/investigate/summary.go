package investigate

import (
	"maps"
	"slices"
	"time"

	"github.com/vicentereig/orb/internal/orbclient"
)

// Prefer pricing units active during the requested dates. The customer's
// invoicing currency can differ from the units that price a subscription.
func pricingUnits(sub orbclient.SubscriptionEvidence, q orbclient.Query, fallback string) []string {
	if q.Currency != "" {
		return []string{q.Currency}
	}
	units := map[string]bool{}
	for _, interval := range sub.PriceIntervals {
		if interval.StartDate.Before(q.To) && (interval.EndDate == nil || interval.EndDate.After(q.From)) && interval.Price.Currency != "" {
			units[interval.Price.Currency] = true
		}
	}
	if len(units) == 0 && sub.Plan != nil && sub.Plan.Currency != "" {
		units[sub.Plan.Currency] = true
	}
	if len(units) == 0 {
		units[fallback] = true
	}
	return slices.Sorted(maps.Keys(units))
}

type invoiceSummary struct {
	ID             string     `json:"invoice_id"`
	Date           *time.Time `json:"invoice_date"`
	Status         string     `json:"status"`
	SubscriptionID string     `json:"subscription_id,omitempty"`
	Currency       string     `json:"currency"`
	Total          string     `json:"total"`
	Due            string     `json:"amount_due"`
	LineCount      int        `json:"visible_lines"`
	UsageIDs       []string   `json:"related_usage_series,omitempty"`
	LedgerIDs      []string   `json:"related_ledger_entries,omitempty"`
}

// Only associate activity by explicit metric and subscription IDs and an
// overlapping service window. A related series does not prove a billed amount.
func invoiceSummaries(s map[string]*section) []invoiceSummary {
	ledger := map[string][]string{}
	for _, r := range s["ledger"].records {
		e := r.Data.(orbclient.InvestigationLedgerEntry)
		if e.InvoiceID != nil {
			ledger[*e.InvoiceID] = append(ledger[*e.InvoiceID], e.ID)
		}
		for _, id := range e.CreatedInvoiceIDs {
			ledger[id] = append(ledger[id], e.ID)
		}
	}
	type key struct{ sub, metric string }
	usage := map[key]orbclient.SubscriptionUsageSeries{}
	for _, r := range s["usage"].records {
		u := r.Data.(orbclient.SubscriptionUsageSeries)
		usage[key{u.SubscriptionID, u.BillableMetricID}] = u
	}
	out := make([]invoiceSummary, 0, len(s["invoices"].records))
	for _, r := range s["invoices"].records {
		v := r.Data.(orbclient.InvoiceEvidence)
		item := invoiceSummary{ID: v.ID, Date: v.InvoiceDate, Status: v.Status, SubscriptionID: r.SubscriptionID, Currency: v.Currency, Total: v.Total, Due: v.AmountDue, LineCount: len(v.LineItems), LedgerIDs: slices.Compact(ledger[v.ID])}
		links := map[string]bool{}
		for _, line := range v.LineItems {
			if line.Price == nil || line.Price.BillableMetric == nil || line.StartDate == nil || line.EndDate == nil || !line.StartDate.Before(*line.EndDate) {
				continue
			}
			u := usage[key{r.SubscriptionID, line.Price.BillableMetric.ID}]
			for _, point := range u.Usage {
				if point.TimeframeStart.Before(*line.EndDate) && point.TimeframeEnd.After(*line.StartDate) {
					links[u.ID] = true
					break
				}
			}
		}
		item.UsageIDs = slices.Sorted(maps.Keys(links))
		out = append(out, item)
	}
	return out
}
