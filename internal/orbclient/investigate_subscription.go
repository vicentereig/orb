package orbclient

import (
	"context"
	"encoding/json"
	"errors"
	"net/url"
	"strconv"
	"strings"
	"time"

	orbsdk "github.com/orbcorp/orb-go"
	"github.com/orbcorp/orb-go/option"
	"github.com/orbcorp/orb-go/shared"
)

type SubscriptionEvidence struct {
	ID                         string                      `json:"id"`
	Status                     orbsdk.SubscriptionStatus   `json:"status"`
	StartDate                  time.Time                   `json:"start_date"`
	EndDate                    *time.Time                  `json:"end_date"`
	OverlapsWindow             bool                        `json:"overlaps_window"`
	Plan                       *subscriptionPlan           `json:"plan"`
	PlanScope                  string                      `json:"plan_scope"`
	HistoricalPricingUncertain bool                        `json:"historical_pricing_uncertain"`
	PriceIntervals             []subscriptionPriceInterval `json:"price_intervals"`
}

type subscriptionPlan struct {
	ID                string              `json:"id"`
	Version           *int64              `json:"version"`
	Currency          string              `json:"currency"`
	InvoicingCurrency string              `json:"invoicing_currency"`
	MinimumAmount     *string             `json:"minimum_amount"`
	MaximumAmount     *string             `json:"maximum_amount"`
	Prices            []subscriptionPrice `json:"prices"`
}

type subscriptionPriceInterval struct {
	ID        string            `json:"id"`
	StartDate time.Time         `json:"start_date"`
	EndDate   *time.Time        `json:"end_date"`
	Price     subscriptionPrice `json:"price"`
}

type subscriptionPrice struct {
	ID               string                `json:"id"`
	BillableMetricID *string               `json:"billable_metric_id"`
	Currency         string                `json:"currency"`
	ModelType        shared.PriceModelType `json:"model_type"`
	PriceType        shared.PricePriceType `json:"price_type"`
	Cadence          shared.PriceCadence   `json:"cadence"`
	UnitAmount       *string               `json:"unit_amount"`
	MinimumAmount    *string               `json:"minimum_amount"`
	MaximumAmount    *string               `json:"maximum_amount"`
}

func subscriptionPriceData(p *shared.Price) subscriptionPrice {
	return subscriptionPrice{
		ID: p.ID, Currency: p.Currency, ModelType: p.ModelType, PriceType: p.PriceType, Cadence: p.Cadence,
		BillableMetricID: optionalField(p.BillableMetric.ID, p.BillableMetric.JSON.ID),
		UnitAmount:       optionalField(p.UnitConfig.UnitAmount, p.UnitConfig.JSON.UnitAmount),
		MinimumAmount:    optionalField(p.MinimumAmount, p.JSON.MinimumAmount),
		MaximumAmount:    optionalField(p.MaximumAmount, p.JSON.MaximumAmount),
	}
}

func subscriptionOverlaps(w Window, start time.Time, end *time.Time) bool {
	return !start.IsZero() && start.Before(w.To) && (end == nil || (end.After(start) && end.After(w.From)))
}

