package orbclient

import (
	"context"
	"encoding/json"
	"errors"
	"net/url"
	"time"

	orbsdk "github.com/orbcorp/orb-go"
	"github.com/orbcorp/orb-go/option"

	"github.com/vicentereig/orb/internal/app"
)

type investigationCredit struct {
	ID                    string       `json:"id"`
	Status                string       `json:"status"`
	Source                string       `json:"credit_block_source"`
	Currency              *string      `json:"currency"`
	Balance               *json.Number `json:"balance"`
	MaximumInitialBalance *json.Number `json:"maximum_initial_balance"`
	PerUnitCostBasis      *string      `json:"per_unit_cost_basis"`
	EffectiveDate         *time.Time   `json:"effective_date"`
	ExpiryDate            *time.Time   `json:"expiry_date"`
	CommitmentID          *string      `json:"credit_commitment_id"`
	SubscriptionID        *string      `json:"subscription_id"`
	AllocationItemID      *string      `json:"allocation_item_id"`
}

func (c *Client) InvestigateCredits(ctx context.Context, q Query) (Records, error) {
	params := customerCreditParams(app.CustomerCreditsParams{
		Limit: q.Limit, Cursor: q.Cursor, Currency: q.Currency, IncludeAllBlocks: true,
	})
	page, err := c.orb.Customers.Credits.List(ctx, url.PathEscape(q.CustomerID), params)
	out, err := investigationPage(page, err)
	if err != nil {
		return Records{}, err
	}
	for _, b := range page.Data {
		// Only allocated blocks carry a currency in the response. For the
		// others use the explicit pricing unit of this single-unit request.
		currency := optionalField(b.CreditAllocation.Currency, b.CreditAllocation.JSON.Currency)
		if currency == nil && q.Currency != "" {
			currency = &q.Currency
		}
		commitment := b.CreditCommitment
		data := investigationCredit{
			ID: b.ID, Status: string(b.Status), Source: string(b.CreditBlockSource),
			Currency:              currency,
			Balance:               exactNumber(b.JSON.Balance.Raw()),
			MaximumInitialBalance: exactNumber(b.JSON.MaximumInitialBalance.Raw()),
			PerUnitCostBasis:      optionalField(b.PerUnitCostBasis, b.JSON.PerUnitCostBasis),
			EffectiveDate:         optionalField(b.EffectiveDate, b.JSON.EffectiveDate),
			ExpiryDate:            optionalField(b.ExpiryDate, b.JSON.ExpiryDate),
			CommitmentID:          optionalField(commitment.ID, commitment.JSON.ID),
			SubscriptionID:        optionalField(commitment.SubscriptionID, commitment.JSON.SubscriptionID),
			AllocationItemID:      optionalField(b.CreditAllocation.ItemID, b.CreditAllocation.JSON.ItemID),
		}
		out.Items = append(out.Items, Record{ID: b.ID, At: b.EffectiveDate, SubscriptionID: commitment.SubscriptionID, Data: data})
	}
	return out, nil
}

type InvestigationLedgerEntry struct {
	ID                 string       `json:"id"`
	CreatedAt          time.Time    `json:"created_at"`
	EntryType          string       `json:"entry_type"`
	EntryStatus        string       `json:"entry_status"`
	Currency           string       `json:"currency"`
	Amount             *json.Number `json:"amount"`
	StartingBalance    *json.Number `json:"starting_balance"`
	EndingBalance      *json.Number `json:"ending_balance"`
	CreditBlockID      *string      `json:"credit_block_id"`
	PriceID            *string      `json:"price_id"`
	InvoiceID          *string      `json:"invoice_id"`
	CreatedInvoiceIDs  []string     `json:"created_invoice_ids"`
	NewBlockExpiryDate *time.Time   `json:"new_block_expiry_date"`
}

func (c *Client) InvestigateLedger(ctx context.Context, q Query) (Records, error) {
	params := customerCreditLedgerParams(app.CustomerCreditLedgerParams{
		Limit: q.Limit, Cursor: q.Cursor, Currency: q.Currency,
	})
	// The SDK's date-time query encoder drops fractional seconds.
	page, err := c.orb.Customers.Credits.Ledger.List(ctx, url.PathEscape(q.CustomerID), params,
		option.WithQuery("created_at[gte]", q.From.UTC().Format(time.RFC3339Nano)),
		option.WithQuery("created_at[lt]", q.To.UTC().Format(time.RFC3339Nano)))
	out, err := investigationPage(page, err)
	if err != nil {
		return Records{}, err
	}
	for _, entry := range page.Data {
		if entry.Customer.ID != "" && entry.Customer.ID != q.CustomerID {
			return Records{}, errors.New("ledger customer mismatch")
		}
		data := InvestigationLedgerEntry{
			ID: entry.ID, CreatedAt: entry.CreatedAt, Currency: entry.Currency,
			EntryType: string(entry.EntryType), EntryStatus: string(entry.EntryStatus),
			Amount:             exactNumber(entry.JSON.Amount.Raw()),
			StartingBalance:    exactNumber(entry.JSON.StartingBalance.Raw()),
			EndingBalance:      exactNumber(entry.JSON.EndingBalance.Raw()),
			CreditBlockID:      optionalField(entry.CreditBlock.ID, entry.CreditBlock.JSON.ID),
			PriceID:            optionalField(entry.PriceID, entry.JSON.PriceID),
			InvoiceID:          optionalField(entry.InvoiceID, entry.JSON.InvoiceID),
			NewBlockExpiryDate: optionalField(entry.NewBlockExpiryDate, entry.JSON.NewBlockExpiryDate),
		}
		// Increment-created invoices are distinct from a decrement's invoice_id.
		if inc, ok := entry.AsUnion().(orbsdk.IncrementLedgerEntry); ok && !inc.JSON.CreatedInvoices.IsNull() {
			data.CreatedInvoiceIDs = make([]string, 0, len(inc.CreatedInvoices))
			for _, invoice := range inc.CreatedInvoices {
				if invoice.ID != "" {
					data.CreatedInvoiceIDs = append(data.CreatedInvoiceIDs, invoice.ID)
				}
			}
		}
		out.Items = append(out.Items, Record{ID: entry.ID, At: entry.CreatedAt, Data: data})
	}
	return out, nil
}

