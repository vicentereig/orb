package cli

import (
	"errors"
	"fmt"
	"strings"
)

func parseInvestigation(args []string, g GlobalOptions) (Command, error) {
	if g.All || g.Cursor != "" || g.Raw || g.Verbose {
		return Command{}, errors.New("investigate does not support --cursor, --all, --raw or --verbose")
	}
	if g.Limit > 100 || g.Timeout <= 0 {
		return Command{}, errors.New("investigate requires --limit between 1 and 100 and a positive --timeout")
	}
	if g.MaxPages == 0 {
		g.MaxPages = 10
	}
	cmd := Command{Name: "investigate", Resource: "customers", Operation: "investigate", Globals: g}
	seen := map[string]bool{}
	for i := 0; i < len(args); i++ {
		name, value, inline := strings.Cut(args[i], "=")
		switch name {
		case "--customer-id", "--external-customer-id", "--invoice-id", "--currency", "--from", "--to":
		default:
			return Command{}, errors.New("unexpected investigate argument. See orb help investigate")
		}
		if seen[name] {
			return Command{}, fmt.Errorf("duplicate %s", name)
		}
		seen[name] = true
		if !inline && i+1 < len(args) {
			i++
			value = args[i]
		}
		if strings.TrimSpace(value) == "" || strings.HasPrefix(value, "--") {
			return Command{}, fmt.Errorf("%s requires a value", name)
		}
		switch name {
		case "--customer-id":
			cmd.CustomerID = value
		case "--external-customer-id":
			cmd.ExternalCustomerID = value
		case "--invoice-id":
			cmd.InvoiceID = value
		case "--currency":
			cmd.Currency = value
		case "--from", "--to":
			t, err := parseTime(value)
			if err != nil {
				return Command{}, fmt.Errorf("%s requires YYYY-MM-DD or RFC3339", name)
			}
			t = t.UTC()
			if name == "--from" {
				cmd.From = &t
			} else {
				cmd.To = &t
			}
		}
	}
	if (cmd.CustomerID == "") == (cmd.ExternalCustomerID == "") {
		return Command{}, errors.New("investigate requires exactly one of --customer-id and --external-customer-id")
	}
	if cmd.From == nil || cmd.To == nil || !cmd.From.Before(*cmd.To) {
		return Command{}, errors.New("investigate requires --from and --to with --from before --to")
	}
	return cmd, nil
}
