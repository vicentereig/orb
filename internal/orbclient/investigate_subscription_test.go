package orbclient

import (
	"context"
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

func subscriptionQuery() Query {
	offset := time.FixedZone("test", 3600)
	return Query{
		Window: Window{
			From: time.Date(2026, 3, 29, 0, 0, 0, 0, offset),
			To:   time.Date(2026, 4, 2, 1, 0, 0, 123000000, offset),
		},
		CustomerID: "cus", SubscriptionID: "sub", Currency: "custom/unit", Limit: 5, Cursor: "cursor1",
	}
}

func subscriptionServer(t *testing.T, path string, query url.Values, body string) *Client {
	t.Helper()
	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		if r.Method != http.MethodGet || r.URL.Path != path || !reflect.DeepEqual(r.URL.Query(), query) {
			t.Errorf("got %s %s, expected GET %s?%s", r.Method, r.URL, path, query.Encode())
		}
		w.Header().Set("Content-Type", "application/json")
		io.WriteString(w, body)
	}))
	t.Cleanup(func() {
		server.Close()
		if n := calls.Load(); n != 1 {
			t.Errorf("expected one request, got %d", n)
		}
	})
	return New("test-key", server.URL)
}

func checkSubscriptionJSON(t *testing.T, r Record, fields ...string) {
	t.Helper()
	raw, err := json.Marshal(r.Data)
	if err != nil {
		t.Fatal(err)
	}
	s := string(raw)
	if strings.Contains(s, "private") || r.ID == "" || !strings.Contains(s, `"id":"`+r.ID+`"`) {
		t.Fatalf("unsafe or unidentified record %s", s)
	}
	for _, field := range fields {
		if !strings.Contains(s, field) {
			t.Errorf("missing %s in %s", field, s)
		}
	}
}

const subscriptionTestPrice = `{"id":"price1","currency":"custom/unit","model_type":"unit",
	"unit_config":{"unit_amount":"0.00000000000000000001"},"price_type":"usage_price",
	"billable_metric":{"id":"metric1"},"metadata":{"secret":"private"},"name":"private"}`

func TestInvestigateSubscriptionsOverlap(t *testing.T) {
	client := subscriptionServer(t, "/subscriptions", url.Values{
		"customer_id[]": {"cus"}, "status[]": {"active", "ended", "upcoming"}, "cursor": {"cursor1"}, "limit": {"5"},
	}, `{"data":[
		{"id":"past","status":"ended","start_date":"2025-12-01T00:00:00Z","end_date":"2026-03-28T23:00:00Z","plan":null},
		{"id":"ended","status":"ended","start_date":"2026-01-01T00:00:00Z","end_date":"2026-03-29T22:00:00Z",
		 "customer":{"id":"cus","email":"private","portal_url":"https://private.invalid"},
		 "plan":{"id":"plan","version":4,"currency":"custom/unit","minimum_amount":"32.00","description":"private","prices":[`+subscriptionTestPrice+`]},
		 "price_intervals":[{"id":"interval","start_date":"2026-02-01T00:00:00Z","end_date":null,"filter":"private","price":`+subscriptionTestPrice+`}]},
		{"id":"active","status":"active","start_date":"2026-03-28T23:00:00Z","end_date":null},
		{"id":"future","status":"upcoming","start_date":"2026-04-02T00:00:00.123Z","end_date":null},
		{"id":"empty","status":"ended","start_date":"2026-04-01T00:00:00Z","end_date":"2026-04-01T00:00:00Z"}
	],"pagination_metadata":{"has_more":true,"next_cursor":"cursor2"}}`)
	page, err := client.InvestigateSubscriptions(t.Context(), subscriptionQuery())
	if err != nil || len(page.Items) != 5 || !page.HasMore || page.NextCursor != "cursor2" {
		t.Fatalf("page %+v, error %v", page, err)
	}
	for i, want := range []bool{false, true, true, false, false} {
		item := page.Items[i]
		if item.Overlap != want || item.ID != item.SubscriptionID || item.At.IsZero() {
			t.Errorf("unexpected subscription %+v", item)
		}
	}
	checkSubscriptionJSON(t, page.Items[0], `"plan":null`, `"overlaps_window":false`)
	checkSubscriptionJSON(t, page.Items[1], `"version":4`, `"minimum_amount":"32.00"`, `"historical_pricing_uncertain":true`,
		`"prices":[{"id":"price1"`, `"price_intervals":[{"id":"interval"`, `"price":{"id":"price1"`,
		`"billable_metric_id":"metric1"`, `"unit_amount":"0.00000000000000000001"`)
	checkSubscriptionJSON(t, page.Items[2], `"end_date":null`)
}

