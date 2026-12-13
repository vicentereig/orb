package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
)

func TestInvestigateCLI(t *testing.T) {
	bin := filepath.Join(t.TempDir(), "orb")
	if b, err := exec.Command("go", "build", "-o", bin, ".").CombinedOutput(); err != nil {
		t.Fatalf("%v %s", err, b)
	}
	invoices, err := os.ReadFile("testdata/investigate/invoices.json")
	if err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct {
		name, flags string
		code        int
		expect      []string
	}{
		{"complete", "--external-customer-id ext --pretty", 0, []string{"9007199254740993.125", "inv_1", "inv_2", "metric_1", "18.00", "sub_1", "related_usage_series", "related_ledger_entries", "block_units", "plan/version/2"}},
		{"ownership", "--customer-id cus_1 --invoice-id wrong", 1, []string{"ownership_mismatch"}},
		{"specific", "--customer-id cus_1 --invoice-id one", 0, []string{`"invoice_date_in_window":false`, `"invoice_selection":"invoice_id"`}},
		{"page-limit", "--customer-id cus_1 --max-pages 1", 2, []string{"page_limit", "inv_2"}},
		{"cursor-loop", "--customer-id cus_1", 2, []string{"invalid_cursor"}},
		{"denied", "--customer-id cus_1", 2, []string{"http_403", "unavailable"}},
		{"unauthorized", "--customer-id cus_1", 1, []string{"authentication_failed"}},
		{"budget", "--customer-id cus_1 --max-pages 100", 2, []string{"request_budget"}},
		{"rate-limit", "--customer-id cus_1", 2, []string{"http_429"}},
		{"late-failure", "--customer-id cus_1", 2, []string{"http_500", "inv_2"}},
		{"deadline", "--customer-id cus_1 --timeout 400ms", 2, []string{"deadline"}},
	} {
		t.Run(test.name, func(t *testing.T) {
			var calls atomic.Int32
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				n := calls.Add(1)
				if r.Method != "GET" || r.Header.Get("Authorization") != "Bearer synthetic-local-key" {
					t.Error("wrong method or authorization")
				}
				w.Header().Set("Content-Type", "application/json")
				query := r.URL.Query()
				switch r.URL.Path {
				case "/v1/customers/cus_1", "/v1/customers/external_customer_id/ext":
					fmt.Fprint(w, `{"id":"cus_1","external_customer_id":"ext","currency":"USD","timezone":"Europe/Madrid","email":"omit-me","metadata":{"x":"omit-me"}}`)
				case "/v1/invoices/wrong":
					fmt.Fprint(w, `{"id":"wrong","customer":{"id":"foreign"},"invoice_number":"omit-me"}`)
				case "/v1/invoices/one":
					fmt.Fprint(w, `{"id":"one","customer":{"id":"cus_1"},"status":"paid","invoice_date":"2026-04-01T00:00:00Z","line_items":[],"total":"0","currency":"EUR"}`)
				case "/v1/invoices":
					if query.Get("customer_id") != "cus_1" || query.Get("invoice_date[lt]") != "2026-04-01T00:00:00Z" || query.Get("invoice_date[gte]") != "2026-03-01T00:00:00Z" {
						t.Error(r.URL)
					}
					switch test.name {
					case "complete", "page-limit", "cursor-loop", "late-failure":
						if test.name == "late-failure" && query.Get("cursor") != "" {
							w.Header().Set("X-Should-Retry", "false")
							w.WriteHeader(500)
							fmt.Fprint(w, `{"detail":"omit-me"}`)
							return
						}
						if query.Get("cursor") == "" || test.name == "cursor-loop" {
							w.Write(invoices)
							return
						}
						if query.Get("cursor") != "page-2" {
							t.Error("unexpected cursor")
						}
						fmt.Fprint(w, `{"data":[{"id":"inv_1","customer":{"id":"cus_1"},"invoice_date":"2026-03-01T00:00:00Z","status":"draft","currency":"EUR","total":"0","line_items":[]}],"pagination_metadata":{"has_more":false}}`)
					case "budget":
						fmt.Fprintf(w, `{"data":[],"pagination_metadata":{"has_more":true,"next_cursor":"%d"}}`, n)
					default:
						fmt.Fprint(w, emptyPage)
					}
				case "/v1/subscriptions":
					if test.name == "deadline" {
						<-r.Context().Done()
						return
					}
					if test.name == "complete" || test.name == "page-limit" || test.name == "cursor-loop" {
						fmt.Fprint(w, `{"data":[{"id":"sub_1","customer":{"id":"cus_1"},"status":"ended","start_date":"2025-01-01T00:00:00Z","end_date":"2026-03-31T00:00:00Z","plan":{"id":"plan","currency":"block_units","version":2}}],"pagination_metadata":{"has_more":false}}`)
						return
					}
					fmt.Fprint(w, emptyPage)
				case "/v1/subscriptions/sub_1/usage":
					fmt.Fprint(w, `{"data":[{"billable_metric":{"id":"metric_1","name":"Calls"},"view_mode":"periodic","usage":[{"quantity":7,"timeframe_start":"2026-03-20T23:00:00Z","timeframe_end":"2026-03-21T23:00:00Z"}]}]}`)
				case "/v1/subscriptions/sub_1/costs":
					if query.Get("currency") != "block_units" {
						t.Error("wrong cost unit")
					}
					fmt.Fprint(w, `{"data":[{"timeframe_start":"2026-02-26T00:00:00Z","timeframe_end":"2026-03-02T00:00:00Z","total":"18.00","per_price_costs":[]}]}`)
				case "/v1/customers/cus_1/credits/ledger":
					if test.name == "complete" && query.Get("currency") == "block_units" {
						fmt.Fprint(w, `{"data":[{"id":"entry_1","entry_type":"decrement","entry_status":"committed","invoice_id":"inv_2","currency":"block_units","created_at":"2026-03-25T00:00:00Z","amount":7}],"pagination_metadata":{"has_more":false}}`)
						return
					}
					if test.name == "rate-limit" {
						w.Header().Set("Retry-After-Ms", "10")
						w.WriteHeader(429)
						fmt.Fprint(w, `{"detail":"omit-me"}`)
						return
					}
					if test.name == "denied" || test.name == "unauthorized" {
						code := 403
						if test.name == "unauthorized" {
							code = 401
						}
						w.WriteHeader(code)
						fmt.Fprint(w, `{"detail":"omit-me synthetic-local-key"}`)
						return
					}
					fmt.Fprint(w, emptyPage)
				case "/v1/subscriptions/sub_1/schedule":
					fmt.Fprint(w, `{"data":[{"plan":{"id":"previous"},"start_date":"2025-01-01T00:00:00Z","end_date":"2026-03-10T00:00:00Z"},{"plan":{"id":"plan"},"start_date":"2026-03-10T00:00:00Z","end_date":null}],"pagination_metadata":{"has_more":false}}`)
				case "/v1/plans/plan/versions/2":
					fmt.Fprint(w, `{"version":2,"prices":[],"metadata":"omit-me"}`)
				case "/v1/customers/cus_1/credits", "/v1/alerts", "/v1/events/backfills":
					fmt.Fprint(w, emptyPage)
				default:
					t.Errorf("unexpected request %s", r.URL)
					w.WriteHeader(404)
				}
			}))
			defer server.Close()
			args := strings.Fields("investigate --from 2026-03-01 --to 2026-04-01 " + test.flags)
			cmd := exec.Command(bin, args...)
			cmd.Env = append(os.Environ(), "ORB_CUSTOM_HEADERS=", "ORB_API_KEY=synthetic-local-key", "ORB_BASE_URL="+server.URL+"/v1/")
			raw, err := cmd.CombinedOutput()
			var exit *exec.ExitError
			code := 0
			if errors.As(err, &exit) {
				code = exit.ExitCode()
			} else if err != nil {
				t.Fatal(err)
			}
			out := string(raw)
			var env struct {
				Success bool
				Meta    struct {
					Partial  bool
					Requests int32 `json:"request_count"`
				}
				Data json.RawMessage
			}
			if code != test.code || json.Unmarshal(raw, &env) != nil || env.Success != (code != 1) || env.Meta.Partial != (code == 2) || env.Meta.Requests != calls.Load() {
				t.Fatalf("exit %d, calls %d, output %s", code, calls.Load(), out)
			}
			if strings.Contains(out, "omit-me") || strings.Contains(out, "synthetic-local-key") || code == 1 && string(env.Data) != "null" {
				t.Fatal("sensitive or failed evidence exposed")
			}
			for _, want := range test.expect {
				if !strings.Contains(out, want) {
					t.Fatalf("missing %s: %s", want, out)
				}
			}
			if test.name == "complete" && strings.Index(out, "inv_1") > strings.Index(out, "inv_2") {
				t.Error("invoices not sorted")
			}
			if test.name == "rate-limit" && calls.Load() != 9 {
				t.Errorf("expected 7 requests plus 2 retries, got %d", calls.Load())
			}
			if test.name == "budget" && calls.Load() != 50 {
				t.Errorf("attempts %d", calls.Load())
			}
			if test.name == "ownership" && calls.Load() != 2 {
				t.Error("continued after ownership mismatch")
			}
		})
	}
}

const emptyPage = `{"data":[],"pagination_metadata":{"has_more":false}}`
