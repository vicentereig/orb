package orbclient

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	orbsdk "github.com/orbcorp/orb-go"
)

func invoiceTestClient(t *testing.T, path string, query url.Values, status int, body string) *Client {
	t.Helper()
	var requests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		if r.Method != http.MethodGet || r.URL.EscapedPath() != path {
			t.Errorf("unexpected request %s %s", r.Method, r.URL.EscapedPath())
		}
		if query != nil && !reflect.DeepEqual(r.URL.Query(), query) {
			t.Errorf("query = %v, want %v", r.URL.Query(), query)
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		io.WriteString(w, body)
	}))
	t.Cleanup(func() {
		server.Close()
		if n := requests.Load(); n != 1 {
			t.Errorf("got %d requests, want one", n)
		}
	})
	return New("synthetic-key", server.URL+"/v1/")
}

func TestInvestigateCustomer(t *testing.T) {
	for _, tc := range []struct {
		id, external, path, body string
		want                     Identity
	}{
		{"c1", "", "/v1/customers/c1",
			`{"id":"c1","external_customer_id":null,"currency":null,"timezone":"UTC","email":"private"}`,
			Identity{ID: "c1", Timezone: "UTC"}},
		{"", "a/b?", "/v1/customers/external_customer_id/a%2Fb%3F",
			`{"id":"c1","external_customer_id":"a/b?","currency":"EUR","timezone":"Europe/Madrid","metadata":{"id":"private"},"portal_url":"private"}`,
			Identity{ID: "c1", ExternalID: "a/b?", Currency: "EUR", Timezone: "Europe/Madrid"}},
	} {
		t.Run(tc.path, func(t *testing.T) {
			c := invoiceTestClient(t, tc.path, url.Values{}, 200, tc.body)
			got, err := c.InvestigateCustomer(t.Context(), tc.id, tc.external)
			if err != nil || got != tc.want {
				t.Fatalf("identity = %+v, err = %v", got, err)
			}
			data, err := json.Marshal(got)
			if err != nil {
				t.Fatal(err)
			}
			var fields map[string]*string
			if err := json.Unmarshal(data, &fields); err != nil || len(fields) != 4 ||
				!reflect.DeepEqual(fields["external_customer_id"], invoiceOptionalString(tc.want.ExternalID)) ||
				!reflect.DeepEqual(fields["currency"], invoiceOptionalString(tc.want.Currency)) ||
				strings.Contains(string(data), "private") {
				t.Fatalf("unexpected identity JSON %s", data)
			}
		})
	}
}

func TestInvestigateInvoicesList(t *testing.T) {
	from := time.Date(2026, 11, 1, 1, 0, 0, 123000000, time.FixedZone("CET", 3600))
	q := Query{Window: Window{From: from, To: from.AddDate(0, 1, 0)}, CustomerID: "c1", Limit: 7, Cursor: "next+page"}
	statuses := []string{"issued", "paid", "synced", "draft", "void"}
	query := url.Values{
		"customer_id": {"c1"}, "limit": {"7"}, "cursor": {"next+page"},
		"include_zero_quantity_line_items": {"true"}, "date_type": {"invoice_date"},
		"invoice_date[gte]": {"2026-11-01T00:00:00.123Z"}, "invoice_date[lt]": {"2026-12-01T00:00:00.123Z"},
		"status[]": statuses,
	}
	var rows []string
	for _, status := range statuses {
		rows = append(rows, `{"id":"`+status+`","status":"`+status+`","customer":{"id":"c1"},"invoice_date":"2026-11-01T00:00:00.123Z","subscription":null,"service_period_start":null,"service_period_end":null,"line_items":[]}`)
	}
	c := invoiceTestClient(t, "/v1/invoices", query, 200, `{"data":[`+strings.Join(rows, ",")+`],"pagination_metadata":{"has_more":true,"next_cursor":"more"}}`)
	page, err := c.InvestigateInvoices(t.Context(), q)
	if err != nil || !page.HasMore || page.NextCursor != "more" || len(page.Items) != len(statuses) {
		t.Fatalf("page = %+v, err = %v", page, err)
	}
	for i, record := range page.Items {
		d := record.Data.(InvoiceEvidence)
		if record.ID != statuses[i] || !record.At.Equal(from) || record.SubscriptionID != "" || d.SubscriptionID != nil ||
			d.Status != statuses[i] || d.Provisional != (d.Status == "draft") || d.InvoiceDateInWindow == nil || !*d.InvoiceDateInWindow ||
			d.ServicePeriodOverlapsWindow != nil || d.LineItems == nil || d.LineItemsIncomplete {
			t.Errorf("unexpected record %+v", record)
		}
	}
}

