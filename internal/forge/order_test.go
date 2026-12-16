package forge

import (
	"reflect"
	"testing"
	"time"
)

var orderBase = time.Date(2026, 12, 10, 12, 0, 0, 0, time.UTC)

func orderItem(number int, created, updated time.Duration) ChangeRequest {
	item := ChangeRequest{Ref: Ref{Repo: "acme/shop", Number: number}}

	if created != 0 {
		item.CreatedAt = orderBase.Add(-created)
	}

	if updated != 0 {
		item.UpdatedAt = orderBase.Add(-updated)
	}

	return item
}

func numbers(items []ChangeRequest) []int {
	got := make([]int, 0, len(items))

	for _, item := range items {
		got = append(got, item.Ref.Number)
	}

	return got
}

func TestSortItems(t *testing.T) {
	items := []ChangeRequest{
		orderItem(1, 30*time.Hour, 2*time.Hour),
		orderItem(2, 10*time.Hour, 5*time.Hour),
		orderItem(3, 50*time.Hour, 1*time.Hour),
		orderItem(4, 0, 3*time.Hour),
		orderItem(5, 20*time.Hour, 0),
	}

	tests := []struct {
		name  string
		order Order
		want  []int
	}{
		{name: "empty means updated desc", order: "", want: []int{3, 1, 4, 2, 5}},
		{name: "unknown means updated desc", order: "priority", want: []int{3, 1, 4, 2, 5}},
		{name: "updated desc", order: OrderUpdatedDesc, want: []int{3, 1, 4, 2, 5}},
		{name: "updated asc", order: OrderUpdatedAsc, want: []int{2, 4, 1, 3, 5}},
		{name: "created desc", order: OrderCreatedDesc, want: []int{2, 5, 1, 3, 4}},
		{name: "created asc", order: OrderCreatedAsc, want: []int{3, 1, 5, 2, 4}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := numbers(SortItems(items, tt.order)); !reflect.DeepEqual(got, tt.want) {
				t.Errorf("SortItems(%q) = %v, want %v", tt.order, got, tt.want)
			}
		})
	}
}

func TestSortItemsKeepsInputOrderOnTies(t *testing.T) {
	items := []ChangeRequest{
		orderItem(7, 4*time.Hour, 2*time.Hour),
		orderItem(3, 4*time.Hour, 1*time.Hour),
		orderItem(9, 4*time.Hour, 2*time.Hour),
		orderItem(1, 0, 0),
		orderItem(5, 0, 0),
	}

	tests := []struct {
		order Order
		want  []int
	}{
		{order: OrderUpdatedDesc, want: []int{3, 7, 9, 1, 5}},
		{order: OrderUpdatedAsc, want: []int{7, 9, 3, 1, 5}},
		{order: OrderCreatedDesc, want: []int{7, 3, 9, 1, 5}},
		{order: OrderCreatedAsc, want: []int{7, 3, 9, 1, 5}},
	}

	for _, tt := range tests {
		t.Run(string(tt.order), func(t *testing.T) {
			if got := numbers(SortItems(items, tt.order)); !reflect.DeepEqual(got, tt.want) {
				t.Errorf("SortItems(%q) = %v, want %v", tt.order, got, tt.want)
			}
		})
	}
}

func TestSortItemsDoesNotMutateInput(t *testing.T) {
	items := []ChangeRequest{
		orderItem(1, 30*time.Hour, 5*time.Hour),
		orderItem(2, 10*time.Hour, 1*time.Hour),
	}

	sorted := SortItems(items, OrderUpdatedDesc)

	if got := numbers(items); !reflect.DeepEqual(got, []int{1, 2}) {
		t.Errorf("input = %v after SortItems, want [1 2]", got)
	}

	sorted[0].Title = "changed"

	if items[1].Title != "" {
		t.Error("SortItems returned a slice sharing the input's backing array")
	}
}

func TestSortItemsEmpty(t *testing.T) {
	if got := SortItems(nil, OrderCreatedAsc); len(got) != 0 {
		t.Errorf("SortItems(nil) = %v, want empty", got)
	}
}