func TestInvestigateScheduleOverlap(t *testing.T) {
	client := subscriptionServer(t, "/subscriptions/sub/schedule", url.Values{
		"cursor": {"cursor1"}, "limit": {"5"}, "start_date[lt]": {"2026-04-02T00:00:00.123Z"},
	}, `{"data":[
		{"start_date":"2025-12-01T00:00:00Z","end_date":"2026-03-28T23:00:00Z"},
		{"start_date":"2026-03-01T00:00:00Z","end_date":"2026-03-31T00:00:00Z","plan":{"id":"plan","name":"private"}},
		{"start_date":"2026-03-31T00:00:00Z","end_date":null,"plan":null},
		{"start_date":"2026-04-02T00:00:00.123Z","end_date":null}
	],"pagination_metadata":{"has_more":true,"next_cursor":"cursor2"}}`)
	page, err := client.InvestigateSchedule(t.Context(), subscriptionQuery())
	if err != nil || len(page.Items) != 2 || !page.HasMore || page.NextCursor != "cursor2" || page.Items[0].ID == page.Items[1].ID {
		t.Fatalf("page %+v, error %v", page, err)
	}
	checkSubscriptionJSON(t, page.Items[0], `"subscription_id":"sub"`, `"plan_id":"plan"`, `"historical_pricing_uncertain":true`)
	checkSubscriptionJSON(t, page.Items[1], `"plan_id":null`, `"end_date":null`)
}

func TestInvestigateUsageDaily(t *testing.T) {
	client := subscriptionServer(t, "/subscriptions/sub/usage", url.Values{
		"timeframe_start": {"2026-03-28T23:00:00Z"}, "timeframe_end": {"2026-04-02T00:00:00.123Z"},
		"granularity": {"day"}, "view_mode": {"periodic"},
	}, `{"data":[
		{"billable_metric":{"id":"metric1","name":"private"},"view_mode":"periodic","usage":[
			{"timeframe_start":"2026-03-29T00:00:00+01:00","timeframe_end":"2026-03-30T00:00:00+02:00","quantity":9007199254740993.004},
			{"timeframe_start":"2026-03-30T00:00:00+02:00","timeframe_end":"2026-03-31T00:00:00+02:00","quantity":null},
			{"timeframe_start":"2026-03-31T00:00:00+02:00","timeframe_end":"2026-04-01T00:00:00+02:00","quantity":0}
		]},
		{"billable_metric":{"id":"metric2"},"view_mode":"periodic","usage":[]}
	]}`)
	q := subscriptionQuery()
	page, err := client.InvestigateUsage(t.Context(), q)
	if err != nil || len(page.Items) != 2 || page.Items[0].ID == page.Items[1].ID || !page.Items[0].At.Equal(q.From) {
		t.Fatalf("page %+v, error %v", page, err)
	}
	checkSubscriptionJSON(t, page.Items[0], `"subscription_id":"sub"`, `"billable_metric_id":"metric1"`, `"view_mode":"periodic"`,
		`"timeframe_start":"2026-03-29T00:00:00+01:00"`, `"timeframe_end":"2026-03-30T00:00:00+02:00"`,
		`"quantity":9007199254740993.004`, `"quantity":null`, `"quantity":0`)
	checkSubscriptionJSON(t, page.Items[1], `"usage":[]`)
}