func TestInvestigateInvoicesSingle(t *testing.T) {
	body := `{
		"id":"i1","invoice_number":"N-1","customer":{"id":"c1","email":"private"},"subscription":{"id":"s1"},
		"status":"draft","invoice_date":"2026-12-01T00:00:00Z","due_date":null,
		"service_period_start":"2026-10-01T00:00:00Z","service_period_end":"2026-12-01T00:00:00Z",
		"currency":"USD","subtotal":"12.34","total":"12.3400","amount_due":"2.00","hidden_line_item_count":2,
		"minimum":{"minimum_amount":"5.10","applies_to_price_ids":["p1"],"filters":[{"values":["private"]}]},
		"discounts":[{"discount_type":"percentage","percentage_discount":0.125,"reason":"private"}],
		"credit_notes":[{"id":"cn","total":"1.11","memo":"private","voided_at":null}],
		"customer_balance_transactions":[{"id":"tx","amount":"0.17","description":"private","credit_note":{"id":"cn","memo":"private"}}],
		"hosted_invoice_url":"private","invoice_pdf":"private","payment_attempts":[{"id":"private"}],
		"billing_address":{"city":"private"},"metadata":{"token":"private"},"memo":"private",
		"line_items":[
			{"id":"l1","start_date":"2026-10-01T00:00:00Z","end_date":"2026-11-01T00:00:00Z","quantity":0},
			{"id":"l2","start_date":"2026-11-01T00:00:00Z","end_date":"2026-12-01T00:00:00Z",
			 "name":"Data transfer","quantity":9007199254740993.00001,"subtotal":"12.34","adjusted_subtotal":"12.33997",
			 "credits_applied":"0.00003","partially_invoiced_amount":"0.01","amount":"12.33","grouping":"private","filter":"private",
			 "price":{"id":"p1","model_type":"unit","currency":"USD","unit_config":{"unit_amount":"0.00000092"},
			 "billable_metric":{"id":"m1"},"metadata":{"id":"private"}},
			 "sub_line_items":[{"type":"tier","quantity":1,"amount":"1.00","tier_config":{"first_unit":0,"last_unit":null,"unit_amount":"1.00"}}],
			 "adjustments":[{"id":"a1","adjustment_type":"minimum","minimum_amount":"0.01","amount":"0.00","reason":"private"}],
			 "tax_amounts":[{"amount":"0.20","tax_rate_percentage":null}]},
			{"id":"l3","quantity":null,"start_date":null,"end_date":null}
		]
	}`
	c := invoiceTestClient(t, "/v1/invoices/i1", url.Values{"include_zero_quantity_line_items": {"true"}}, 200, body)
	from := time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC)
	q := Query{Window: Window{From: from, To: from.AddDate(0, 1, 0)}, CustomerID: "c1", InvoiceID: "i1", Limit: 7}
	page, err := c.InvestigateInvoices(t.Context(), q)
	if err != nil || len(page.Items) != 1 || page.HasMore {
		t.Fatalf("page = %+v, err = %v", page, err)
	}
	r := page.Items[0]
	d := r.Data.(InvoiceEvidence)
	if r.ID != "i1" || !r.At.Equal(q.To) || r.SubscriptionID != "s1" || d.SubscriptionID == nil || *d.SubscriptionID != "s1" ||
		d.Total != "12.3400" || d.AmountDue != "2.00" || d.HiddenLineItemCount != 2 || !d.LineItemsIncomplete || d.DueDate != nil || len(d.LineItems) != 3 ||
		d.InvoiceDateInWindow == nil || *d.InvoiceDateInWindow || d.ServicePeriodInWindow == nil || *d.ServicePeriodInWindow ||
		d.ServicePeriodOverlapsWindow == nil || !*d.ServicePeriodOverlapsWindow {
		t.Fatalf("unexpected invoice %+v", d)
	}
	lines := d.LineItems
	if lines[0].OverlapsWindow == nil || *lines[0].OverlapsWindow || lines[1].InWindow == nil || !*lines[1].InWindow ||
		lines[2].OverlapsWindow != nil || lines[2].Quantity != nil {
		t.Fatalf("unexpected lines %+v", lines)
	}
	data, err := json.Marshal(d)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(data), "private") {
		t.Fatalf("sensitive fields in %s", data)
	}
	for _, want := range []string{`"quantity":0`, `"quantity":9007199254740993.00001`, `"unit_amount":"0.00000092"`, `"billable_metric":{"id":"m1"}`,
		`"percentage_discount":0.125`, `"minimum_amount":"5.10"`, `"adjusted_subtotal":"12.33997"`, `"credits_applied":"0.00003"`,
		`"adjustment_type":"minimum"`, `"tax_rate_percentage":null`, `"last_unit":null`, `"credit_note":{"id":"cn"}`, `"total":"1.11"`} {
		if !strings.Contains(string(data), want) {
			t.Errorf("missing %s in %s", want, data)
		}
	}
}

