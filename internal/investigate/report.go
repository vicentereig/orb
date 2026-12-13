// Package investigate coordinates bounded read-only requests for one customer.
package investigate

import (
	"context"
	"errors"
	"slices"
	"time"

	"github.com/vicentereig/orb/internal/cli"
	"github.com/vicentereig/orb/internal/orbclient"
	"github.com/vicentereig/orb/internal/output"
)

type report struct {
	ctx      context.Context
	client   *orbclient.Client
	maxPages int
	fatal    string
}

type summary struct {
	Invoices    []invoiceSummary `json:"invoices"`
	Billed      int              `json:"issued_paid_synced"`
	Draft       int              `json:"provisional_drafts"`
	Void        int              `json:"void"`
	Overlapping int              `json:"overlapping_subscriptions"`
	Unmatched   []string         `json:"unmatched_subscription_ids,omitempty"`
}

type metadata struct {
	Operation  string              `json:"operation"`
	Version    int                 `json:"schema_version"`
	Retrieved  time.Time           `json:"retrieved_at"`
	From       time.Time           `json:"from"`
	To         time.Time           `json:"to_exclusive"`
	Selection  string              `json:"invoice_selection"`
	Units      []string            `json:"credit_units"`
	CostUnits  map[string][]string `json:"cost_units_by_subscription"`
	Requests   int                 `json:"request_count"`
	Partial    bool                `json:"partial"`
	Incomplete []string            `json:"incomplete_sections"`
}

type evidence struct {
	Summary  summary             `json:"summary"`
	Customer orbclient.Identity  `json:"customer"`
	Sections map[string]*section `json:"sections"`
}

func Run(parent context.Context, cmd cli.Command, key string) (string, int) {
	ctx, cancel := context.WithCancelCause(parent)
	defer cancel(nil)
	client, budget := orbclient.NewInvestigationClient(key, cmd.Globals.BaseURL, cancel)
	r := report{ctx: ctx, client: client, maxPages: cmd.Globals.MaxPages}
	q := orbclient.Query{Window: orbclient.Window{From: *cmd.From, To: *cmd.To}, Limit: cmd.Globals.Limit, InvoiceID: cmd.InvoiceID, Currency: cmd.Currency}
	m := metadata{Operation: "investigate", Version: 1, From: q.From, To: q.To, Selection: "invoice_date", Incomplete: []string{}}
	if q.InvoiceID != "" {
		m.Selection = "invoice_id"
	}
	fail := func(code string) (string, int) {
		m.Requests = budget.Attempts()
		m.Retrieved = time.Now().UTC()
		return output.Error(errors.New("investigation failed: "+code), "investigation_error", m), 1
	}
	customer, err := client.InvestigateCustomer(ctx, cmd.CustomerID, cmd.ExternalCustomerID)
	if err != nil {
		return fail(reason(ctx, err))
	}
	if customer.ID == "" || (cmd.CustomerID != "" && cmd.CustomerID != customer.ID) || (cmd.ExternalCustomerID != "" && customer.ExternalID != cmd.ExternalCustomerID) {
		return fail("customer_mismatch")
	}
	q.CustomerID = customer.ID
	m.CostUnits = make(map[string][]string)
	sections := map[string]*section{
		"invoices":      {Scope: m.Selection},
		"subscriptions": {Scope: "overlapping or linked by invoice"},
		"usage":         {Scope: "daily periodic activity by subscription"},
		"costs":         {Scope: "cumulative snapshots by subscription and billing period, never additive"},
		"plan_versions": {Scope: "catalog references from subscription state during plan transitions, historical assignment unknown"},
		"schedule":      {Scope: "overlapping plan phases, historical versions may be unknown"},
		"ledger":        {Scope: "entries created in window, independent of service time"},
		"credits":       {Scope: "all blocks including expired blocks, balances as retrieved"},
		"alerts":        {Scope: "current customer and subscription configurations, not trigger history"},
		"backfills":     {Scope: "customer filter and overlapping timeframe, account-wide coverage unknown"},
	}
	data := evidence{Customer: customer, Sections: sections}
	invoices := sections["invoices"]
	r.collect(invoices, q, client.InvestigateInvoices)
	if r.fatal != "" {
		return fail(r.fatal)
	}
	if invoices.pages == 0 {
		return fail("invoices_" + invoices.Issues[0].Reason)
	}
	if q.InvoiceID != "" && (len(invoices.records) != 1 || invoices.records[0].ID != q.InvoiceID) {
		return fail("invoice_mismatch")
	}
	linked := map[string]bool{}
	for _, rec := range invoices.records {
		inv := rec.Data.(orbclient.InvoiceEvidence)
		switch inv.Status {
		case "issued", "paid", "synced":
			data.Summary.Billed++
		case "draft":
			data.Summary.Draft++
		case "void":
			data.Summary.Void++
		default:
			invoices.gap("unknown_status", rec.SubscriptionID)
		}
		if inv.HiddenLineItemCount > 0 {
			invoices.gap("hidden_lines", rec.SubscriptionID)
		} else if inv.LineItemsIncomplete {
			invoices.gap("missing_lines", rec.SubscriptionID)
		}
		if rec.SubscriptionID != "" {
			linked[rec.SubscriptionID] = true
		}
	}
	r.enrich(&data, q, linked, &m)
	if r.fatal != "" {
		return fail(r.fatal)
	}
	for name, s := range sections {
		s.finish()
		if len(s.Issues) > 0 {
			m.Incomplete = append(m.Incomplete, name)
		}
	}
	data.Summary.Invoices = invoiceSummaries(sections)
	slices.Sort(m.Incomplete)
	m.Partial = len(m.Incomplete) > 0
	m.Requests = budget.Attempts()
	m.Retrieved = time.Now().UTC()
	exit := 0
	if m.Partial {
		exit = 2
	}
	return output.Success(data, m), exit
}