func TestInvestigateCostsCumulative(t *testing.T) {
	client := subscriptionServer(t, "/subscriptions/sub/costs", url.Values{
		"timeframe_start": {"2026-03-28T23:00:00Z"}, "timeframe_end": {"2026-04-02T00:00:00.123Z"},
		"currency": {"custom/unit"}, "view_mode": {"cumulative"},
	}, `{"data":[
		{"timeframe_start":"2026-03-01T00:00:00Z","timeframe_end":"2026-03-30T00:00:00Z","subtotal":"3.141592653589793238","total":"32.00",
		 "per_price_costs":[{"price_id":"price1","price":`+subscriptionTestPrice+`,"quantity":null,"subtotal":"2.00","total":"2.00"},
		 {"price_id":"price2","quantity":12345678901234567.0001,"subtotal":"1.141592653589793238","total":"30.00"}]},
		{"timeframe_start":"2026-03-01T00:00:00Z","timeframe_end":"2026-03-31T00:00:00Z","subtotal":"4.00","total":"32.00"},
		{"timeframe_start":"2026-04-01T00:00:00Z","timeframe_end":"2026-04-02T00:00:00Z","subtotal":"0","total":"32.00","per_price_costs":[]}
	]}`)
	page, err := client.InvestigateCosts(t.Context(), subscriptionQuery())
	if err != nil || len(page.Items) != 3 || page.Items[0].ID == page.Items[1].ID || !page.Items[0].At.Before(page.Items[1].At) {
		t.Fatalf("page %+v, error %v", page, err)
	}
	checkSubscriptionJSON(t, page.Items[0], `"subscription_id":"sub"`, `"currency":"custom/unit"`, `"view_mode":"cumulative"`,
		`"timeframe_start":"2026-03-01T00:00:00Z"`, `"subtotal":"3.141592653589793238"`, `"total":"32.00"`,
		`"price_id":"price1"`, `"billable_metric_id":"metric1"`, `"quantity":null`, `"quantity":12345678901234567.0001`)
	checkSubscriptionJSON(t, page.Items[2], `"timeframe_start":"2026-04-01T00:00:00Z"`, `"per_price_costs":[]`)
}

func TestInvestigateSubscriptionError(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusForbidden)
		io.WriteString(w, `{"message":"private"}`)
	}))
	defer server.Close()
	client := New("test-key", server.URL)
	_, err := client.InvestigateUsage(t.Context(), subscriptionQuery())
	var sdkErr *orbsdk.Error
	if !errors.As(err, &sdkErr) || sdkErr.StatusCode != http.StatusForbidden {
		t.Fatalf("expected SDK error, got %T", err)
	}
}

func TestInvestigateSubscriptionRecordIdentity(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case strings.HasSuffix(r.URL.Path, "/usage"):
			io.WriteString(w, `{"data":[{"billable_metric":{"id":"m"},"usage":[],"view_mode":"periodic"}]}`)
		case strings.HasSuffix(r.URL.Path, "/schedule"):
			io.WriteString(w, `{"data":[{"plan":{"id":"p"},"start_date":"2026-03-01T00:00:00Z","end_date":null}],"pagination_metadata":{"has_more":false}}`)
		case strings.HasSuffix(r.URL.Path, "/costs"):
			io.WriteString(w, `{"data":[{"timeframe_start":"2026-03-01T00:00:00Z","timeframe_end":"2026-03-31T00:00:00Z","total":"0"}]}`)
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	client := New("test-key", server.URL)
	for _, fetch := range []func(context.Context, Query) (Records, error){
		client.InvestigateUsage, client.InvestigateSchedule, client.InvestigateCosts,
	} {
		q := subscriptionQuery()
		read := func() string {
			t.Helper()
			page, err := fetch(t.Context(), q)
			if err != nil || len(page.Items) != 1 || page.Items[0].SubscriptionID != q.SubscriptionID {
				t.Fatalf("page %+v, error %v", page, err)
			}
			return page.Items[0].ID
		}
		id := read()
		q.Cursor = "cursor2"
		if id == "" || read() != id {
			t.Fatalf("unstable record ID %q", id)
		}
		q.SubscriptionID = "another"
		if read() == id {
			t.Fatalf("shared record ID %q across subscriptions", id)
		}
	}
	q := subscriptionQuery()
	first, err := client.InvestigateCosts(t.Context(), q)
	if err != nil {
		t.Fatal(err)
	}
	q.Currency = "EUR"
	second, err := client.InvestigateCosts(t.Context(), q)
	if err != nil || first.Items[0].ID == second.Items[0].ID {
		t.Fatalf("expected different cost records across units, got %+v and %+v, error %v", first, second, err)
	}
}
