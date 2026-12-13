package orbclient

import (
	"encoding/json"
	"errors"
	"time"

	"github.com/orbcorp/orb-go/packages/pagination"
)

type Window struct {
	From, To time.Time
}

// Query identifies a single request in a customer investigation.
type Query struct {
	Window
	CustomerID, InvoiceID, Currency, SubscriptionID, Cursor string
	Limit                                                   int
}

type Records struct {
	Items      []Record
	HasMore    bool
	NextCursor string
}

// Record holds sorting and join keys separately from the allowlisted report data.
type Record struct {
	ID             string
	At             time.Time
	SubscriptionID string
	Overlap        bool
	Data           any
}

func investigationPage[T any](page *pagination.Page[T], err error) (Records, error) {
	if err != nil {
		return Records{}, err
	}
	if page == nil || page.JSON.Data.IsNull() || page.JSON.Data.IsInvalid() || page.PaginationMetadata.JSON.HasMore.IsNull() || page.PaginationMetadata.JSON.HasMore.IsInvalid() {
		return Records{}, errors.New("missing or invalid investigation page")
	}
	return Records{
		Items:      make([]Record, 0, len(page.Data)),
		HasMore:    page.PaginationMetadata.HasMore,
		NextCursor: page.PaginationMetadata.NextCursor,
	}, nil
}

func optionalField[T any](v T, field interface {
	IsNull() bool
	IsInvalid() bool
}) *T {
	if field.IsNull() || field.IsInvalid() {
		return nil
	}
	return &v
}

// The SDK converts these fields to float64. Read only the original numeric
// token so long decimals survive and missing or null amounts stay unknown.
func exactNumber(raw string) *json.Number {
	var n *json.Number
	if raw == "" || json.Unmarshal([]byte(raw), &n) != nil {
		return nil
	}
	return n
}