func (r *report) enrich(data *evidence, q orbclient.Query, linked map[string]bool, m *metadata) {
	s := data.Sections
	subs := s["subscriptions"]
	c := r.client
	r.collect(subs, q, c.InvestigateSubscriptions)
	subs.records = slices.DeleteFunc(subs.records, func(v orbclient.Record) bool { return !v.Overlap && !linked[v.ID] })
	var active []string
	units := map[string]bool{}
	if q.Currency != "" {
		units[q.Currency] = true
	} else if data.Customer.Currency != "" {
		units[data.Customer.Currency] = true
	}
	for _, sub := range subs.records {
		delete(linked, sub.ID)
		if sub.Overlap {
			active = append(active, sub.ID)
			selected := pricingUnits(sub.Data.(orbclient.SubscriptionEvidence), q, data.Customer.Currency)
			m.CostUnits[sub.ID] = selected
			for _, unit := range selected {
				units[unit] = true
			}
		}
	}
	for id := range linked {
		data.Summary.Unmatched = append(data.Summary.Unmatched, id)
	}
	slices.Sort(data.Summary.Unmatched)
	if len(linked) > 0 {
		subs.gap("invoice_subscription_missing", "")
	}
	if len(subs.Issues) > 0 {
		for _, name := range []string{"usage", "costs", "schedule", "alerts"} {
			s[name].gap("subscription_coverage", "")
		}
	}
	slices.Sort(active)
	data.Summary.Overlapping = len(active)
	for _, id := range active {
		sub := q
		sub.SubscriptionID = id
		r.collect(s["usage"], sub, c.InvestigateUsage)
		for _, unit := range m.CostUnits[id] {
			sub.Currency = unit
			r.collect(s["costs"], sub, c.InvestigateCosts)
		}
	}
	if len(units) == 0 {
		units[""] = true
	}
	for unit := range units {
		m.Units = append(m.Units, unit)
	}
	slices.Sort(m.Units)
	for _, unit := range m.Units {
		credit := q
		credit.Currency = unit
		r.collect(s["ledger"], credit, c.InvestigateLedger)
		r.collect(s["credits"], credit, c.InvestigateCredits)
	}
	r.collect(s["backfills"], q, c.InvestigateBackfills)
	r.collect(s["alerts"], q, c.InvestigateAlerts)
	for _, id := range active {
		sub := q
		sub.SubscriptionID = id
		r.collect(s["schedule"], sub, c.InvestigateSchedule)
		r.collect(s["alerts"], sub, c.InvestigateAlerts)
	}
	r.planReferences(s, q)
}

// A plan can occur in multiple subscriptions. Fetch each version only once,
// and only for subscriptions whose schedule has more than one phase.
func (r *report) planReferences(s map[string]*section, q orbclient.Query) {
	phases := map[string]int{}
	for _, rec := range s["schedule"].records {
		phases[rec.SubscriptionID]++
	}
	type reference struct {
		id      string
		version int64
	}
	seen := map[reference]bool{}
	for _, rec := range s["subscriptions"].records {
		if phases[rec.ID] < 2 {
			continue
		}
		plan := rec.Data.(orbclient.SubscriptionEvidence).Plan
		if plan == nil || plan.ID == "" || plan.Version == nil {
			continue
		}
		key := reference{plan.ID, *plan.Version}
		if seen[key] {
			continue
		}
		seen[key] = true
		r.collect(s["plan_versions"], q, func(ctx context.Context, _ orbclient.Query) (orbclient.Records, error) {
			return r.client.InvestigatePlanVersion(ctx, key.id, key.version)
		})
	}
}
