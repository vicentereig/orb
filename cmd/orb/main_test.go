package main

import (
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/vicentereig/orb/internal/cli"
)

type memoryStore struct{ key string }

func (s *memoryStore) get() (string, error) { return s.key, nil }
func (s *memoryStore) save(k string) error  { s.key = k; return nil }
func (s *memoryStore) remove() error        { s.key = ""; return nil }

func command(t *testing.T, args string) cli.Command {
	t.Helper()
	c, err := cli.Parse(strings.Fields(args))
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func cleanEnv(t *testing.T) {
	for _, name := range []string{"ORB_API_KEY", "ORB_BASE_URL", "ORB_CUSTOM_HEADERS"} {
		t.Setenv(name, "")
		os.Unsetenv(name)
	}
}

type transport func(*http.Request) (*http.Response, error)

func (f transport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestAuthLifecycle(t *testing.T) {
	cleanEnv(t)
	store := &memoryStore{}
	original := http.DefaultTransport
	defer func() { http.DefaultTransport = original }()
	calls := 0
	http.DefaultTransport = transport(func(r *http.Request) (*http.Response, error) {
		calls++
		if r.URL.String() != "https://api.withorb.com/v1/ping" || r.Header.Get("Authorization") != "Bearer synthetic-new" {
			t.Error("wrong endpoint or credential")
		}
		return &http.Response{StatusCode: 200, Header: http.Header{"Content-Type": {"application/json"}}, Body: io.NopCloser(strings.NewReader(`{"response":"pong"}`)), Request: r}, nil
	})
	for _, step := range []struct{ args, key, want string }{
		{"auth status", "", "none"}, {"auth login", "synthetic-old", "keychain"}, {"auth login", "synthetic-new", "keychain"}, {"auth status", "", "keychain"}, {"ping", "", "pong"}, {"auth logout", "", "none"}, {"auth status", "", "none"},
	} {
		out, _, err := run(command(t, step.args), store, func() (string, error) { return step.key, nil })
		if err != nil || strings.Contains(out, "synthetic-") || !strings.Contains(out, step.want) {
			t.Fatalf("%s: %s %v", step.args, out, err)
		}
	}
	if _, _, err := run(command(t, "ping"), store, nil); err == nil || calls != 1 {
		t.Fatal("unexpected network access or missing credential error")
	}
}

func TestKeychainBoundaries(t *testing.T) {
	cleanEnv(t)
	store := &memoryStore{"synthetic-saved"}
	for _, args := range []string{"help auth", "version"} {
		if _, _, err := run(command(t, args), nil, nil); err != nil {
			t.Fatal(err)
		}
	}
	if _, _, err := run(command(t, "auth login"), store, func() (string, error) { return " ", nil }); err == nil || store.key != "synthetic-saved" {
		t.Fatal("blank input replaced key")
	}
	for _, g := range []cli.GlobalOptions{{BaseURL: "https://other.invalid"}, {}} {
		if g.BaseURL == "" {
			t.Setenv("ORB_BASE_URL", "https://other.invalid")
		}
		if _, err := resolve(g, store); err == nil {
			t.Fatal("custom endpoint accepted stored key")
		}
	}
	t.Setenv("ORB_API_KEY", "synthetic-env")
	if k, err := resolve(cli.GlobalOptions{}, nil); err != nil || k != "synthetic-env" {
		t.Fatal("environment precedence")
	}
	if k, err := resolve(cli.GlobalOptions{APIKey: "synthetic-flag"}, nil); err != nil || k != "synthetic-flag" {
		t.Fatal("flag precedence")
	}
}

func TestSDKFilters(t *testing.T) {
	cleanEnv(t)
	t.Setenv("ORB_API_KEY", "synthetic-env")
	for _, tc := range []struct {
		args, path string
		query      map[string]string
	}{
		{"subscriptions list --customer-id c --status active --billing-entity-id be", "subscriptions", map[string]string{"customer_id[]": "c", "status": "active", "billing_entity_id": "be"}},
		{"subscriptions list --external-customer-id ext", "subscriptions", map[string]string{"external_customer_id[]": "ext"}},
		{"invoices list --billing-entity-id=be --status paid", "invoices", map[string]string{"billing_entity_id": "be", "status": "paid"}},
		{"invoices summary --billing-entity-id be --status issued", "invoices/summary", map[string]string{"billing_entity_id": "be", "status": "issued"}},
		{"invoices get --id inv", "invoices/inv", nil},
		{"credit-notes list --billing-entity-id be", "credit_notes", map[string]string{"billing_entity_id": "be"}},
		{"metrics list --status=draft", "metrics", map[string]string{"status": "draft"}},
		{"events backfills list --customer-id c --status reflected", "events/backfills", map[string]string{"customer_id": "c", "status": "reflected"}},
	} {
		t.Run(tc.args, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Method != "GET" || r.URL.Path != "/v1/"+tc.path || r.Header.Get("Authorization") != "Bearer synthetic-env" {
					t.Errorf("unexpected request %s", r.URL)
				}
				for k, v := range tc.query {
					if r.URL.Query().Get(k) != v {
						t.Errorf("expected %s=%s in %s", k, v, r.URL)
					}
				}
				w.Header().Set("Content-Type", "application/json")
				fmt.Fprint(w, `{"data":[],"pagination_metadata":{"has_more":false}}`)
			}))
			defer server.Close()
			t.Setenv("ORB_BASE_URL", server.URL+"/v1/")
			out, _, err := run(command(t, tc.args), nil, nil)
			if err != nil || !strings.Contains(out, `"success":true`) {
				t.Fatalf("%s %v", out, err)
			}
		})
	}
}

func TestEventFilterLimits(t *testing.T) {
	cleanEnv(t)
	for _, args := range []string{"events search --customer-id c", "events volume --from 2026-01-01 --id evt", "events backfills list --status invalid", "events backfills get --id b --customer-id c", "auth login --api-key synthetic-value"} {
		if _, err := cli.Parse(strings.Fields(args)); err == nil {
			t.Errorf("accepted %s", args)
		}
	}
	path := t.TempDir() + "/ids"
	if err := os.WriteFile(path, []byte(strings.Repeat("event\n", 500)), 0600); err != nil {
		t.Fatal(err)
	}
	c := command(t, "events search --id extra")
	c.IDsFile = path
	c.Globals.BaseURL = "http://127.0.0.1:0/"
	c.Globals.APIKey = "synthetic-key"
	out, _, err := run(c, nil, nil)
	if err != nil || !strings.Contains(out, "at most 500") {
		t.Fatalf("expected limit error, got %s %v", out, err)
	}
}

func TestStoredKeyNeverFollowsRedirects(t *testing.T) {
	cleanEnv(t)
	previous := http.DefaultTransport
	defer func() { http.DefaultTransport = previous }()
	calls := 0
	http.DefaultTransport = transport(func(r *http.Request) (*http.Response, error) {
		calls++
		if calls > 1 {
			t.Error("redirect followed")
			return nil, fmt.Errorf("unexpected redirect")
		}
		return &http.Response{StatusCode: 302, Header: http.Header{"Location": {"https://other.invalid/"}}, Body: io.NopCloser(strings.NewReader("")), Request: r}, nil
	})
	out, _, err := run(command(t, "ping"), &memoryStore{"synthetic-saved"}, nil)
	if calls != 1 || err != nil || strings.Contains(out, "synthetic-saved") || !strings.Contains(out, `"success":false`) {
		t.Fatalf("unexpected redirect handling %v %s", err, out)
	}
}