func (c *Client) InvestigateSubscriptions(ctx context.Context, q Query) (Records, error) {
	if q.CustomerID == "" {
		return Records{}, errors.New("missing subscription customer")
	}
	params := orbsdk.SubscriptionListParams{
		CustomerID: orbsdk.F[orbsdk.SubscriptionListParamsCustomerIDUnion](orbsdk.SubscriptionListParamsCustomerIDArray{q.CustomerID}),
		Status: orbsdk.F[orbsdk.SubscriptionListParamsStatusUnion](orbsdk.SubscriptionListParamsStatusArray{
			orbsdk.SubscriptionStatusFilterActive, orbsdk.SubscriptionStatusFilterEnded, orbsdk.SubscriptionStatusFilterUpcoming,
		}),
	}
	if q.Limit > 0 {
		params.Limit = orbsdk.F(int64(q.Limit))
	}
	if q.Cursor != "" {
		params.Cursor = orbsdk.F(q.Cursor)
	}
	page, err := c.orb.Subscriptions.List(ctx, params)
	out, err := investigationPage(page, err)
	if err != nil {
		return Records{}, err
	}
	for i := range page.Data {
		s := &page.Data[i]
		if s.Customer.ID != "" && s.Customer.ID != q.CustomerID {
			return Records{}, errors.New("unexpected subscription customer")
		}
		if s.StartDate.IsZero() || s.JSON.EndDate.IsInvalid() {
			return Records{}, errors.New("invalid subscription dates")
		}
		end := optionalField(s.EndDate, s.JSON.EndDate)
		data := SubscriptionEvidence{
			ID: s.ID, Status: s.Status, StartDate: s.StartDate, EndDate: end,
			OverlapsWindow: subscriptionOverlaps(q.Window, s.StartDate, end),
			PlanScope:      "returned_subscription_state", HistoricalPricingUncertain: true,
		}
		if !s.JSON.Plan.IsNull() {
			p := &s.Plan
			data.Plan = &subscriptionPlan{
				ID: p.ID, Version: optionalField(p.Version, p.JSON.Version),
				Currency: p.Currency, InvoicingCurrency: p.InvoicingCurrency,
				MinimumAmount: optionalField(p.MinimumAmount, p.JSON.MinimumAmount),
				MaximumAmount: optionalField(p.MaximumAmount, p.JSON.MaximumAmount),
			}
			if p.Prices != nil {
				data.Plan.Prices = make([]subscriptionPrice, len(p.Prices))
				for j := range p.Prices {
					data.Plan.Prices[j] = subscriptionPriceData(&p.Prices[j])
				}
			}
		}
		if s.PriceIntervals != nil {
			data.PriceIntervals = make([]subscriptionPriceInterval, len(s.PriceIntervals))
			for j := range s.PriceIntervals {
				interval := &s.PriceIntervals[j]
				data.PriceIntervals[j] = subscriptionPriceInterval{
					ID: interval.ID, StartDate: interval.StartDate,
					EndDate: optionalField(interval.EndDate, interval.JSON.EndDate),
					Price:   subscriptionPriceData(&interval.Price),
				}
			}
		}
		out.Items = append(out.Items, Record{ID: s.ID, SubscriptionID: s.ID, At: s.StartDate, Overlap: data.OverlapsWindow, Data: data})
	}
	return out, nil
}

type subscriptionScheduleEntry struct {
	ID                         string     `json:"id"`
	SubscriptionID             string     `json:"subscription_id"`
	PlanID                     *string    `json:"plan_id"`
	StartDate                  time.Time  `json:"start_date"`
	EndDate                    *time.Time `json:"end_date"`
	HistoricalPricingUncertain bool       `json:"historical_pricing_uncertain"`
}

// Schedule entries and analytics lack Orb IDs. Escape each key independently
// so custom pricing units cannot introduce ambiguous separators.
func subscriptionRecordID(parts ...string) string {
	for i, part := range parts {
		parts[i] = url.PathEscape(part)
	}
	return strings.Join(parts, "/")
}

func (c *Client) InvestigateSchedule(ctx context.Context, q Query) (Records, error) {
	var params orbsdk.SubscriptionFetchScheduleParams
	if q.Limit > 0 {
		params.Limit = orbsdk.F(int64(q.Limit))
	}
	if q.Cursor != "" {
		params.Cursor = orbsdk.F(q.Cursor)
	}
	// Include plans that started before the window and continued into it.
	page, err := c.orb.Subscriptions.FetchSchedule(ctx, url.PathEscape(q.SubscriptionID), params,
		option.WithQuery("start_date[lt]", q.To.UTC().Format(time.RFC3339Nano)))
	out, err := investigationPage(page, err)
	if err != nil {
		return Records{}, err
	}
	for _, entry := range page.Data {
		if entry.StartDate.IsZero() || entry.JSON.EndDate.IsInvalid() {
			return Records{}, errors.New("invalid subscription schedule dates")
		}
		end := optionalField(entry.EndDate, entry.JSON.EndDate)
		if !subscriptionOverlaps(q.Window, entry.StartDate, end) {
			continue
		}
		id := subscriptionRecordID(q.SubscriptionID, "schedule", entry.Plan.ID, entry.StartDate.UTC().Format(time.RFC3339Nano))
		data := subscriptionScheduleEntry{
			ID: id, SubscriptionID: q.SubscriptionID, PlanID: optionalField(entry.Plan.ID, entry.Plan.JSON.ID),
			StartDate: entry.StartDate, EndDate: end,
			// Schedule plans have no version in v1.152.0. Never infer one from the current plan.
			HistoricalPricingUncertain: true,
		}
		out.Items = append(out.Items, Record{ID: id, SubscriptionID: q.SubscriptionID, At: entry.StartDate, Overlap: true, Data: data})
	}
	return out, nil
}

