package orbclient

import (
	"context"
	"encoding/json"
	"fmt"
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

func contextTestQuery() Query {
	return Query{
		Window: Window{
			From: time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC),
			To:   time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC),
		},
		CustomerID: "cust", Currency: "tokens", Cursor: "page+2", Limit: 10,
	}
}

func contextTestPage(t *testing.T, fetch func(*Client, context.Context, Query) (Records, error), q Query, path string, filters url.Values, data string, count int) []Record {
	t.Helper()
	filters.Set("cursor", "page+2")
	filters.Set("limit", "10")
	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		if r.Method != http.MethodGet || r.URL.Path != "/v1/"+path || !reflect.DeepEqual(r.URL.Query(), filters) {
			t.Errorf("unexpected request %s %s, want GET /v1/%s?%s", r.Method, r.URL, path, filters.Encode())
		}
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprintf(w, `{"data":%s,"pagination_metadata":{"has_more":true,"next_cursor":"page3"}}`, data)
	}))
	defer server.Close()
	page, err := fetch(New("test", server.URL+"/v1/"), t.Context(), q)
	if err != nil {
		t.Fatal(err)
	}
	if calls.Load() != 1 || !page.HasMore || page.NextCursor != "page3" || len(page.Items) != count {
		t.Fatalf("got %d requests, page %+v", calls.Load(), page)
	}
	return page.Items
}

func checkContextData(t *testing.T, record Record, want string) {
	t.Helper()
	data, err := json.Marshal(record.Data)
	if err != nil {
		t.Fatal(err)
	}
	decode := func(s string) any {
		t.Helper()
		decoder := json.NewDecoder(strings.NewReader(s))
		decoder.UseNumber()
		var result any
		if err := decoder.Decode(&result); err != nil {
			t.Fatal(err)
		}
		return result
	}
	if !reflect.DeepEqual(decode(string(data)), decode(want)) {
		t.Errorf("got %s, want %s", data, want)
	}
}

func TestInvestigateCreditsAllBlocks(t *testing.T) {
	q := contextTestQuery()
	items := contextTestPage(t, (*Client).InvestigateCredits, q, "customers/cust/credits",
		url.Values{"currency": {"tokens"}, "include_all_blocks": {"true"}}, `[
			{"id":"block","status":"expired","balance":0,"maximum_initial_balance":1200.01234567890123456789,
			"per_unit_cost_basis":"0.00100","effective_date":"2026-01-01T00:00:00Z","expiry_date":null,
			"credit_block_source":"commitment","credit_commitment":{"id":"cc","subscription_id":"sub"},
			"metadata":{"email":"private"},"filters":[{"values":["private"]}]}
		]`, 1)
	if items[0].ID != "block" || items[0].SubscriptionID != "sub" || !items[0].At.Before(q.From) || items[0].At.IsZero() {
		t.Fatalf("wrong credit keys %+v", items[0])
	}
	checkContextData(t, items[0], `{
		"id":"block","status":"expired","balance":0,"maximum_initial_balance":1200.01234567890123456789,
		"currency":"tokens","per_unit_cost_basis":"0.00100","effective_date":"2026-01-01T00:00:00Z","expiry_date":null,
		"credit_block_source":"commitment","credit_commitment_id":"cc","subscription_id":"sub","allocation_item_id":null
	}`)
}

