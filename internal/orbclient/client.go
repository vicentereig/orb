package orbclient

import (
	"context"
	"net/http"

	orbsdk "github.com/orbcorp/orb-go"
	"github.com/orbcorp/orb-go/option"
	"github.com/orbcorp/orb-go/packages/pagination"
	"github.com/vicentereig/orb/internal/app"
)

type Client struct {
	orb *orbsdk.Client
}

func New(apiKey, baseURL string) *Client {
	return newClient(apiKey, baseURL, nil)
}

func newClient(apiKey, baseURL string, transport http.RoundTripper) *Client {
	opts := []option.RequestOption{option.WithHTTPClient(&http.Client{
		Transport:     transport,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	})}
	if apiKey != "" {
		opts = append(opts, option.WithAPIKey(apiKey))
	}
	if baseURL != "" {
		opts = append(opts, option.WithBaseURL(baseURL))
	}
	return &Client{orb: orbsdk.NewClient(opts...)}
}

func (c *Client) Ping(ctx context.Context) (interface{}, error) {
	return c.orb.TopLevel.Ping(ctx)
}

func (c *Client) ListCustomers(ctx context.Context, params app.CustomerListParams) (app.Page, error) {
	page, err := c.orb.Customers.List(ctx, customerListParams(params))
	if err != nil {
		return app.Page{}, err
	}
	return pageFrom(page), nil
}

func (c *Client) GetCustomer(ctx context.Context, identity app.CustomerIdentity) (interface{}, error) {
	if identity.ExternalID != "" {
		return c.orb.Customers.FetchByExternalID(ctx, identity.ExternalID)
	}
	return c.orb.Customers.Fetch(ctx, identity.ID)
}

func (c *Client) ListCustomerCosts(ctx context.Context, identity app.CustomerIdentity, params app.TimeframeParams) (interface{}, error) {
	if identity.ExternalID != "" {
		return c.orb.Customers.Costs.ListByExternalID(ctx, identity.ExternalID, customerCostByExternalIDParams(params))
	}
	return c.orb.Customers.Costs.List(ctx, identity.ID, customerCostParams(params))
}

func (c *Client) ListCustomerCredits(ctx context.Context, identity app.CustomerIdentity, params app.CustomerCreditsParams) (app.Page, error) {
	if identity.ExternalID != "" {
		page, err := c.orb.Customers.Credits.ListByExternalID(ctx, identity.ExternalID, customerCreditByExternalIDParams(params))
		if err != nil {
			return app.Page{}, err
		}
		return pageFrom(page), nil
	}
	page, err := c.orb.Customers.Credits.List(ctx, identity.ID, customerCreditParams(params))
	if err != nil {
		return app.Page{}, err
	}
	return pageFrom(page), nil
}

func (c *Client) ListCustomerCreditLedger(ctx context.Context, identity app.CustomerIdentity, params app.CustomerCreditLedgerParams) (app.Page, error) {
	if identity.ExternalID != "" {
		page, err := c.orb.Customers.Credits.Ledger.ListByExternalID(ctx, identity.ExternalID, customerCreditLedgerByExternalIDParams(params))
		if err != nil {
			return app.Page{}, err
		}
		return pageFrom(page), nil
	}
	page, err := c.orb.Customers.Credits.Ledger.List(ctx, identity.ID, customerCreditLedgerParams(params))
	if err != nil {
		return app.Page{}, err
	}
	return pageFrom(page), nil
}

func (c *Client) ListSubscriptions(ctx context.Context, params app.SubscriptionListParams) (app.Page, error) {
	page, err := c.orb.Subscriptions.List(ctx, subscriptionListParams(params))
	if err != nil {
		return app.Page{}, err
	}
	return pageFrom(page), nil
}

func (c *Client) GetSubscription(ctx context.Context, subscriptionID string) (interface{}, error) {
	return c.orb.Subscriptions.Fetch(ctx, subscriptionID)
}

func (c *Client) ListSubscriptionUsage(ctx context.Context, subscriptionID string, params app.SubscriptionUsageParams) (interface{}, error) {
	return c.orb.Subscriptions.FetchUsage(ctx, subscriptionID, subscriptionUsageParams(params))
}

func (c *Client) ListSubscriptionCosts(ctx context.Context, subscriptionID string, params app.TimeframeParams) (interface{}, error) {
	return c.orb.Subscriptions.FetchCosts(ctx, subscriptionID, subscriptionCostParams(params))
}

