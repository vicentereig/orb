# Orb search and filter coverage

Reviewed on December 13, 2026 against [Orb’s OpenAPI specification](https://docs.withorb.com/api-reference/orb-openapi.json) and [orb-go v1.152.0](https://github.com/orbcorp/orb-go/tree/v1.152.0). All 29 existing API operations still have matching routes. The SDK upgrade from v1.77.0 required changes to invoice retrieval and to customer and status filters.

## Investigate a customer's bill

`orb investigate` is read-only. Supply one customer identifier (`--customer-id` or `--external-customer-id`) and a window (`--from` and `--to`). The start is included and the end excluded. Dates mean midnight UTC. RFC3339 timestamps can specify an offset. Daily usage follows the customer’s local day boundaries.

**Start with the invoice.** By default the command lists invoices dated in the window, including provisional drafts and voids. A bill issued in December for November activity might fall outside a November query. Add `--invoice-id` to fetch one specific invoice, regardless of its date. The command checks customer ownership and keeps the original window for analytics. Invoice totals cover the entire bill. The report flags service periods and lines that extend outside the window.

**Read the summary.** Each entry in `data.summary.invoices` separates the invoice total from the balance due. Follow IDs into `data.sections.<section>.items`. Related usage requires a matching subscription, metric and overlapping line period. Related ledger entries require explicit invoice references and can include pending activity. These links provide context. They do not prove which events produced a charge.

**Check the evidence.** The report includes subscriptions, dated prices, plan schedules, daily periodic usage, cumulative costs, credit blocks, ledger entries, alert configurations and customer-specific backfills. Where multiple schedule phases overlap, the CLI fetches each known subscription plan version once as a catalog reference. Orb does not supply historical version numbers on schedule entries. Some price models expose only common price fields and the billed line amounts. Do not sum cumulative cost snapshots or add daily distinct counts to estimate monthly usage.

`--currency` selects a single pricing unit for costs and credits. Otherwise, costs use the overlapping price intervals, falling back to plan and customer currency. Credits use the discovered units and customer currency. Check `meta.cost_units_by_subscription` and `meta.credit_units`. An empty unit requests Orb’s default. Use an explicit unit for other prepaid balances. Each ledger window uses entry creation time. Block balances and alert configurations reflect the time of the request.

**Check completeness.** Exit 0 means the requested collections completed, 2 means a partial report is available and 1 means failure. Inspect `meta.incomplete_sections` and the affected section’s `issues`. A skipped section had no applicable requests. A completed empty section differs from an unavailable one. An authentication or invoice ownership failure suppresses the report.

Pagination is automatic with 20 records per page and 10 pages per collection by default. Change these with `--limit` (1–100) and `--max-pages`. The whole report allows 50 HTTP attempts including retries. Requests run sequentially, with analytics starts spaced at least one second apart. `--timeout` defaults to 60 seconds. Narrow the date range or select a specific invoice if the report reaches a limit. Use `orb help investigate --pretty` for the flag list.

## Finding events

[Event search](https://docs.withorb.com/api-reference/event/search-events) looks up 1–500 known, case-sensitive event IDs. Supply repeated `--id` flags, an `--ids-file` with comma or newline separators, or both. The CLI counts the combined input. The default window covers the previous week. Set `--from` (inclusive) and `--to` (exclusive) for older events.

For discovery by customer, event name or property, use Orb’s [Events Query Explorer](https://docs.withorb.com/events-and-metrics/query-explorer). Time alone cannot identify individual events through the search endpoint. [Event volume](https://docs.withorb.com/api-reference/event/get-event-volume) returns hourly account totals. It requires `--from` and accepts `--to`.

## Filter coverage

Use `orb help <topic> --pretty` for flag names. List commands return one page at a time. Use `--limit` and `--cursor` for pagination. Creation and invoice date bounds in the CLI are inclusive.

| Command | CLI filters and lookups | Additional API capabilities outside the CLI |
| --- | --- | --- |
| [customers](https://docs.withorb.com/api-reference/customer/list-customers) | Creation dates, get by ID or external ID | Strict date bounds. No documented name, email or metadata filter |
| [customers credits](https://docs.withorb.com/api-reference/credit/fetch-customer-credit-balance) | Customer, currency, include all blocks | Effective dates |
| [customers credit-ledger](https://docs.withorb.com/api-reference/credit/fetch-customer-credits-ledger) | Customer, currency, entry type and status | Creation dates, minimum amount |
| [subscriptions list](https://docs.withorb.com/api-reference/subscription/list-subscriptions) | Customer and plan IDs or external IDs, status, creation dates, billing entity | Multiple customers or statuses in one request |
| [subscriptions usage](https://docs.withorb.com/api-reference/subscription/fetch-subscription-usage) | Subscription, timeframe, metric, dimensions, grouping, granularity and view mode | See API for valid combinations |
| [invoices list](https://docs.withorb.com/api-reference/invoice/list-invoices) and [summary](https://docs.withorb.com/api-reference/invoice/list-invoices-summary) | Customer ID or external ID, subscription, status, invoice dates, billing entity | Multiple statuses, due dates, amount bounds, recurring flag and date type |
| [credit-notes list](https://docs.withorb.com/api-reference/credit-note/list-credit-notes) | Creation dates and billing entity | Strict date bounds |
| [plans](https://docs.withorb.com/api-reference/plan/list-plans) and [metrics](https://docs.withorb.com/api-reference/metric/list-metrics) | Creation dates and status | Strict date bounds |
| [prices](https://docs.withorb.com/api-reference/price/list-prices) | Get by ID or external ID, list by page | No further list filters in this SDK |
| [events backfills list](https://docs.withorb.com/api-reference/event/list-backfills) | Customer ID and status (pending, reflected, pending_revert, reverted) | All SDK list filters covered |
| alerts list | Customer ID or external ID, subscription and creation dates | See the OpenAPI specification for date comparisons |

Billing entity uses `--billing-entity-id`. Supply a single value for each filter except event search IDs. Repeating other flags can replace earlier values.