func TestInvestigateLedgerExplicitLinks(t *testing.T) {
	q := contextTestQuery()
	q.InvoiceID = "do-not-infer"
	q.From = q.From.Add(time.Millisecond).In(time.FixedZone("offset", 3600))
	q.To = q.To.Add(time.Nanosecond)
	items := contextTestPage(t, (*Client).InvestigateLedger, q, "customers/cust/credits/ledger",
		url.Values{"currency": {"tokens"}, "created_at[gte]": {"2026-11-01T00:00:00.001Z"}, "created_at[lt]": {"2026-12-01T00:00:00.000000001Z"}}, `[
			{"id":"dec","entry_type":"decrement","entry_status":"committed","created_at":"2026-11-01T00:00:00.001Z",
			"credit_block":{"id":"b1"},"currency":"tokens","amount":0.12345678901234567890,"starting_balance":3,"ending_balance":2.87654321098765432110,
			"invoice_id":"inv","price_id":"price","description":"private","actor":{"type":"user","email":"private"},"metadata":{"note":"private"}},
			{"id":"inc","entry_type":"increment","entry_status":"pending","created_at":"2026-11-02T00:00:00Z",
			"currency":"tokens","amount":4,"created_invoices":[{"id":"new1","hosted_invoice_url":"private","customer":{"email":"private"}},{"id":"new2"}]},
			{"id":"unlinked","entry_type":"decrement","entry_status":"committed","created_at":"2026-11-03T00:00:00Z",
			"currency":"tokens","invoice_id":null,"price_id":null,"amount":1}
		]`, 3)
	if items[0].ID != "dec" || !items[0].At.Equal(q.From) {
		t.Fatalf("wrong ledger keys %+v", items[0])
	}
	checkContextData(t, items[0], `{
		"id":"dec","entry_type":"decrement","entry_status":"committed","created_at":"2026-11-01T00:00:00.001Z",
		"credit_block_id":"b1","currency":"tokens","amount":0.12345678901234567890,"starting_balance":3,"ending_balance":2.87654321098765432110,
		"invoice_id":"inv","price_id":"price","created_invoice_ids":null,"new_block_expiry_date":null
	}`)
	checkContextData(t, items[1], `{
		"id":"inc","entry_type":"increment","entry_status":"pending","created_at":"2026-11-02T00:00:00Z",
		"currency":"tokens","amount":4,"created_invoice_ids":["new1","new2"],"invoice_id":null,"price_id":null,
		"credit_block_id":null,"starting_balance":null,"ending_balance":null,"new_block_expiry_date":null
	}`)
	checkContextData(t, items[2], `{
		"id":"unlinked","entry_type":"decrement","entry_status":"committed","created_at":"2026-11-03T00:00:00Z",
		"currency":"tokens","amount":1,"created_invoice_ids":null,"invoice_id":null,"price_id":null,
		"credit_block_id":null,"starting_balance":null,"ending_balance":null,"new_block_expiry_date":null
	}`)
}

func TestInvestigateAlertsScope(t *testing.T) {
	q := contextTestQuery()
	items := contextTestPage(t, (*Client).InvestigateAlerts, q, "alerts", url.Values{"customer_id": {"cust"}},
		`[{"id":"a","created_at":"2025-01-01T00:00:00Z","type":"credit_balance_depleted","enabled":false,
		"customer":{"id":"cust","external_customer_id":"private"},"currency":"tokens","thresholds":null,"subscription":null}]`, 1)
	checkContextData(t, items[0], `{
		"id":"a","created_at":"2025-01-01T00:00:00Z","type":"credit_balance_depleted","enabled":false,
		"currency":"tokens","thresholds":null,"subscription_id":null,"plan_id":null,"metric_id":null
	}`)
	q.SubscriptionID = "sub"
	items = contextTestPage(t, (*Client).InvestigateAlerts, q, "alerts", url.Values{"subscription_id": {"sub"}},
		`[{"id":"a2","created_at":"2026-11-01T00:00:00Z","type":"usage_exceeded","enabled":true,
		"subscription":{"id":"sub"},"plan":{"id":"plan","name":"private"},"metric":{"id":"m"},"grouping_keys":["private"],
		"currency":null,"thresholds":[{"value":100.000000000000000001,"extra":"private"}]}]`, 1)
	if items[0].ID != "a2" || items[0].SubscriptionID != "sub" || !items[0].At.Equal(q.From) {
		t.Fatalf("wrong alert keys %+v", items[0])
	}
	checkContextData(t, items[0], `{
		"id":"a2","created_at":"2026-11-01T00:00:00Z","type":"usage_exceeded","enabled":true,
		"currency":null,"thresholds":[{"value":100.000000000000000001}],"subscription_id":"sub","plan_id":"plan","metric_id":"m"
	}`)
}