func (c *Client) ListSubscriptionSchedule(ctx context.Context, subscriptionID string, params app.SubscriptionScheduleParams) (app.Page, error) {
	page, err := c.orb.Subscriptions.FetchSchedule(ctx, subscriptionID, subscriptionScheduleParams(params))
	if err != nil {
		return app.Page{}, err
	}
	return pageFrom(page), nil
}

func (c *Client) ListPlans(ctx context.Context, params app.CatalogListParams) (app.Page, error) {
	page, err := c.orb.Plans.List(ctx, planListParams(params))
	if err != nil {
		return app.Page{}, err
	}
	return pageFrom(page), nil
}

func (c *Client) GetPlan(ctx context.Context, identity app.ResourceIdentity) (interface{}, error) {
	if identity.ExternalID != "" {
		return c.orb.Plans.ExternalPlanID.Fetch(ctx, identity.ExternalID)
	}
	return c.orb.Plans.Fetch(ctx, identity.ID)
}

func (c *Client) ListPrices(ctx context.Context, params app.PageParams) (app.Page, error) {
	page, err := c.orb.Prices.List(ctx, priceListParams(params))
	if err != nil {
		return app.Page{}, err
	}
	return pageFrom(page), nil
}

func (c *Client) GetPrice(ctx context.Context, identity app.ResourceIdentity) (interface{}, error) {
	if identity.ExternalID != "" {
		return c.orb.Prices.ExternalPriceID.Fetch(ctx, identity.ExternalID)
	}
	return c.orb.Prices.Fetch(ctx, identity.ID)
}

func (c *Client) ListMetrics(ctx context.Context, params app.CatalogListParams) (app.Page, error) {
	page, err := c.orb.Metrics.List(ctx, metricListParams(params))
	if err != nil {
		return app.Page{}, err
	}
	return pageFrom(page), nil
}

func (c *Client) GetMetric(ctx context.Context, metricID string) (interface{}, error) {
	return c.orb.Metrics.Fetch(ctx, metricID)
}

func (c *Client) ListInvoices(ctx context.Context, params app.InvoiceListParams) (app.Page, error) {
	page, err := c.orb.Invoices.List(ctx, invoiceListParams(params))
	if err != nil {
		return app.Page{}, err
	}
	return pageFrom(page), nil
}

func (c *Client) GetInvoice(ctx context.Context, invoiceID string) (interface{}, error) {
	return c.orb.Invoices.Fetch(ctx, invoiceID, orbsdk.InvoiceFetchParams{})
}

func (c *Client) ListInvoiceSummary(ctx context.Context, params app.InvoiceListParams) (app.Page, error) {
	page, err := c.orb.Invoices.ListSummary(ctx, invoiceSummaryParams(params))
	if err != nil {
		return app.Page{}, err
	}
	return pageFrom(page), nil
}

func (c *Client) GetUpcomingInvoice(ctx context.Context, subscriptionID string) (interface{}, error) {
	return c.orb.Invoices.FetchUpcoming(ctx, orbsdk.InvoiceFetchUpcomingParams{SubscriptionID: orbsdk.F(subscriptionID)})
}

func (c *Client) ListCreditNotes(ctx context.Context, params app.CatalogListParams) (app.Page, error) {
	page, err := c.orb.CreditNotes.List(ctx, creditNoteListParams(params))
	if err != nil {
		return app.Page{}, err
	}
	return pageFrom(page), nil
}

func (c *Client) GetCreditNote(ctx context.Context, creditNoteID string) (interface{}, error) {
	return c.orb.CreditNotes.Fetch(ctx, creditNoteID)
}

func (c *Client) SearchEvents(ctx context.Context, params app.EventSearchParams) (interface{}, error) {
	return c.orb.Events.Search(ctx, eventSearchParams(params))
}

func (c *Client) ListEventVolume(ctx context.Context, params app.EventVolumeParams) (interface{}, error) {
	return c.orb.Events.Volume.List(ctx, eventVolumeParams(params))
}

func (c *Client) ListEventBackfills(ctx context.Context, params app.BackfillListParams) (app.Page, error) {
	page, err := c.orb.Events.Backfills.List(ctx, eventBackfillListParams(params))
	if err != nil {
		return app.Page{}, err
	}
	return pageFrom(page), nil
}

func (c *Client) GetEventBackfill(ctx context.Context, backfillID string) (interface{}, error) {
	return c.orb.Events.Backfills.Fetch(ctx, backfillID)
}