// The SDK's date-time query encoder drops fractional seconds.
func subscriptionTimeframe(w Window) []option.RequestOption {
	return []option.RequestOption{
		option.WithQuery("timeframe_start", w.From.UTC().Format(time.RFC3339Nano)),
		option.WithQuery("timeframe_end", w.To.UTC().Format(time.RFC3339Nano)),
	}
}

type SubscriptionUsageSeries struct {
	ID               string                   `json:"id"`
	SubscriptionID   string                   `json:"subscription_id"`
	BillableMetricID string                   `json:"billable_metric_id"`
	Granularity      string                   `json:"granularity"`
	ViewMode         string                   `json:"view_mode"`
	Usage            []subscriptionUsagePoint `json:"usage"`
}

type subscriptionUsagePoint struct {
	TimeframeStart time.Time    `json:"timeframe_start"`
	TimeframeEnd   time.Time    `json:"timeframe_end"`
	Quantity       *json.Number `json:"quantity"`
}

func (c *Client) InvestigateUsage(ctx context.Context, q Query) (Records, error) {
	params := orbsdk.SubscriptionFetchUsageParams{
		Granularity: orbsdk.F(orbsdk.SubscriptionFetchUsageParamsGranularityDay),
		ViewMode:    orbsdk.F(orbsdk.SubscriptionFetchUsageParamsViewModePeriodic),
	}
	response, err := c.orb.Subscriptions.FetchUsage(ctx, url.PathEscape(q.SubscriptionID), params, subscriptionTimeframe(q.Window)...)
	if err != nil {
		return Records{}, err
	}
	if response == nil || response.JSON.Data.IsNull() || response.JSON.Data.IsInvalid() {
		return Records{}, errors.New("missing subscription usage")
	}
	usage, ok := response.AsUnion().(orbsdk.SubscriptionUsageUngroupedSubscriptionUsage)
	if !ok {
		return Records{}, errors.New("expected ungrouped subscription usage")
	}
	var out Records
	for _, series := range usage.Data {
		if series.BillableMetric.ID == "" {
			return Records{}, errors.New("missing subscription usage metric")
		}
		id := subscriptionRecordID(q.SubscriptionID, "usage", series.BillableMetric.ID)
		data := SubscriptionUsageSeries{
			ID: id, SubscriptionID: q.SubscriptionID, BillableMetricID: series.BillableMetric.ID,
			Granularity: "day", ViewMode: string(series.ViewMode),
		}
		if data.ViewMode == "" {
			data.ViewMode = "periodic"
		}
		at := q.From
		if series.Usage != nil {
			data.Usage = make([]subscriptionUsagePoint, len(series.Usage))
			for i, point := range series.Usage {
				if point.TimeframeStart.IsZero() || point.TimeframeEnd.IsZero() {
					return Records{}, errors.New("missing subscription usage window")
				}
				if i == 0 || point.TimeframeStart.Before(at) {
					at = point.TimeframeStart
				}
				data.Usage[i] = subscriptionUsagePoint{
					TimeframeStart: point.TimeframeStart, TimeframeEnd: point.TimeframeEnd,
					Quantity: exactNumber(point.JSON.Quantity.Raw()),
				}
			}
		}
		out.Items = append(out.Items, Record{ID: id, SubscriptionID: q.SubscriptionID, At: at, Data: data})
	}
	return out, nil
}

type subscriptionCostSnapshot struct {
	ID             string                  `json:"id"`
	SubscriptionID string                  `json:"subscription_id"`
	Currency       string                  `json:"currency"`
	ViewMode       string                  `json:"view_mode"`
	TimeframeStart time.Time               `json:"timeframe_start"`
	TimeframeEnd   time.Time               `json:"timeframe_end"`
	Subtotal       *string                 `json:"subtotal"`
	Total          *string                 `json:"total"`
	PerPriceCosts  []subscriptionPriceCost `json:"per_price_costs"`
}

