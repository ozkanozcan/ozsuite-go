package paypal

import (
	"slices"
	"strings"
	"time"
)

// InvoiceStatuses are the statuses InvoiceSearchFilters.Status accepts.
var InvoiceStatuses = []string{
	"DRAFT", "SENT", "SCHEDULED", "PAID", "MARKED_AS_PAID", "CANCELLED", "REFUNDED", "PARTIALLY_PAID",
	"PARTIALLY_REFUNDED", "MARKED_AS_REFUNDED", "UNPAID", "PAYMENT_PENDING", "AUTO_CANCELLED", "PAID_EXTERNAL",
	"REFUNDED_EXTERNAL", "SHARED",
}

// InvoiceDateTypes are the date types InvoiceSearchFilters.DateRange accepts.
var InvoiceDateTypes = []string{"invoice_date", "due_date", "payment_date", "creation_date"}

// InvoiceSearchFilters builds the body of the invoice search (InvoiceSearch\Filters). Methods chain;
// the first invalid input is reported by Payload (and so by SearchInvoices).
type InvoiceSearchFilters struct {
	filters Object
	err     error
}

// NewInvoiceSearchFilters returns an empty filter set.
func NewInvoiceSearchFilters() *InvoiceSearchFilters { return &InvoiceSearchFilters{filters: Object{}} }

func (f *InvoiceSearchFilters) set(key string, value any) *InvoiceSearchFilters {
	f.filters[key] = value

	return f
}

func (f *InvoiceSearchFilters) fail(err error) *InvoiceSearchFilters {
	if f.err == nil {
		f.err = err
	}

	return f
}

// RecipientEmail filters by the recipient's email address.
func (f *InvoiceSearchFilters) RecipientEmail(email string) *InvoiceSearchFilters {
	return f.set("recipient_email", email)
}

// RecipientFirstName filters by the recipient's first name.
func (f *InvoiceSearchFilters) RecipientFirstName(name string) *InvoiceSearchFilters {
	return f.set("recipient_first_name", name)
}

// RecipientLastName filters by the recipient's last name.
func (f *InvoiceSearchFilters) RecipientLastName(name string) *InvoiceSearchFilters {
	return f.set("recipient_last_name", name)
}

// RecipientBusinessName filters by the recipient's business name.
func (f *InvoiceSearchFilters) RecipientBusinessName(name string) *InvoiceSearchFilters {
	return f.set("recipient_business_name", name)
}

// InvoiceNumber filters by invoice number.
func (f *InvoiceSearchFilters) InvoiceNumber(number string) *InvoiceSearchFilters {
	return f.set("invoice_number", number)
}

// Status filters by status; each must be one of InvoiceStatuses.
func (f *InvoiceSearchFilters) Status(statuses ...string) *InvoiceSearchFilters {
	for _, status := range statuses {
		if !slices.Contains(InvoiceStatuses, status) {
			return f.fail(invalidf("status should be always one of these: %s", strings.Join(InvoiceStatuses, ",")))
		}
	}

	return f.set("status", statuses)
}

// ReferenceOrMemo filters by reference, or by memo when memo is true.
func (f *InvoiceSearchFilters) ReferenceOrMemo(text string, memo bool) *InvoiceSearchFilters {
	if memo {
		return f.set("memo", text)
	}

	return f.set("reference", text)
}

// CurrencyCode filters by currency.
func (f *InvoiceSearchFilters) CurrencyCode(currency string) *InvoiceSearchFilters {
	return f.set("currency_code", strings.ToUpper(currency))
}

// AmountRange filters by total amount. start and end are decimal strings and start must not exceed end.
func (f *InvoiceSearchFilters) AmountRange(start, end, currency string) *InvoiceSearchFilters {
	lower, err := parseDecimal(start)
	if err != nil {
		return f.fail(err)
	}
	upper, err := parseDecimal(end)
	if err != nil {
		return f.fail(err)
	}
	if lower.Cmp(upper) > 0 {
		return f.fail(invalidf("Starting amount should always be less than end amount!"))
	}
	currency = strings.ToUpper(currency)
	decimals := Decimals(currency)

	return f.set("total_amount_range", Object{
		"lower_amount": Object{"currency_code": currency, "value": formatRat(lower, decimals)},
		"upper_amount": Object{"currency_code": currency, "value": formatRat(upper, decimals)},
	})
}

// point is a parsed date: either a calendar date or an instant.
type point struct {
	t       time.Time
	dateOnl bool
}

func parsePoint(value string) (point, error) {
	value = strings.TrimSpace(value)
	if t, err := time.Parse(time.RFC3339, value); err == nil {
		return point{t: t.UTC()}, nil
	}
	if t, err := time.Parse("2006-01-02", value); err == nil {
		return point{t: t, dateOnl: true}, nil
	}
	if t, err := time.Parse("2006-01-02T15:04:05", value); err == nil {
		return point{t: t}, nil
	}

	return point{}, invalidf("'%s' is not a valid date.", value)
}

func (p point) instant(endOfDay bool) time.Time {
	if !p.dateOnl {
		return p.t
	}
	if endOfDay {
		return p.t.Add(23*time.Hour + 59*time.Minute + 59*time.Second)
	}

	return p.t
}

// DateRange filters by a date range. dateType is one of InvoiceDateTypes. start and end are RFC 3339
// times, YYYY-MM-DD dates or YYYY-MM-DDTHH:MM:SS (UTC). Payment and creation dates are sent as times
// covering whole days; invoice and due dates as dates. start must not be after end.
func (f *InvoiceSearchFilters) DateRange(start, end, dateType string) *InvoiceSearchFilters {
	if !slices.Contains(InvoiceDateTypes, dateType) {
		return f.fail(invalidf("date type should be always one of these: %s", strings.Join(InvoiceDateTypes, ",")))
	}
	from, err := parsePoint(start)
	if err != nil {
		return f.fail(err)
	}
	to, err := parsePoint(end)
	if err != nil {
		return f.fail(err)
	}
	key := dateType + "_range"
	if dateType == "payment_date" || dateType == "creation_date" {
		a, b := from.instant(false), to.instant(true)
		if a.After(b) {
			return f.fail(invalidf("Starting date should always be less than the end date!"))
		}

		return f.set(key, Object{"start": zulu(a), "end": zulu(b)})
	}
	a, b := from.t.UTC().Format("2006-01-02"), to.t.UTC().Format("2006-01-02")
	if a > b {
		return f.fail(invalidf("Starting date should always be less than the end date!"))
	}

	return f.set(key, Object{"start": a, "end": b})
}

// Archived filters archived invoices (true), unarchived ones (false), or both (nil).
func (f *InvoiceSearchFilters) Archived(archived *bool) *InvoiceSearchFilters {
	return f.set("archived", archived)
}

// Fields limits the fields of the answer.
func (f *InvoiceSearchFilters) Fields(fields ...string) *InvoiceSearchFilters {
	return f.set("fields", fields)
}

// Payload returns the request body, or the first invalid input.
func (f *InvoiceSearchFilters) Payload() (Object, error) {
	if f.err != nil {
		return nil, f.err
	}

	return copyObject(f.filters), nil
}