func TestInvestigateInvoicesOwnership(t *testing.T) {
	for _, tc := range []struct{ name, id, path, body string }{
		{"wrong customer", "i1", "/v1/invoices/i1", `{"id":"i1","customer":{"id":"private"}}`},
		{"unknown customer", "i1", "/v1/invoices/i1", `{"id":"i1","customer":null}`},
		{"mixed page", "", "/v1/invoices", `{"data":[{"id":"i1","customer":{"id":"c1"}},{"id":"i2","customer":{"id":"private"}}],"pagination_metadata":{"has_more":true,"next_cursor":"private"}}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c := invoiceTestClient(t, tc.path, nil, 200, tc.body)
			page, err := c.InvestigateInvoices(t.Context(), Query{CustomerID: "c1", InvoiceID: tc.id})
			if err != ErrOwnership || !reflect.DeepEqual(page, Records{}) {
				t.Fatalf("page = %+v, err = %v", page, err)
			}
		})
	}
}

func TestInvestigateInvoicesMissingLines(t *testing.T) {
	c := invoiceTestClient(t, "/v1/invoices/i1", nil, 200, `{"id":"i1","customer":{"id":"c1"},"line_items":null}`)
	page, err := c.InvestigateInvoices(t.Context(), Query{CustomerID: "c1", InvoiceID: "i1"})
	if err != nil || len(page.Items) != 1 {
		t.Fatalf("page = %+v, err = %v", page, err)
	}
	d := page.Items[0].Data.(InvoiceEvidence)
	if !d.LineItemsIncomplete || d.LineItems != nil || d.InvoiceDateInWindow != nil {
		t.Fatalf("unexpected missing detail flags %+v", d)
	}
}

func TestInvestigateInvoicesSDKError(t *testing.T) {
	c := invoiceTestClient(t, "/v1/invoices", nil, 403, `{"message":"private"}`)
	_, err := c.InvestigateInvoices(t.Context(), Query{CustomerID: "c1"})
	var sdkErr *orbsdk.Error
	if !errors.As(err, &sdkErr) || sdkErr.StatusCode != 403 {
		t.Fatalf("unexpected error %T", err)
	}
}