func (c *Client) ListAlerts(ctx context.Context, params app.AlertListParams) (app.Page, error) {
	page, err := c.orb.Alerts.List(ctx, alertListParams(params))
	if err != nil {
		return app.Page{}, err
	}
	return pageFrom(page), nil
}

func (c *Client) GetAlert(ctx context.Context, alertID string) (interface{}, error) {
	return c.orb.Alerts.Get(ctx, alertID)
}

func customerListParams(params app.CustomerListParams) orbsdk.CustomerListParams {
	var q orbsdk.CustomerListParams
	if params.Limit > 0 {
		q.Limit = orbsdk.F(int64(params.Limit))
	}
	if params.Cursor != "" {
		q.Cursor = orbsdk.F(params.Cursor)
	}
	if params.CreatedAfter != nil {
		q.CreatedAtGte = orbsdk.F(*params.CreatedAfter)
	}
	if params.CreatedBefore != nil {
		q.CreatedAtLte = orbsdk.F(*params.CreatedBefore)
	}
	return q
}

func customerCostParams(params app.TimeframeParams) orbsdk.CustomerCostListParams {
	var q orbsdk.CustomerCostListParams
	if params.Currency != "" {
		q.Currency = orbsdk.F(params.Currency)
	}
	if params.From != nil {
		q.TimeframeStart = orbsdk.F(*params.From)
	}
	if params.To != nil {
		q.TimeframeEnd = orbsdk.F(*params.To)
	}
	if params.ViewMode != "" {
		q.ViewMode = orbsdk.F(orbsdk.CustomerCostListParamsViewMode(params.ViewMode))
	}
	return q
}

func customerCostByExternalIDParams(params app.TimeframeParams) orbsdk.CustomerCostListByExternalIDParams {
	var q orbsdk.CustomerCostListByExternalIDParams
	if params.Currency != "" {
		q.Currency = orbsdk.F(params.Currency)
	}
	if params.From != nil {
		q.TimeframeStart = orbsdk.F(*params.From)
	}
	if params.To != nil {
		q.TimeframeEnd = orbsdk.F(*params.To)
	}
	if params.ViewMode != "" {
		q.ViewMode = orbsdk.F(orbsdk.CustomerCostListByExternalIDParamsViewMode(params.ViewMode))
	}
	return q
}

func customerCreditParams(params app.CustomerCreditsParams) orbsdk.CustomerCreditListParams {
	var q orbsdk.CustomerCreditListParams
	if params.Limit > 0 {
		q.Limit = orbsdk.F(int64(params.Limit))
	}
	if params.Cursor != "" {
		q.Cursor = orbsdk.F(params.Cursor)
	}
	if params.Currency != "" {
		q.Currency = orbsdk.F(params.Currency)
	}
	if params.IncludeAllBlocks {
		q.IncludeAllBlocks = orbsdk.F(true)
	}
	return q
}

func customerCreditByExternalIDParams(params app.CustomerCreditsParams) orbsdk.CustomerCreditListByExternalIDParams {
	var q orbsdk.CustomerCreditListByExternalIDParams
	if params.Limit > 0 {
		q.Limit = orbsdk.F(int64(params.Limit))
	}
	if params.Cursor != "" {
		q.Cursor = orbsdk.F(params.Cursor)
	}
	if params.Currency != "" {
		q.Currency = orbsdk.F(params.Currency)
	}
	if params.IncludeAllBlocks {
		q.IncludeAllBlocks = orbsdk.F(true)
	}
	return q
}

func customerCreditLedgerParams(params app.CustomerCreditLedgerParams) orbsdk.CustomerCreditLedgerListParams {
	var q orbsdk.CustomerCreditLedgerListParams
	if params.Limit > 0 {
		q.Limit = orbsdk.F(int64(params.Limit))
	}
	if params.Cursor != "" {
		q.Cursor = orbsdk.F(params.Cursor)
	}
	if params.Currency != "" {
		q.Currency = orbsdk.F(params.Currency)
	}
	if params.EntryType != "" {
		q.EntryType = orbsdk.F(orbsdk.CustomerCreditLedgerListParamsEntryType(params.EntryType))
	}
	if params.EntryStatus != "" {
		q.EntryStatus = orbsdk.F(orbsdk.CustomerCreditLedgerListParamsEntryStatus(params.EntryStatus))
	}
	return q
}

