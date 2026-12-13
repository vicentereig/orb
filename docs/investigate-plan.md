# Plan for `orb investigate`

Research and design · 13 December 2026 · [orb-go v1.152.0](https://github.com/orbcorp/orb-go/tree/v1.152.0) · Implemented · [Current behavior](search-and-filters.md#investigate-a-customers-bill)

## What the report should answer

For one customer and a specified period, show which invoices Orb dated in that period, what each invoice charged for, and which usage, adjustments and credits support the explanation. Keep an evidence trail from each finding to Orb resource IDs and dates. Distinguish billed totals, balances due and observed usage. Payment settlement and a causal explanation for every price difference are outside the first release.

**Start with invoices.** Show invoice number, status, currency, service dates, subtotal, total and amount due. Under each invoice, show line descriptions, quantities, prices, adjustments, credits applied and taxes where present. Keep the full invoice total intact even if only some lines overlap the requested window. Separate drafts and voids from issued or paid invoices. Do not combine money across currencies or assume the amount due was paid.

## Command contract

- Require exactly one of `--customer-id` and `--external-customer-id`, plus `--from` and `--to`. Resolve the customer once. Reuse the canonical ID on subsequent requests.
- Interpret a date as midnight UTC, matching `internal/cli.parseTime`. Accept RFC3339 offsets and normalize both bounds to UTC. Reject empty or reversed windows. Include the start and exclude the end. Echo the resolved bounds and customer timezone. A UTC month may cut across local billing days.
- Default invoice scope is **invoice date**. Label this explicitly in every report. A November service period billed on December 1 can be absent from a November invoice search. An empty list means no invoices dated in the window if paging completed.
- Include optional `--invoice-id` in the first release. Fetch that invoice instead of listing by date, verify customer ownership before emitting data, and flag service or invoice dates outside the requested window. Keep usage scoped to the requested dates. If ownership cannot be established, stop without disclosing invoice details.
- Honor the existing auth precedence, endpoint safeguards, `--pretty` and overall `--timeout`. Auto-page within a bounded budget. Reject ambiguous per-list `--cursor` and redundant `--all`. Document `--limit` as page size and `--max-pages` as a cap per collection. Do not overload existing commands.

## Evidence and request order

| Step | Source and implementation | Interpretation |
| --- | --- | --- |
| 1. Identify | [Customer by external ID](https://docs.withorb.com/api-reference/customer/fetch-customer-by-external-id) or Orb ID. Retain ID, external ID, timezone and currency. | Exclude emails, addresses, portal links, payment data and arbitrary metadata. |
| 2. Establish invoices | [List invoices](https://docs.withorb.com/api-reference/invoice/list-invoices) with customer ID, `invoice_date[gte]` and `invoice_date[lt]`, or [fetch one](https://docs.withorb.com/api-reference/invoice/fetch-invoice). Request zero-quantity lines and explicitly include issued, paid, synced, draft and void statuses. Orb omits drafts and voids by default. Label drafts provisional. List already returns full invoices. | Inspect line dates and hidden line count. Flag missing detail. Retain credit note references and subscription IDs. Use Orb decimal strings, never floating-point currency arithmetic. |
| 3. Establish subscriptions | [List subscriptions](https://docs.withorb.com/api-reference/subscription/list-subscriptions) for the customer across statuses. Use start/end overlap locally and retain invoice-linked subscriptions separately. | Include ended subscriptions. Creation date is insufficient. Prefer billed line prices and dated price intervals for historical context. Embedded plan details describe the returned subscription state. |
| 4. Explain trends | For each overlapping subscription, request [usage](https://docs.withorb.com/api-reference/subscription/fetch-subscription-usage) at day granularity and [costs](https://docs.withorb.com/api-reference/subscription/fetch-subscription-costs) with both UTC bounds. | Keep Orb's returned windows, metric IDs, price IDs and units. Do not request one series per metric. Preserve ungrouped usage. A grouped drill-down requires both metric ID and grouping key. |
| 5. Trace credits | Use line-level credits first. Add the [credit ledger](https://docs.withorb.com/api-reference/credit/fetch-customer-credits-ledger) with creation bounds and explicit currency or pricing unit. | Distinguish posted entries from effective dates and pending changes. Link only with explicit references. A current balance cannot reconstruct a historical balance. Do not subtract credits from invoice totals a second time. |
| 6. Add context | [Backfills](https://docs.withorb.com/api-reference/event/list-backfills) scoped to the customer, filtered locally by timeframe overlap. List [alerts](https://docs.withorb.com/api-reference/alert/list-alerts) separately by customer and subscription, deduplicating by alert ID. | Label backfill status and scope. Customer-only results may omit account-wide backfills. Alert configurations do not prove an alert fired. Neither source proves why an invoice changed. |

### Rules that prevent misleading totals

- Request cumulative cost snapshots explicitly. [Orb’s cost semantics](https://docs.withorb.com/api-reference/customer/fetch-customer-costs) allow the first snapshot to include costs before the query and reset at billing boundaries. Group snapshots by subscription, unit and billing-period start. Never sum them or subtract across periods. Treat minimums and discounts as invoice evidence when present.
- Use daily periodic usage for activity and label the view. Day boundaries follow the customer timezone. Do not sum distinct-user counts, maxima or overlapping price series into a monthly quantity. Preserve missing data as unknown. Use invoice quantities for what was billed.
- Match on explicit IDs, currency and compatible periods. Record unmatched evidence separately. Allow one-off invoices and multiple subscriptions. Do not infer direct attribution from names or similar dates. Never add customer costs to subscription costs.
- No raw event discovery. [Event search](https://docs.withorb.com/api-reference/event/search-events) requires known IDs. Keep this as a separate drill-down. Exclude account-wide ingestion volume from customer findings.

## Output and failure handling

Keep the existing JSON envelope. Put a short summary first in `data`, followed by the customer, invoice evidence, subscriptions, usage, costs, ledger and optional context. Give each section a state of `complete`, `partial`, `unavailable` or `skipped`, plus record count, scope and safe reason codes. Empty completed results are distinct from missing data. Record schema version, retrieval time, window, invoice selection, request count and incomplete sections under `meta`. Sort by timestamp and stable ID. A multi-request report is a snapshot assembled over time.

Exit behavior for this command only:

| Exit | Envelope | Condition |
| --- | --- | --- |
| 0 | success true | All requested evidence complete, including valid empty results |
| 2 | success true, meta.partial true | Usable report with gaps, truncation or a failed enrichment |
| 1 | success false | Invalid input, authentication failure, unresolved customer, ownership failure or no usable primary invoice response |

Stop on authentication failure. If access to optional data is denied, retain the evidence already collected and mark the gap. Propagate deadlines to all calls. Never print raw SDK errors, response bodies, headers, credentials or URLs containing sensitive data.

## Implementation and acceptance checks

1. **Contract and invoice slice.** Extend `internal/cli/parser.go`, `cmd/orb/main.go` and `internal/app/help.go`. Add a typed investigation service in `internal/investigate/report.go` and map SDK responses to narrow report types in `internal/orbclient/investigate.go`. Reuse the SDK client. Avoid parsing JSON from current app methods. Add a dedicated strict upper bound without changing existing inclusive flags. Accept when both identities resolve correctly, an out-of-window invoice can be inspected safely, cross-customer requests disclose nothing, and all statuses and hidden lines are represented accurately.
2. **Bounded collection.** Follow [pagination metadata](https://docs.withorb.com/api-reference/pagination) with unchanged filters. Detect repeating or missing cursors, deduplicate by ID and record truncation. Start with 20 records per page, 10 pages per collection, 50 HTTP attempts overall including retries, sequential calls and the existing 60-second timeout. These are the initial CLI defaults. Prioritize primary evidence. Review [rate limits](https://docs.withorb.com/api-reference/rate-limits) and the SDK retry policy. Count attempts in the transport. Pace analytics independently of concurrency, starting at one request per second for unknown account tiers. The SDK defaults to two retries. Keep retries within the deadline and avoid nested retry loops. Accept when cancellation, 429s and page caps cannot silently produce complete results.
3. **Usage and cost evidence.** Add subscriptions, embedded plans, daily series and stable joins. For one page each of invoices and subscriptions and N overlapping subscriptions, the core cost is 3 + 2N logical reads for a single currency, before retries. Request each additional pricing unit separately. Where plan transitions matter, page the [subscription schedule](https://docs.withorb.com/api-reference/subscription/fetch-subscription-schedule) and cache [plan versions](https://docs.withorb.com/api-reference/plan/fetch-plan-version) by ID and version only when known. Mark historical pricing uncertain when the schedule lacks a version. Accept when multi-period, DST, ended subscription, minimum charge, non-additive usage, multiple currency and one-off invoice fixtures retain the correct boundaries without double counting.
4. **Credits and context.** Add ledger, [credit blocks](https://docs.withorb.com/api-reference/credit/fetch-customer-credit-balance), alerts and backfills after the core report. Request all blocks including those effective before the start. Support `--currency` to select a pricing unit for costs and credits. Treat prepaid deductions as credit usage and deduplicate entries spanning blocks by ledger entry ID. Verify pricing-unit coverage, ledger links and customer-scoped backfill behavior before declaring coverage complete. Accept when unavailable context preserves the invoice evidence and neither pending credits nor a configured alert become asserted charges.
5. **Release gate.** Extend `cmd/orb/main_test.go` and `internal/cli/parser_test.go`. Exercise the compiled CLI against a local HTTP server with synthetic credentials and fixtures in `cmd/orb/testdata/investigate/`. Verify actual query strings, page continuation, section states, exit codes, redaction, deterministic ordering and request budgets. Use sanitized VCR recordings only if authorized fixtures are available. Run `go test ./...`, `go test -race ./...` and `go vet ./...`. Update structured help and the search guide after implementation.

## Decisions to revisit after fixture tests

Measure response size and latency before raising the budgets. Verify how historical price changes and custom credit units appear on representative invoices. For a future service-period search, page the customer’s invoices without invoice-date bounds and select overlapping line dates locally. Flag undated lines and incomplete scans. Do not rely on an arbitrary lookback or promise complete coverage from an invoice-date query.