type investigationAlert struct {
	ID             string                   `json:"id"`
	CreatedAt      time.Time                `json:"created_at"`
	Type           string                   `json:"type"`
	Enabled        *bool                    `json:"enabled"`
	Currency       *string                  `json:"currency"`
	SubscriptionID *string                  `json:"subscription_id"`
	MetricID       *string                  `json:"metric_id"`
	PlanID         *string                  `json:"plan_id"`
	Thresholds     []investigationThreshold `json:"thresholds"`
}

type investigationThreshold struct {
	Value *json.Number `json:"value"`
}

func (c *Client) InvestigateAlerts(ctx context.Context, q Query) (Records, error) {
	params := app.AlertListParams{Limit: q.Limit, Cursor: q.Cursor}
	if q.SubscriptionID != "" {
		params.SubscriptionID = q.SubscriptionID
	} else if q.CustomerID != "" {
		params.CustomerID = q.CustomerID
	} else {
		return Records{}, errors.New("missing customer or subscription ID for alerts")
	}
	page, err := c.orb.Alerts.List(ctx, alertListParams(params))
	out, err := investigationPage(page, err)
	if err != nil {
		return Records{}, err
	}
	for _, a := range page.Data {
		if (q.CustomerID != "" && a.Customer.ID != "" && a.Customer.ID != q.CustomerID) ||
			(q.SubscriptionID != "" && a.Subscription.ID != "" && a.Subscription.ID != q.SubscriptionID) {
			return Records{}, errors.New("alert scope mismatch")
		}
		data := investigationAlert{
			ID: a.ID, CreatedAt: a.CreatedAt, Type: string(a.Type),
			Enabled:        optionalField(a.Enabled, a.JSON.Enabled),
			Currency:       optionalField(a.Currency, a.JSON.Currency),
			SubscriptionID: optionalField(a.Subscription.ID, a.Subscription.JSON.ID),
			MetricID:       optionalField(a.Metric.ID, a.Metric.JSON.ID),
			PlanID:         optionalField(a.Plan.ID, a.Plan.JSON.ID),
		}
		if !a.JSON.Thresholds.IsNull() {
			data.Thresholds = make([]investigationThreshold, len(a.Thresholds))
			for i, threshold := range a.Thresholds {
				data.Thresholds[i].Value = exactNumber(threshold.JSON.Value.Raw())
			}
		}
		out.Items = append(out.Items, Record{ID: a.ID, At: a.CreatedAt, SubscriptionID: a.Subscription.ID, Data: data})
	}
	return out, nil
}

type investigationBackfill struct {
	ID                    string     `json:"id"`
	CustomerID            string     `json:"customer_id"`
	Status                string     `json:"status"`
	CreatedAt             time.Time  `json:"created_at"`
	TimeframeStart        time.Time  `json:"timeframe_start"`
	TimeframeEnd          time.Time  `json:"timeframe_end"`
	CloseTime             *time.Time `json:"close_time"`
	RevertedAt            *time.Time `json:"reverted_at"`
	EventsIngested        *int64     `json:"events_ingested"`
	ReplaceExistingEvents *bool      `json:"replace_existing_events"`
}

func (c *Client) InvestigateBackfills(ctx context.Context, q Query) (Records, error) {
	if q.CustomerID == "" {
		return Records{}, errors.New("missing customer ID for backfills")
	}
	params := eventBackfillListParams(app.BackfillListParams{
		Limit: q.Limit, Cursor: q.Cursor, CustomerID: q.CustomerID,
	})
	page, err := c.orb.Events.Backfills.List(ctx, params)
	out, err := investigationPage(page, err)
	if err != nil {
		return Records{}, err
	}
	for _, b := range page.Data {
		if b.CustomerID != q.CustomerID || !b.TimeframeStart.Before(q.To) || !b.TimeframeEnd.After(q.From) ||
			b.TimeframeStart.IsZero() || !b.TimeframeStart.Before(b.TimeframeEnd) {
			continue
		}
		data := investigationBackfill{
			ID: b.ID, CustomerID: b.CustomerID, Status: string(b.Status), CreatedAt: b.CreatedAt,
			TimeframeStart: b.TimeframeStart, TimeframeEnd: b.TimeframeEnd,
			CloseTime:             optionalField(b.CloseTime, b.JSON.CloseTime),
			RevertedAt:            optionalField(b.RevertedAt, b.JSON.RevertedAt),
			EventsIngested:        optionalField(b.EventsIngested, b.JSON.EventsIngested),
			ReplaceExistingEvents: optionalField(b.ReplaceExistingEvents, b.JSON.ReplaceExistingEvents),
		}
		out.Items = append(out.Items, Record{ID: b.ID, At: b.CreatedAt, Overlap: true, Data: data})
	}
	return out, nil
}
