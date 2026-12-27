// Code generated from sqlc's request by github.com/epistemer/models. DO NOT EDIT.

package models

import (
	"context"

	"github.com/epistemer/models/column"
	"github.com/epistemer/models/listing"
)

var _ column.Kind // the import stays when no view has a column of a kind

// Listings is the listing methods of Queries, one per view.
type Listings interface {
	ListShopOrderListView(ctx context.Context, src listing.Source) ([]ShopOrderListView, int64, error)
	ListShopCustomerListView(ctx context.Context, src listing.Source) ([]ShopCustomerListView, int64, error)
	ListPartitionView(ctx context.Context, src listing.Source) ([]PartitionView, int64, error)
}

var _ Listings = (*Queries)(nil)

// ListShopOrderListView returns the rows of shop_order_list_view
// that src selects, and how many rows its search and filters match (-1 when
// the query sets NoTotal).
func (q *Queries) ListShopOrderListView(ctx context.Context, src listing.Source) ([]ShopOrderListView, int64, error) {
	if src == nil {
		panic("models: ListShopOrderListView: src is nil")
	}
	lq := src.ListingQuery()
	rowsSQL, countSQL, args, err := listing.Build(lq, "shop_order_list_view", []string{
		"id",
		"status",
		"placed_at",
		"email",
	})
	if err != nil {
		return nil, 0, err
	}
	rows, err := q.db.Query(ctx, rowsSQL, args...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	var items []ShopOrderListView
	for rows.Next() {
		var i ShopOrderListView
		if err := rows.Scan(
			&i.ID,
			&i.Status,
			&i.PlacedAt,
			&i.Email,
		); err != nil {
			return nil, 0, err
		}
		items = append(items, i)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, 0, err
	}
	// A query that doesn't want the total gets -1 (A6).
	if lq.NoTotal {
		return items, -1, nil
	}
	// The rows tell the total when they end the listing.
	n := len(items)
	if (lq.Limit == 0 || n < lq.Limit) && (lq.Offset == 0 || n > 0) {
		return items, int64(lq.Offset + n), nil
	}
	var total int64
	if err := q.db.QueryRow(ctx, countSQL, args...).Scan(&total); err != nil {
		return nil, 0, err
	}
	if n > 0 && total < int64(lq.Offset+n) {
		total = int64(lq.Offset + n)
	}
	return items, total, nil
}

// ListShopCustomerListView returns the rows of shop_customer_list_view
// that src selects, and how many rows its search and filters match (-1 when
// the query sets NoTotal).
func (q *Queries) ListShopCustomerListView(ctx context.Context, src listing.Source) ([]ShopCustomerListView, int64, error) {
	if src == nil {
		panic("models: ListShopCustomerListView: src is nil")
	}
	lq := src.ListingQuery()
	rowsSQL, countSQL, args, err := listing.Build(lq, "shop_customer_list_view", []string{
		"id",
		"full_name",
		"email",
		"statuses",
	})
	if err != nil {
		return nil, 0, err
	}
	rows, err := q.db.Query(ctx, rowsSQL, args...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	var items []ShopCustomerListView
	for rows.Next() {
		var i ShopCustomerListView
		if err := rows.Scan(
			&i.ID,
			&i.FullName,
			&i.Email,
			&i.Statuses,
		); err != nil {
			return nil, 0, err
		}
		items = append(items, i)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, 0, err
	}
	// A query that doesn't want the total gets -1 (A6).
	if lq.NoTotal {
		return items, -1, nil
	}
	// The rows tell the total when they end the listing.
	n := len(items)
	if (lq.Limit == 0 || n < lq.Limit) && (lq.Offset == 0 || n > 0) {
		return items, int64(lq.Offset + n), nil
	}
	var total int64
	if err := q.db.QueryRow(ctx, countSQL, args...).Scan(&total); err != nil {
		return nil, 0, err
	}
	if n > 0 && total < int64(lq.Offset+n) {
		total = int64(lq.Offset + n)
	}
	return items, total, nil
}

// ListPartitionView returns the rows of partition_view
// that src selects, and how many rows its search and filters match (-1 when
// the query sets NoTotal).
func (q *Queries) ListPartitionView(ctx context.Context, src listing.Source) ([]PartitionView, int64, error) {
	if src == nil {
		panic("models: ListPartitionView: src is nil")
	}
	lq := src.ListingQuery()
	rowsSQL, countSQL, args, err := listing.Build(lq, "partition_view", []string{
		"name",
		"parent",
		"from_day",
		"until_day",
		"state",
		"closed_at",
		"row_count",
		"size_bytes",
		"tablespace",
	})
	if err != nil {
		return nil, 0, err
	}
	rows, err := q.db.Query(ctx, rowsSQL, args...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	var items []PartitionView
	for rows.Next() {
		var i PartitionView
		if err := rows.Scan(
			&i.Name,
			&i.Parent,
			&i.FromDay,
			&i.UntilDay,
			&i.State,
			&i.ClosedAt,
			&i.RowCount,
			&i.SizeBytes,
			&i.Tablespace,
		); err != nil {
			return nil, 0, err
		}
		items = append(items, i)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, 0, err
	}
	// A query that doesn't want the total gets -1 (A6).
	if lq.NoTotal {
		return items, -1, nil
	}
	// The rows tell the total when they end the listing.
	n := len(items)
	if (lq.Limit == 0 || n < lq.Limit) && (lq.Offset == 0 || n > 0) {
		return items, int64(lq.Offset + n), nil
	}
	var total int64
	if err := q.db.QueryRow(ctx, countSQL, args...).Scan(&total); err != nil {
		return nil, 0, err
	}
	if n > 0 && total < int64(lq.Offset+n) {
		total = int64(lq.Offset + n)
	}
	return items, total, nil
}

// ShopOrderListViewColumns are shop_order_list_view's columns, for a table package (A4).
var ShopOrderListViewColumns = struct {
	ID       column.Column[ShopOrderListView]
	Status   column.Column[ShopOrderListView]
	PlacedAt column.Column[ShopOrderListView]
	Email    column.Column[ShopOrderListView]
}{
	ID: column.Column[ShopOrderListView]{
		Name:  "id",
		Label: L10nOrderListView_Id,
		Kind:  column.Integer,
		Get:   column.Field(column.Integer, func(r ShopOrderListView) any { return r.ID }),
	},
	Status: column.Column[ShopOrderListView]{
		Name:    "status",
		Label:   L10nOrderListView_Status,
		Kind:    column.Enum,
		Options: AllOrderStatusOptions(),
		Get: func(r ShopOrderListView) column.Value {
			return column.Value{Enum: r.Status}
		},
	},
	PlacedAt: column.Column[ShopOrderListView]{
		Name:  "placed_at",
		Label: L10nOrderListView_PlacedAt,
		Kind:  column.Time,
		Get:   column.Field(column.Time, func(r ShopOrderListView) any { return r.PlacedAt }),
	},
	Email: column.Column[ShopOrderListView]{
		Name:  "email",
		Label: L10nOrderListView_Email,
		Kind:  column.Text,
		Get:   column.Field(column.Text, func(r ShopOrderListView) any { return r.Email }),
	},
}

// ShopCustomerListViewColumns are shop_customer_list_view's columns, for a table package (A4).
var ShopCustomerListViewColumns = struct {
	ID       column.Column[ShopCustomerListView]
	FullName column.Column[ShopCustomerListView]
	Email    column.Column[ShopCustomerListView]
	Statuses column.Column[ShopCustomerListView]
}{
	ID: column.Column[ShopCustomerListView]{
		Name:  "id",
		Label: L10nCustomerListView_Id,
		Kind:  column.Integer,
		Get:   column.Field(column.Integer, func(r ShopCustomerListView) any { return r.ID }),
	},
	FullName: column.Column[ShopCustomerListView]{
		Name:  "full_name",
		Label: L10nCustomerListView_FullName,
		Kind:  column.Text,
		Get:   column.Field(column.Text, func(r ShopCustomerListView) any { return r.FullName }),
	},
	Email: column.Column[ShopCustomerListView]{
		Name:  "email",
		Label: L10nCustomerListView_Email,
		Kind:  column.Text,
		Get:   column.Field(column.Text, func(r ShopCustomerListView) any { return r.Email }),
	},
	Statuses: column.Column[ShopCustomerListView]{
		Name:    "statuses",
		Label:   L10nCustomerListView_Statuses,
		Kind:    column.Many,
		Elem:    column.Enum,
		Options: AllOrderStatusOptions(),
		Get:     column.Each(column.Enum, func(r ShopCustomerListView) any { return r.Statuses }),
	},
}

// PartitionViewColumns are partition_view's columns, for a table package (A4).
var PartitionViewColumns = struct {
	Name       column.Column[PartitionView]
	Parent     column.Column[PartitionView]
	FromDay    column.Column[PartitionView]
	UntilDay   column.Column[PartitionView]
	State      column.Column[PartitionView]
	ClosedAt   column.Column[PartitionView]
	RowCount   column.Column[PartitionView]
	SizeBytes  column.Column[PartitionView]
	Tablespace column.Column[PartitionView]
}{
	Name: column.Column[PartitionView]{
		Name:  "name",
		Label: L10nPartitionView_Name,
		Kind:  column.Text,
		Get:   column.Field(column.Text, func(r PartitionView) any { return r.Name }),
	},
	Parent: column.Column[PartitionView]{
		Name:  "parent",
		Label: L10nPartitionView_Parent,
		Kind:  column.Text,
		Get:   column.Field(column.Text, func(r PartitionView) any { return r.Parent }),
	},
	FromDay: column.Column[PartitionView]{
		Name:  "from_day",
		Label: L10nPartitionView_FromDay,
		Kind:  column.Date,
		Get:   column.Field(column.Date, func(r PartitionView) any { return r.FromDay }),
	},
	UntilDay: column.Column[PartitionView]{
		Name:  "until_day",
		Label: L10nPartitionView_UntilDay,
		Kind:  column.Date,
		Get:   column.Field(column.Date, func(r PartitionView) any { return r.UntilDay }),
	},
	State: column.Column[PartitionView]{
		Name:    "state",
		Label:   L10nPartitionView_State,
		Kind:    column.Enum,
		Options: AllPartitionStateOptions(),
		Get: func(r PartitionView) column.Value {
			return column.Value{Enum: r.State}
		},
	},
	ClosedAt: column.Column[PartitionView]{
		Name:  "closed_at",
		Label: L10nPartitionView_ClosedAt,
		Kind:  column.Time,
		Get:   column.Field(column.Time, func(r PartitionView) any { return r.ClosedAt }),
	},
	RowCount: column.Column[PartitionView]{
		Name:  "row_count",
		Label: L10nPartitionView_RowCount,
		Kind:  column.Integer,
		Get:   column.Field(column.Integer, func(r PartitionView) any { return r.RowCount }),
	},
	SizeBytes: column.Column[PartitionView]{
		Name:  "size_bytes",
		Label: L10nPartitionView_SizeBytes,
		Kind:  column.Integer,
		Get:   column.Field(column.Integer, func(r PartitionView) any { return r.SizeBytes }),
	},
	Tablespace: column.Column[PartitionView]{
		Name:  "tablespace",
		Label: L10nPartitionView_Tablespace,
		Kind:  column.Text,
		Get:   column.Field(column.Text, func(r PartitionView) any { return r.Tablespace }),
	},
}

// OrdersReportColumns are the OrdersReport query's columns, for a table package (A10).
var OrdersReportColumns = struct {
	Day    column.Column[OrdersReportRow]
	Orders column.Column[OrdersReportRow]
	Paid   column.Column[OrdersReportRow]
}{
	Day: column.Column[OrdersReportRow]{
		Name:  "day",
		Label: L10nOrdersReport_Day,
		Kind:  column.Date,
		Get:   column.Field(column.Date, func(r OrdersReportRow) any { return r.Day }),
	},
	Orders: column.Column[OrdersReportRow]{
		Name:  "orders",
		Label: L10nOrdersReport_Orders,
		Kind:  column.Integer,
		Get:   column.Field(column.Integer, func(r OrdersReportRow) any { return r.Orders }),
	},
	Paid: column.Column[OrdersReportRow]{
		Name:  "paid",
		Label: L10nOrdersReport_Paid,
		Kind:  column.Integer,
		Get:   column.Field(column.Integer, func(r OrdersReportRow) any { return r.Paid }),
	},
}

// VisitsReportColumns are the VisitsReport query's columns, for a table package (A10).
var VisitsReportColumns = struct {
	Page   column.Column[VisitsReportRow]
	Visits column.Column[VisitsReportRow]
}{
	Page: column.Column[VisitsReportRow]{
		Name:  "page",
		Label: L10nVisitsReport_Page,
		Kind:  column.Text,
		Get:   column.Field(column.Text, func(r VisitsReportRow) any { return r.Page }),
	},
	Visits: column.Column[VisitsReportRow]{
		Name:  "visits",
		Label: L10nVisitsReport_Visits,
		Kind:  column.Integer,
		Get:   column.Field(column.Integer, func(r VisitsReportRow) any { return r.Visits }),
	},
}