func TestInvestigateBackfillsScopeAndOverlap(t *testing.T) {
	q := contextTestQuery()
	contextTestPage(t, (*Client).InvestigateBackfills, q, "events/backfills", url.Values{"customer_id": {"cust"}}, `[
		{"id":"ends","customer_id":"cust","timeframe_start":"2026-10-01T00:00:00Z","timeframe_end":"2026-11-01T00:00:00Z"},
		{"id":"starts","customer_id":"cust","timeframe_start":"2026-12-01T00:00:00Z","timeframe_end":"2026-12-02T00:00:00Z"},
		{"id":"other","customer_id":"other","timeframe_start":"2026-11-02T00:00:00Z","timeframe_end":"2026-11-03T00:00:00Z"},
		{"id":"global","customer_id":null,"timeframe_start":"2026-11-02T00:00:00Z","timeframe_end":"2026-11-03T00:00:00Z"}
	]`, 0)
	items := contextTestPage(t, (*Client).InvestigateBackfills, q, "events/backfills", url.Values{"customer_id": {"cust"}}, `[
		{"id":"span","customer_id":"cust","created_at":"2026-12-03T00:00:00Z","status":"reflected",
		"timeframe_start":"2026-10-01T00:00:00Z","timeframe_end":"2026-12-02T00:00:00Z",
		"events_ingested":0,"replace_existing_events":false,"deprecation_filter":"private","reverted_at":null,"close_time":null}
	]`, 1)
	if !items[0].Overlap || items[0].ID != "span" || !items[0].At.After(q.To) {
		t.Fatalf("wrong backfill keys %+v", items[0])
	}
	checkContextData(t, items[0], `{
		"id":"span","customer_id":"cust","created_at":"2026-12-03T00:00:00Z","status":"reflected",
		"timeframe_start":"2026-10-01T00:00:00Z","timeframe_end":"2026-12-02T00:00:00Z",
		"events_ingested":0,"replace_existing_events":false,"reverted_at":null,"close_time":null
	}`)
}

func TestInvestigateContextSDKError(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusForbidden)
		fmt.Fprint(w, `{"message":"private"}`)
	}))
	defer server.Close()
	client := New("test", server.URL+"/v1/")
	for _, fetch := range []func(context.Context, Query) (Records, error){
		client.InvestigateCredits, client.InvestigateLedger, client.InvestigateAlerts, client.InvestigateBackfills,
	} {
		page, err := fetch(t.Context(), contextTestQuery())
		if sdkErr, ok := err.(*orbsdk.Error); !ok || sdkErr.StatusCode != http.StatusForbidden || len(page.Items) != 0 {
			t.Fatalf("expected original SDK forbidden error and empty page, got %T, %+v", err, page)
		}
	}
}

func TestInvestigateContextRejectsInvalidPages(t *testing.T) {
	q := contextTestQuery()
	q.SubscriptionID = "sub"
	for _, tc := range []struct {
		name  string
		fetch func(*Client, context.Context, Query) (Records, error)
		data  string
	}{
		{"missing list", (*Client).InvestigateCredits, "null"},
		{"ledger customer mismatch", (*Client).InvestigateLedger, `[{"id":"dec","entry_type":"decrement","customer":{"id":"other"}}]`},
		{"alert customer mismatch", (*Client).InvestigateAlerts, `[{"id":"a","customer":{"id":"other"}}]`},
		{"alert subscription mismatch", (*Client).InvestigateAlerts, `[{"id":"a","subscription":{"id":"other"}}]`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				fmt.Fprintf(w, `{"data":%s,"pagination_metadata":{"has_more":false}}`, tc.data)
			}))
			defer server.Close()
			page, err := tc.fetch(New("test", server.URL+"/v1/"), t.Context(), q)
			if err == nil || len(page.Items) != 0 {
				t.Fatalf("expected error and empty page, got %v, %+v", err, page)
			}
		})
	}
}
