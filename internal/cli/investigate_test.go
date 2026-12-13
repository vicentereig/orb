package cli

import (
	"strings"
	"testing"
	"time"
)

func TestInvestigateParser(t *testing.T) {
	c, err := Parse(strings.Fields("investigate --external-customer-id=ext --from 2026-03-01T01:00:00+01:00 --to 2026-04-01 --invoice-id inv --currency EUR"))
	if err != nil || c.ExternalCustomerID != "ext" || c.InvoiceID != "inv" || c.Currency != "EUR" || c.Globals.MaxPages != 10 || c.From.Location() != time.UTC || c.From.Hour() != 0 {
		t.Fatalf("unexpected command %+v %v", c, err)
	}
	for _, args := range []string{"", "--customer-id c", "--customer-id c --to 2026-03-01 --from 2026-03-01", "--from 2026-03-01 --to 2026-04-01", "--customer-id c --from bogus --to 2026-03-01"} {
		if _, err := Parse(strings.Fields("investigate " + args)); err == nil {
			t.Errorf("accepted %q", args)
		}
	}
	for _, args := range []string{"--external-customer-id x", "--customer-id c", "--limit 101", "--all", "--cursor next", "--invoice-id=", "--currency --invoice-id", "--timeout 0s", "--status foo", "--from 2026-01-01"} {
		if _, err := Parse(strings.Fields("investigate --customer-id c --from 2026-01-01 --to 2026-02-01 " + args)); err == nil {
			t.Errorf("accepted %q", args)
		}
	}
}