func customerCreditLedgerByExternalIDParams(params app.CustomerCreditLedgerParams) orbsdk.CustomerCreditLedgerListByExternalIDParams {
	var q orbsdk.CustomerCreditLedgerListByExternalIDParams
	if params.Limit > 0 {
		q.Limit = orbsdk.F(int64(params.Limit))
	}
	if params.Cursor != "" {
		q.Cursor = orbsdk.F(params.Cursor)
	}
	if params.Currency != "" {
		q.Currency = orbsdk.F(params.Currency)
	}
	if params.EntryType != "" {
		q.EntryType = orbsdk.F(orbsdk.CustomerCreditLedgerListByExternalIDParamsEntryType(params.EntryType))
	}
	if params.EntryStatus != "" {
		q.EntryStatus = orbsdk.F(orbsdk.CustomerCreditLedgerListByExternalIDParamsEntryStatus(params.EntryStatus))
	}
	return q
}

func subscriptionListParams(params app.SubscriptionListParams) orbsdk.SubscriptionListParams {
	var q orbsdk.SubscriptionListParams
	if params.BillingEntityID != "" {
		q.BillingEntityID = orbsdk.F(params.BillingEntityID)
	}
	if params.Limit > 0 {
		q.Limit = orbsdk.F(int64(params.Limit))
	}
	if params.Cursor != "" {
		q.Cursor = orbsdk.F(params.Cursor)
	}
	if params.CreatedAfter != nil {
		q.CreatedAtGte = orbsdk.F(*params.CreatedAfter)
	}
	if params.CreatedBefore != nil {
		q.CreatedAtLte = orbsdk.F(*params.CreatedBefore)
	}
	if params.CustomerID != "" {
		q.CustomerID = orbsdk.F[orbsdk.SubscriptionListParamsCustomerIDUnion](orbsdk.SubscriptionListParamsCustomerIDArray{params.CustomerID})
	}
	if params.ExternalCustomerID != "" {
		q.ExternalCustomerID = orbsdk.F[orbsdk.SubscriptionListParamsExternalCustomerIDUnion](orbsdk.SubscriptionListParamsExternalCustomerIDArray{params.ExternalCustomerID})
	}
	if params.PlanID != "" {
		q.PlanID = orbsdk.F(params.PlanID)
	}
	if params.ExternalPlanID != "" {
		q.ExternalPlanID = orbsdk.F(params.ExternalPlanID)
	}
	if params.Status != "" {
		q.Status = orbsdk.F[orbsdk.SubscriptionListParamsStatusUnion](orbsdk.SubscriptionStatusFilter(params.Status))
	}
	return q
}

func subscriptionUsageParams(params app.SubscriptionUsageParams) orbsdk.SubscriptionFetchUsageParams {
	var q orbsdk.SubscriptionFetchUsageParams
	if params.From != nil {
		q.TimeframeStart = orbsdk.F(*params.From)
	}
	if params.To != nil {
		q.TimeframeEnd = orbsdk.F(*params.To)
	}
	if params.BillableMetricID != "" {
		q.BillableMetricID = orbsdk.F(params.BillableMetricID)
	}
	if params.FirstDimensionKey != "" {
		q.FirstDimensionKey = orbsdk.F(params.FirstDimensionKey)
	}
	if params.FirstDimensionValue != "" {
		q.FirstDimensionValue = orbsdk.F(params.FirstDimensionValue)
	}
	if params.Granularity != "" {
		q.Granularity = orbsdk.F(orbsdk.SubscriptionFetchUsageParamsGranularity(params.Granularity))
	}
	if params.GroupBy != "" {
		q.GroupBy = orbsdk.F(params.GroupBy)
	}
	if params.SecondDimensionKey != "" {
		q.SecondDimensionKey = orbsdk.F(params.SecondDimensionKey)
	}
	if params.SecondDimensionValue != "" {
		q.SecondDimensionValue = orbsdk.F(params.SecondDimensionValue)
	}
	if params.ViewMode != "" {
		q.ViewMode = orbsdk.F(orbsdk.SubscriptionFetchUsageParamsViewMode(params.ViewMode))
	}
	return q
}

func subscriptionCostParams(params app.TimeframeParams) orbsdk.SubscriptionFetchCostsParams {
	var q orbsdk.SubscriptionFetchCostsParams
	if params.Currency != "" {
		q.Currency = orbsdk.F(params.Currency)
	}
	if params.From != nil {
		q.TimeframeStart = orbsdk.F(*params.From)
	}
	if params.To != nil {
		q.TimeframeEnd = orbsdk.F(*params.To)
	}
	if params.ViewMode != "" {
		q.ViewMode = orbsdk.F(orbsdk.SubscriptionFetchCostsParamsViewMode(params.ViewMode))
	}
	return q
}

