package orbclient

import (
	"context"
	"encoding/json"
	"errors"
	"net/url"
	"strings"
	"time"

	orbsdk "github.com/orbcorp/orb-go"
	"github.com/orbcorp/orb-go/option"
)

var ErrOwnership = errors.New("invoice ownership could not be verified")

type Identity struct {
	ID         string `json:"id"`
	ExternalID string `json:"external_customer_id"`
	Currency   string `json:"currency"`
	Timezone   string `json:"timezone"`
}

// Orb can return null for both optional customer attributes.
func (i Identity) MarshalJSON() ([]byte, error) {
	type identity Identity
	return json.Marshal(struct {
		identity
		ExternalID *string `json:"external_customer_id"`
		Currency   *string `json:"currency"`
	}{identity(i), invoiceOptionalString(i.ExternalID), invoiceOptionalString(i.Currency)})
}

func invoiceOptionalString(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

func (c *Client) InvestigateCustomer(ctx context.Context, id, externalID string) (Identity, error) {
	var customer *orbsdk.Customer
	var err error
	if externalID != "" {
		customer, err = c.orb.Customers.FetchByExternalID(ctx, url.PathEscape(externalID))
	} else {
		customer, err = c.orb.Customers.Fetch(ctx, url.PathEscape(id))
	}
	if err != nil {
		return Identity{}, err
	}
	if customer == nil || strings.TrimSpace(customer.ID) == "" || (id != "" && customer.ID != id) {
		return Identity{}, errors.New("customer could not be resolved")
	}
	return Identity{
		ID: customer.ID, ExternalID: customer.ExternalCustomerID,
		Currency: customer.Currency, Timezone: customer.Timezone,
	}, nil
}

func (c *Client) InvestigateInvoices(ctx context.Context, q Query) (Records, error) {
	if strings.TrimSpace(q.CustomerID) == "" {
		return Records{}, ErrOwnership
	}
	if q.InvoiceID != "" {
		invoice, err := c.orb.Invoices.Fetch(ctx, url.PathEscape(q.InvoiceID), orbsdk.InvoiceFetchParams{
			IncludeZeroQuantityLineItems: orbsdk.F(true),
		})
		if err != nil {
			return Records{}, err
		}
		if invoice == nil || invoice.ID != q.InvoiceID || invoice.Customer.ID != q.CustomerID {
			return Records{}, ErrOwnership
		}
		item, err := invoiceRecord(invoice, q.Window)
		if err != nil {
			return Records{}, err
		}
		return Records{Items: []Record{item}}, nil
	}

	params := orbsdk.InvoiceListParams{
		CustomerID:                   orbsdk.F(q.CustomerID),
		DateType:                     orbsdk.F(orbsdk.InvoiceListParamsDateTypeInvoiceDate),
		IncludeZeroQuantityLineItems: orbsdk.F(true),
		Status: orbsdk.F[orbsdk.InvoiceListParamsStatusUnion](orbsdk.InvoiceListParamsStatusArray{
			orbsdk.InvoiceStatusFilterIssued, orbsdk.InvoiceStatusFilterPaid,
			orbsdk.InvoiceStatusFilterSynced, orbsdk.InvoiceStatusFilterDraft, orbsdk.InvoiceStatusFilterVoid,
		}),
	}
	if q.Limit > 0 {
		params.Limit = orbsdk.F(int64(q.Limit))
	}
	if q.Cursor != "" {
		params.Cursor = orbsdk.F(q.Cursor)
	}
	// The SDK's date-time query encoder drops fractional seconds.
	page, err := c.orb.Invoices.List(ctx, params,
		option.WithQuery("invoice_date[gte]", q.From.UTC().Format(time.RFC3339Nano)),
		option.WithQuery("invoice_date[lt]", q.To.UTC().Format(time.RFC3339Nano)),
	)
	records, err := investigationPage(page, err)
	if err != nil {
		return Records{}, err
	}
	// Reject the whole page, even if a different invoice is malformed.
	for i := range page.Data {
		if page.Data[i].Customer.ID != q.CustomerID {
			return Records{}, ErrOwnership
		}
	}
	for i := range page.Data {
		item, err := invoiceRecord(&page.Data[i], q.Window)
		if err != nil {
			return Records{}, err
		}
		records.Items = append(records.Items, item)
	}
	return records, nil
}

type InvoiceEvidence struct {
	ID                          string                      `json:"id"`
	InvoiceNumber               string                      `json:"invoice_number"`
	SubscriptionID              *string                     `json:"subscription_id"`
	Status                      string                      `json:"status"`
	Provisional                 bool                        `json:"provisional"`
	InvoiceDate                 *time.Time                  `json:"invoice_date"`
	InvoiceDateInWindow         *bool                       `json:"invoice_date_in_window"`
	DueDate                     *time.Time                  `json:"due_date"`
	IssuedAt                    *time.Time                  `json:"issued_at"`
	PaidAt                      *time.Time                  `json:"paid_at"`
	VoidedAt                    *time.Time                  `json:"voided_at"`
	ServicePeriodStart          *time.Time                  `json:"service_period_start"`
	ServicePeriodEnd            *time.Time                  `json:"service_period_end"`
	ServicePeriodOverlapsWindow *bool                       `json:"service_period_overlaps_window"`
	ServicePeriodInWindow       *bool                       `json:"service_period_in_window"`
	Currency                    string                      `json:"currency"`
	Subtotal                    string                      `json:"subtotal"`
	Total                       string                      `json:"total"`
	AmountDue                   string                      `json:"amount_due"`
	MinimumAmount               *string                     `json:"minimum_amount"`
	MaximumAmount               *string                     `json:"maximum_amount"`
	Minimum                     *invoiceMinimum             `json:"minimum"`
	Maximum                     *invoiceMaximum             `json:"maximum"`
	Discounts                   []invoiceDiscount           `json:"discounts"`
	HiddenLineItemCount         int64                       `json:"hidden_line_item_count"`
	LineItemsIncomplete         bool                        `json:"line_items_incomplete"`
	LineItems                   []invoiceLine               `json:"line_items"`
	CreditNotes                 []invoiceCreditNote         `json:"credit_notes"`
	CustomerBalanceTransactions []invoiceBalanceTransaction `json:"customer_balance_transactions"`
}

type invoiceLine struct {
	ID                      string              `json:"id"`
	Name                    string              `json:"name"`
	StartDate               *time.Time          `json:"start_date"`
	EndDate                 *time.Time          `json:"end_date"`
	OverlapsWindow          *bool               `json:"overlaps_window"`
	InWindow                *bool               `json:"in_window"`
	Quantity                *json.Number        `json:"quantity"`
	Price                   *invoicePrice       `json:"price"`
	Subtotal                string              `json:"subtotal"`
	AdjustedSubtotal        string              `json:"adjusted_subtotal"`
	Adjustments             []invoiceAdjustment `json:"adjustments"`
	CreditsApplied          string              `json:"credits_applied"`
	PartiallyInvoicedAmount string              `json:"partially_invoiced_amount"`
	Amount                  string              `json:"amount"`
	TaxAmounts              []invoiceTax        `json:"tax_amounts"`
	SubLineItems            []invoiceSubLine    `json:"sub_line_items"`
}

type invoiceRef struct {
	ID string `json:"id"`
}

type invoicePrice struct {
	ID                 string           `json:"id"`
	Name               string           `json:"name"`
	BillableMetric     *invoiceRef      `json:"billable_metric"`
	Item               *invoiceRef      `json:"item"`
	Currency           string           `json:"currency"`
	ModelType          string           `json:"model_type"`
	PriceType          string           `json:"price_type"`
	Cadence            string           `json:"cadence"`
	BillingMode        string           `json:"billing_mode"`
	FixedPriceQuantity *json.Number     `json:"fixed_price_quantity"`
	ConversionRate     *json.Number     `json:"conversion_rate"`
	MinimumAmount      *string          `json:"minimum_amount"`
	MaximumAmount      *string          `json:"maximum_amount"`
	Minimum            *invoiceMinimum  `json:"minimum"`
	Maximum            *invoiceMaximum  `json:"maximum"`
	Discount           *invoiceDiscount `json:"discount"`
	UnitConfig         *struct {
		UnitAmount    string       `json:"unit_amount"`
		Prorated      *bool        `json:"prorated"`
		ScalingFactor *json.Number `json:"scaling_factor"`
	} `json:"unit_config,omitempty"`
	TieredConfig *struct {
		Tiers    []invoiceTier `json:"tiers"`
		Prorated *bool         `json:"prorated"`
	} `json:"tiered_config,omitempty"`
	BulkConfig *struct {
		Tiers []struct {
			MaximumUnits *json.Number `json:"maximum_units"`
			UnitAmount   string       `json:"unit_amount"`
		} `json:"tiers"`
	} `json:"bulk_config,omitempty"`
	PackageConfig *struct {
		PackageAmount string       `json:"package_amount"`
		PackageSize   *json.Number `json:"package_size"`
	} `json:"package_config,omitempty"`
}

type invoiceTier struct {
	FirstUnit  *json.Number `json:"first_unit"`
	LastUnit   *json.Number `json:"last_unit"`
	UnitAmount string       `json:"unit_amount"`
}

type invoiceSubLine struct {
	Type           string       `json:"type"`
	Amount         string       `json:"amount"`
	Quantity       *json.Number `json:"quantity"`
	ScaledQuantity *json.Number `json:"scaled_quantity"`
	TierConfig     *invoiceTier `json:"tier_config,omitempty"`
}

type invoiceMinimum struct {
	MinimumAmount     string   `json:"minimum_amount"`
	AppliesToPriceIDs []string `json:"applies_to_price_ids"`
}

type invoiceMaximum struct {
	MaximumAmount     string   `json:"maximum_amount"`
	AppliesToPriceIDs []string `json:"applies_to_price_ids"`
}

type invoiceDiscountTerms struct {
	AppliesToPriceIDs  []string     `json:"applies_to_price_ids"`
	AmountDiscount     *string      `json:"amount_discount,omitempty"`
	PercentageDiscount *json.Number `json:"percentage_discount,omitempty"`
	UsageDiscount      *json.Number `json:"usage_discount,omitempty"`
	Tiers              []struct {
		LowerBound *json.Number `json:"lower_bound"`
		UpperBound *json.Number `json:"upper_bound"`
		Percentage *json.Number `json:"percentage"`
	} `json:"tiers,omitempty"`
}

type invoiceDiscount struct {
	invoiceDiscountTerms
	DiscountType            string       `json:"discount_type"`
	TrialAmountDiscount     *string      `json:"trial_amount_discount"`
	TrialPercentageDiscount *json.Number `json:"trial_percentage_discount"`
}

type invoiceAdjustment struct {
	invoiceDiscountTerms
	ID                   string  `json:"id"`
	AdjustmentType       string  `json:"adjustment_type"`
	Amount               string  `json:"amount"`
	IsInvoiceLevel       *bool   `json:"is_invoice_level"`
	MinimumAmount        *string `json:"minimum_amount,omitempty"`
	MaximumAmount        *string `json:"maximum_amount,omitempty"`
	Prorated             *bool   `json:"prorated,omitempty"`
	ReplacesAdjustmentID *string `json:"replaces_adjustment_id"`
}

type invoiceTax struct {
	Amount            string  `json:"amount"`
	TaxRatePercentage *string `json:"tax_rate_percentage"`
	TaxReason         *string `json:"tax_reason"`
}

type invoiceCreditNote struct {
	ID               string     `json:"id"`
	CreditNoteNumber string     `json:"credit_note_number"`
	Type             string     `json:"type"`
	Total            string     `json:"total"`
	VoidedAt         *time.Time `json:"voided_at"`
}

type invoiceBalanceTransaction struct {
	ID         string      `json:"id"`
	Action     string      `json:"action"`
	Type       string      `json:"type"`
	Amount     string      `json:"amount"`
	CreatedAt  *time.Time  `json:"created_at"`
	CreditNote *invoiceRef `json:"credit_note"`
	Invoice    *invoiceRef `json:"invoice"`
}

func invoiceRecord(invoice *orbsdk.Invoice, w Window) (Record, error) {
	// Decode the SDK's original resource into an allowlist. The generated structs
	// use float64 for quantities and collapse nulls into Go zero values.
	var data InvoiceEvidence
	if err := json.Unmarshal([]byte(invoice.JSON.RawJSON()), &data); err != nil || data.ID == "" {
		return Record{}, errors.New("invalid invoice evidence")
	}
	data.SubscriptionID = invoiceOptionalString(invoice.Subscription.ID)
	data.Provisional = invoice.Status == orbsdk.InvoiceStatusDraft
	data.LineItemsIncomplete = data.HiddenLineItemCount > 0 || data.LineItems == nil
	data.InvoiceDateInWindow = nil
	if date := data.InvoiceDate; date != nil {
		inWindow := !date.Before(w.From) && date.Before(w.To)
		data.InvoiceDateInWindow = &inWindow
	}
	data.ServicePeriodOverlapsWindow, data.ServicePeriodInWindow = invoicePeriod(w, data.ServicePeriodStart, data.ServicePeriodEnd)
	for i := range data.LineItems {
		line := &data.LineItems[i]
		line.OverlapsWindow, line.InWindow = invoicePeriod(w, line.StartDate, line.EndDate)
	}
	return Record{
		ID: data.ID, At: invoice.InvoiceDate,
		SubscriptionID: invoice.Subscription.ID, Data: data,
	}, nil
}

// An unknown period is distinct from a known period outside the window.
func invoicePeriod(w Window, start, end *time.Time) (overlaps, contained *bool) {
	if start == nil || end == nil || !start.Before(*end) {
		return nil, nil
	}
	overlap := start.Before(w.To) && end.After(w.From)
	inside := !start.Before(w.From) && !end.After(w.To)
	return &overlap, &inside
}