type subscriptionPriceCost struct {
	PriceID  string             `json:"price_id"`
	Price    *subscriptionPrice `json:"price"`
	Quantity *json.Number       `json:"quantity"`
	Subtotal *string            `json:"subtotal"`
	Total    *string            `json:"total"`
}

func (c *Client) InvestigateCosts(ctx context.Context, q Query) (Records, error) {
	params := orbsdk.SubscriptionFetchCostsParams{
		ViewMode: orbsdk.F(orbsdk.SubscriptionFetchCostsParamsViewModeCumulative),
	}
	if q.Currency != "" {
		params.Currency = orbsdk.F(q.Currency)
	}
	response, err := c.orb.Subscriptions.FetchCosts(ctx, url.PathEscape(q.SubscriptionID), params, subscriptionTimeframe(q.Window)...)
	if err != nil {
		return Records{}, err
	}
	if response == nil || response.JSON.Data.IsNull() || response.JSON.Data.IsInvalid() {
		return Records{}, errors.New("missing subscription costs")
	}
	var out Records
	for _, snapshot := range response.Data {
		if snapshot.TimeframeStart.IsZero() || snapshot.TimeframeEnd.IsZero() {
			return Records{}, errors.New("missing subscription cost window")
		}
		// In cumulative mode the returned start identifies the billing period.
		// The first snapshot may include costs incurred before q.From.
		id := subscriptionRecordID(q.SubscriptionID, "costs", q.Currency,
			snapshot.TimeframeStart.UTC().Format(time.RFC3339Nano), snapshot.TimeframeEnd.UTC().Format(time.RFC3339Nano))
		data := subscriptionCostSnapshot{
			ID: id, SubscriptionID: q.SubscriptionID, Currency: q.Currency, ViewMode: "cumulative",
			TimeframeStart: snapshot.TimeframeStart, TimeframeEnd: snapshot.TimeframeEnd,
			Subtotal: optionalField(snapshot.Subtotal, snapshot.JSON.Subtotal),
			Total:    optionalField(snapshot.Total, snapshot.JSON.Total),
		}
		if snapshot.PerPriceCosts != nil {
			data.PerPriceCosts = make([]subscriptionPriceCost, len(snapshot.PerPriceCosts))
			for i := range snapshot.PerPriceCosts {
				cost := &snapshot.PerPriceCosts[i]
				data.PerPriceCosts[i] = subscriptionPriceCost{
					PriceID: cost.PriceID, Price: optionalField(subscriptionPriceData(&cost.Price), cost.JSON.Price),
					Quantity: exactNumber(cost.JSON.Quantity.Raw()),
					Subtotal: optionalField(cost.Subtotal, cost.JSON.Subtotal),
					Total:    optionalField(cost.Total, cost.JSON.Total),
				}
			}
		}
		out.Items = append(out.Items, Record{ID: id, SubscriptionID: q.SubscriptionID, At: snapshot.TimeframeEnd, Data: data})
	}
	return out, nil
}

// InvestigatePlanVersion reads an explicitly versioned catalog reference.
// It is separate from historical schedule phases, which have no version.
func (c *Client) InvestigatePlanVersion(ctx context.Context, id string, version int64) (Records, error) {
	v := strconv.FormatInt(version, 10)
	plan, err := c.orb.Plans.FetchPlanVersion(ctx, url.PathEscape(id), v)
	if err != nil {
		return Records{}, err
	}
	if plan == nil || plan.Version != version || plan.Prices == nil {
		return Records{}, errors.New("invalid plan version")
	}
	prices := make([]subscriptionPrice, len(plan.Prices))
	for i := range plan.Prices {
		prices[i] = subscriptionPriceData(&plan.Prices[i])
	}
	key := subscriptionRecordID(id, "version", v)
	data := struct {
		ID      string              `json:"id"`
		PlanID  string              `json:"plan_id"`
		Version int64               `json:"version"`
		Prices  []subscriptionPrice `json:"prices"`
	}{key, id, version, prices}
	return Records{Items: []Record{{ID: key, At: plan.CreatedAt, Data: data}}}, nil
}