func subscriptionScheduleParams(params app.SubscriptionScheduleParams) orbsdk.SubscriptionFetchScheduleParams {
	var q orbsdk.SubscriptionFetchScheduleParams
	if params.Limit > 0 {
		q.Limit = orbsdk.F(int64(params.Limit))
	}
	if params.Cursor != "" {
		q.Cursor = orbsdk.F(params.Cursor)
	}
	if params.StartAfter != nil {
		q.StartDateGte = orbsdk.F(*params.StartAfter)
	}
	if params.StartBefore != nil {
		q.StartDateLte = orbsdk.F(*params.StartBefore)
	}
	return q
}

func planListParams(params app.CatalogListParams) orbsdk.PlanListParams {
	var q orbsdk.PlanListParams
	if params.Limit > 0 {
		q.Limit = orbsdk.F(int64(params.Limit))
	}
	if params.Cursor != "" {
		q.Cursor = orbsdk.F(params.Cursor)
	}
	if params.CreatedAfter != nil {
		q.CreatedAtGte = orbsdk.F(*params.CreatedAfter)
	}
	if params.CreatedBefore != nil {
		q.CreatedAtLte = orbsdk.F(*params.CreatedBefore)
	}
	if params.Status != "" {
		q.Status = orbsdk.F(orbsdk.PlanListParamsStatus(params.Status))
	}
	return q
}

func priceListParams(params app.PageParams) orbsdk.PriceListParams {
	var q orbsdk.PriceListParams
	if params.Limit > 0 {
		q.Limit = orbsdk.F(int64(params.Limit))
	}
	if params.Cursor != "" {
		q.Cursor = orbsdk.F(params.Cursor)
	}
	return q
}

func metricListParams(params app.CatalogListParams) orbsdk.MetricListParams {
	var q orbsdk.MetricListParams
	if params.Status != "" {
		q.Status = orbsdk.F(orbsdk.MetricListParamsStatus(params.Status))
	}
	if params.Limit > 0 {
		q.Limit = orbsdk.F(int64(params.Limit))
	}
	if params.Cursor != "" {
		q.Cursor = orbsdk.F(params.Cursor)
	}
	if params.CreatedAfter != nil {
		q.CreatedAtGte = orbsdk.F(*params.CreatedAfter)
	}
	if params.CreatedBefore != nil {
		q.CreatedAtLte = orbsdk.F(*params.CreatedBefore)
	}
	return q
}

func invoiceListParams(params app.InvoiceListParams) orbsdk.InvoiceListParams {
	var q orbsdk.InvoiceListParams
	if params.BillingEntityID != "" {
		q.BillingEntityID = orbsdk.F(params.BillingEntityID)
	}
	if params.Limit > 0 {
		q.Limit = orbsdk.F(int64(params.Limit))
	}
	if params.Cursor != "" {
		q.Cursor = orbsdk.F(params.Cursor)
	}
	if params.CustomerID != "" {
		q.CustomerID = orbsdk.F(params.CustomerID)
	}
	if params.ExternalCustomerID != "" {
		q.ExternalCustomerID = orbsdk.F(params.ExternalCustomerID)
	}
	if params.SubscriptionID != "" {
		q.SubscriptionID = orbsdk.F(params.SubscriptionID)
	}
	if params.Status != "" {
		q.Status = orbsdk.F[orbsdk.InvoiceListParamsStatusUnion](orbsdk.InvoiceStatusFilter(params.Status))
	}
	if params.InvoiceDateAfter != nil {
		q.InvoiceDateGte = orbsdk.F(*params.InvoiceDateAfter)
	}
	if params.InvoiceDateBefore != nil {
		q.InvoiceDateLte = orbsdk.F(*params.InvoiceDateBefore)
	}
	return q
}

