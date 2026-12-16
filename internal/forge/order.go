package forge

import (
	"slices"
	"time"
)

// Order is the order a forge returns list items in; "" and unknown values mean OrderUpdatedDesc.
type Order string

const (
	OrderUpdatedDesc Order = "updated-desc"
	OrderUpdatedAsc  Order = "updated-asc"
	OrderCreatedDesc Order = "created-desc"
	OrderCreatedAsc  Order = "created-asc"
)

func SortItems(items []ChangeRequest, order Order) []ChangeRequest {
	sorted := slices.Clone(items)
	date, descending := order.key()

	slices.SortStableFunc(sorted, func(a, b ChangeRequest) int {
		return compareDates(date(a), date(b), descending)
	})

	return sorted
}

func (o Order) key() (date func(ChangeRequest) time.Time, descending bool) {
	switch o {
	case OrderUpdatedAsc:
		return updatedAt, false
	case OrderCreatedDesc:
		return createdAt, true
	case OrderCreatedAsc:
		return createdAt, false
	}

	return updatedAt, true
}

func updatedAt(c ChangeRequest) time.Time {
	return c.UpdatedAt
}

func createdAt(c ChangeRequest) time.Time {
	return c.CreatedAt
}

func compareDates(a, b time.Time, descending bool) int {
	switch {
	case a.IsZero() && b.IsZero():
		return 0
	case a.IsZero():
		return 1
	case b.IsZero():
		return -1
	case descending:
		return b.Compare(a)
	}

	return a.Compare(b)
}