func invoiceSummaryParams(params app.InvoiceListParams) orbsdk.InvoiceListSummaryParams {
	var q orbsdk.InvoiceListSummaryParams
	if params.BillingEntityID != "" {
		q.BillingEntityID = orbsdk.F(params.BillingEntityID)
	}
	if params.Limit > 0 {
		q.Limit = orbsdk.F(int64(params.Limit))
	}
	if params.Cursor != "" {
		q.Cursor = orbsdk.F(params.Cursor)
	}
	if params.CustomerID != "" {
		q.CustomerID = orbsdk.F(params.CustomerID)
	}
	if params.ExternalCustomerID != "" {
		q.ExternalCustomerID = orbsdk.F(params.ExternalCustomerID)
	}
	if params.SubscriptionID != "" {
		q.SubscriptionID = orbsdk.F(params.SubscriptionID)
	}
	if params.Status != "" {
		q.Status = orbsdk.F[orbsdk.InvoiceListSummaryParamsStatusUnion](orbsdk.InvoiceStatusFilter(params.Status))
	}
	if params.InvoiceDateAfter != nil {
		q.InvoiceDateGte = orbsdk.F(*params.InvoiceDateAfter)
	}
	if params.InvoiceDateBefore != nil {
		q.InvoiceDateLte = orbsdk.F(*params.InvoiceDateBefore)
	}
	return q
}

func creditNoteListParams(params app.CatalogListParams) orbsdk.CreditNoteListParams {
	var q orbsdk.CreditNoteListParams
	if params.BillingEntityID != "" {
		q.BillingEntityID = orbsdk.F(params.BillingEntityID)
	}
	if params.Limit > 0 {
		q.Limit = orbsdk.F(int64(params.Limit))
	}
	if params.Cursor != "" {
		q.Cursor = orbsdk.F(params.Cursor)
	}
	if params.CreatedAfter != nil {
		q.CreatedAtGte = orbsdk.F(*params.CreatedAfter)
	}
	if params.CreatedBefore != nil {
		q.CreatedAtLte = orbsdk.F(*params.CreatedBefore)
	}
	return q
}

func eventSearchParams(params app.EventSearchParams) orbsdk.EventSearchParams {
	var q orbsdk.EventSearchParams
	if len(params.IDs) > 0 {
		q.EventIDs = orbsdk.F(params.IDs)
	}
	if params.From != nil {
		q.TimeframeStart = orbsdk.F(*params.From)
	}
	if params.To != nil {
		q.TimeframeEnd = orbsdk.F(*params.To)
	}
	return q
}

func eventVolumeParams(params app.EventVolumeParams) orbsdk.EventVolumeListParams {
	var q orbsdk.EventVolumeListParams
	if params.Limit > 0 {
		q.Limit = orbsdk.F(int64(params.Limit))
	}
	if params.Cursor != "" {
		q.Cursor = orbsdk.F(params.Cursor)
	}
	if params.From != nil {
		q.TimeframeStart = orbsdk.F(*params.From)
	}
	if params.To != nil {
		q.TimeframeEnd = orbsdk.F(*params.To)
	}
	return q
}

func eventBackfillListParams(params app.BackfillListParams) orbsdk.EventBackfillListParams {
	var q orbsdk.EventBackfillListParams
	if params.CustomerID != "" {
		q.CustomerID = orbsdk.F(params.CustomerID)
	}
	if params.Status != "" {
		q.Status = orbsdk.F(orbsdk.EventBackfillListParamsStatus(params.Status))
	}
	if params.Limit > 0 {
		q.Limit = orbsdk.F(int64(params.Limit))
	}
	if params.Cursor != "" {
		q.Cursor = orbsdk.F(params.Cursor)
	}
	return q
}

func alertListParams(params app.AlertListParams) orbsdk.AlertListParams {
	var q orbsdk.AlertListParams
	if params.Limit > 0 {
		q.Limit = orbsdk.F(int64(params.Limit))
	}
	if params.Cursor != "" {
		q.Cursor = orbsdk.F(params.Cursor)
	}
	if params.CreatedAfter != nil {
		q.CreatedAtGte = orbsdk.F(*params.CreatedAfter)
	}
	if params.CreatedBefore != nil {
		q.CreatedAtLte = orbsdk.F(*params.CreatedBefore)
	}
	if params.CustomerID != "" {
		q.CustomerID = orbsdk.F(params.CustomerID)
	}
	if params.ExternalCustomerID != "" {
		q.ExternalCustomerID = orbsdk.F(params.ExternalCustomerID)
	}
	if params.SubscriptionID != "" {
		q.SubscriptionID = orbsdk.F(params.SubscriptionID)
	}
	return q
}

func pageFrom[T any](page *pagination.Page[T]) app.Page {
	return app.Page{
		Data:       page.Data,
		Count:      len(page.Data),
		NextCursor: page.PaginationMetadata.NextCursor,
		HasMore:    page.PaginationMetadata.HasMore,
	}
}
