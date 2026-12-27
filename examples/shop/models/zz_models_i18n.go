// Code generated from labels by github.com/epistemer/i18n. DO NOT EDIT.

package models

import "github.com/epistemer/i18n"

var (
	L10nOrderStatusPending          = i18n.Key("enum.order_status.pending", "Pending")
	L10nOrderStatusPaid             = i18n.Key("enum.order_status.paid", "Paid")
	L10nOrderStatusShipped          = i18n.Key("enum.order_status.shipped", "Shipped")
	L10nOrderStatusCancelled        = i18n.Key("enum.order_status.cancelled", "Cancelled")
	L10nPartitionStateOpen          = i18n.Key("enum.partition_state.open", "Open")
	L10nPartitionStateClosed        = i18n.Key("enum.partition_state.closed", "Closed")
	L10nCustomer                    = i18n.Key("table.shop_customer", "Customer")
	L10nCustomer_Id                 = i18n.Key("table.shop_customer.Customer_Id", "Id")
	L10nCustomer_Email              = i18n.Key("table.shop_customer.Customer_Email", "Email address")
	L10nCustomer_FullName           = i18n.Key("table.shop_customer.Customer_FullName", "Full Name")
	L10nOrder                       = i18n.Key("table.shop_order", "Order")
	L10nOrder_Id                    = i18n.Key("table.shop_order.Order_Id", "Id")
	L10nOrder_CustomerId            = i18n.Key("table.shop_order.Order_CustomerId", "Customer Id")
	L10nOrder_Status                = i18n.Key("table.shop_order.Order_Status", "Status")
	L10nOrder_PlacedAt              = i18n.Key("table.shop_order.Order_PlacedAt", "Placed At")
	L10nOrderListView               = i18n.Key("table.shop_order_list_view", "Orders")
	L10nOrderListView_Id            = i18n.Key("table.shop_order_list_view.OrderListView_Id", "Id")
	L10nOrderListView_Status        = i18n.Key("table.shop_order_list_view.OrderListView_Status", "Status")
	L10nOrderListView_PlacedAt      = i18n.Key("table.shop_order_list_view.OrderListView_PlacedAt", "Placed At")
	L10nOrderListView_Email         = i18n.Key("table.shop_order_list_view.OrderListView_Email", "Email")
	L10nCustomerListView            = i18n.Key("table.shop_customer_list_view", "Customers")
	L10nCustomerListView_Id         = i18n.Key("table.shop_customer_list_view.CustomerListView_Id", "Id")
	L10nCustomerListView_FullName   = i18n.Key("table.shop_customer_list_view.CustomerListView_FullName", "Full Name")
	L10nCustomerListView_Email      = i18n.Key("table.shop_customer_list_view.CustomerListView_Email", "Email")
	L10nCustomerListView_Statuses   = i18n.Key("table.shop_customer_list_view.CustomerListView_Statuses", "Statuses")
	L10nPartitions                  = i18n.Key("table.partitions", "Partitions")
	L10nPartitions_Name             = i18n.Key("table.partitions.Partitions_Name", "Name")
	L10nPartitions_Parent           = i18n.Key("table.partitions.Partitions_Parent", "Parent")
	L10nPartitions_FromDay          = i18n.Key("table.partitions.Partitions_FromDay", "From Day")
	L10nPartitions_UntilDay         = i18n.Key("table.partitions.Partitions_UntilDay", "Until Day")
	L10nPartitions_State            = i18n.Key("table.partitions.Partitions_State", "State")
	L10nPartitions_ClosedAt         = i18n.Key("table.partitions.Partitions_ClosedAt", "Closed At")
	L10nPartitionIndexes            = i18n.Key("table.partition_indexes", "Partition Indexes")
	L10nPartitionIndexes_Parent     = i18n.Key("table.partition_indexes.PartitionIndexes_Parent", "Parent")
	L10nPartitionIndexes_Name       = i18n.Key("table.partition_indexes.PartitionIndexes_Name", "Name")
	L10nPartitionIndexes_Definition = i18n.Key("table.partition_indexes.PartitionIndexes_Definition", "Definition")
	L10nPartitionDates              = i18n.Key("table.partition_dates", "Partition Dates")
	L10nPartitionDates_Parent       = i18n.Key("table.partition_dates.PartitionDates_Parent", "Parent")
	L10nPartitionDates_Name         = i18n.Key("table.partition_dates.PartitionDates_Name", "Name")
	L10nPartitionView               = i18n.Key("table.partition_view", "Partitions")
	L10nPartitionView_Name          = i18n.Key("table.partition_view.PartitionView_Name", "Name")
	L10nPartitionView_Parent        = i18n.Key("table.partition_view.PartitionView_Parent", "Table")
	L10nPartitionView_FromDay       = i18n.Key("table.partition_view.PartitionView_FromDay", "From")
	L10nPartitionView_UntilDay      = i18n.Key("table.partition_view.PartitionView_UntilDay", "Until")
	L10nPartitionView_State         = i18n.Key("table.partition_view.PartitionView_State", "State")
	L10nPartitionView_ClosedAt      = i18n.Key("table.partition_view.PartitionView_ClosedAt", "Closed At")
	L10nPartitionView_RowCount      = i18n.Key("table.partition_view.PartitionView_RowCount", "Rows, about")
	L10nPartitionView_SizeBytes     = i18n.Key("table.partition_view.PartitionView_SizeBytes", "Size in bytes, with indexes")
	L10nPartitionView_Tablespace    = i18n.Key("table.partition_view.PartitionView_Tablespace", "Tablespace")
	L10nVisit                       = i18n.Key("table.shop_visit", "Visit")
	L10nVisit_Day                   = i18n.Key("table.shop_visit.Visit_Day", "Day")
	L10nVisit_SeenAt                = i18n.Key("table.shop_visit.Visit_SeenAt", "Seen At")
	L10nVisit_Page                  = i18n.Key("table.shop_visit.Visit_Page", "Page")
	L10nOrdersReport                = i18n.Key("table.orders_report", "Orders Report")
	L10nOrdersReport_Day            = i18n.Key("table.orders_report.OrdersReport_Day", "Day")
	L10nOrdersReport_Orders         = i18n.Key("table.orders_report.OrdersReport_Orders", "Orders")
	L10nOrdersReport_Paid           = i18n.Key("table.orders_report.OrdersReport_Paid", "Paid")
	L10nVisitsReport                = i18n.Key("table.visits_report", "Visits Report")
	L10nVisitsReport_Page           = i18n.Key("table.visits_report.VisitsReport_Page", "Page")
	L10nVisitsReport_Visits         = i18n.Key("table.visits_report.VisitsReport_Visits", "Visits")
)

// l10n holds every label that has a path.
var l10n = map[string]i18n.TKer{
	"enum.order_status.pending":               L10nOrderStatusPending,
	"enum.order_status.paid":                  L10nOrderStatusPaid,
	"enum.order_status.shipped":               L10nOrderStatusShipped,
	"enum.order_status.cancelled":             L10nOrderStatusCancelled,
	"enum.partition_state.open":               L10nPartitionStateOpen,
	"enum.partition_state.closed":             L10nPartitionStateClosed,
	"table.shop_customer":                     L10nCustomer,
	"table.shop_customer.id":                  L10nCustomer_Id,
	"table.shop_customer.email":               L10nCustomer_Email,
	"table.shop_customer.full_name":           L10nCustomer_FullName,
	"table.shop_order":                        L10nOrder,
	"table.shop_order.id":                     L10nOrder_Id,
	"table.shop_order.customer_id":            L10nOrder_CustomerId,
	"table.shop_order.status":                 L10nOrder_Status,
	"table.shop_order.placed_at":              L10nOrder_PlacedAt,
	"table.shop_order_list_view":              L10nOrderListView,
	"table.shop_order_list_view.id":           L10nOrderListView_Id,
	"table.shop_order_list_view.status":       L10nOrderListView_Status,
	"table.shop_order_list_view.placed_at":    L10nOrderListView_PlacedAt,
	"table.shop_order_list_view.email":        L10nOrderListView_Email,
	"table.shop_customer_list_view":           L10nCustomerListView,
	"table.shop_customer_list_view.id":        L10nCustomerListView_Id,
	"table.shop_customer_list_view.full_name": L10nCustomerListView_FullName,
	"table.shop_customer_list_view.email":     L10nCustomerListView_Email,
	"table.shop_customer_list_view.statuses":  L10nCustomerListView_Statuses,
	"table.partitions":                        L10nPartitions,
	"table.partitions.name":                   L10nPartitions_Name,
	"table.partitions.parent":                 L10nPartitions_Parent,
	"table.partitions.from_day":               L10nPartitions_FromDay,
	"table.partitions.until_day":              L10nPartitions_UntilDay,
	"table.partitions.state":                  L10nPartitions_State,
	"table.partitions.closed_at":              L10nPartitions_ClosedAt,
	"table.partition_indexes":                 L10nPartitionIndexes,
	"table.partition_indexes.parent":          L10nPartitionIndexes_Parent,
	"table.partition_indexes.name":            L10nPartitionIndexes_Name,
	"table.partition_indexes.definition":      L10nPartitionIndexes_Definition,
	"table.partition_dates":                   L10nPartitionDates,
	"table.partition_dates.parent":            L10nPartitionDates_Parent,
	"table.partition_dates.name":              L10nPartitionDates_Name,
	"table.partition_view":                    L10nPartitionView,
	"table.partition_view.name":               L10nPartitionView_Name,
	"table.partition_view.parent":             L10nPartitionView_Parent,
	"table.partition_view.from_day":           L10nPartitionView_FromDay,
	"table.partition_view.until_day":          L10nPartitionView_UntilDay,
	"table.partition_view.state":              L10nPartitionView_State,
	"table.partition_view.closed_at":          L10nPartitionView_ClosedAt,
	"table.partition_view.row_count":          L10nPartitionView_RowCount,
	"table.partition_view.size_bytes":         L10nPartitionView_SizeBytes,
	"table.partition_view.tablespace":         L10nPartitionView_Tablespace,
	"table.shop_visit":                        L10nVisit,
	"table.shop_visit.day":                    L10nVisit_Day,
	"table.shop_visit.seen_at":                L10nVisit_SeenAt,
	"table.shop_visit.page":                   L10nVisit_Page,
	"table.orders_report":                     L10nOrdersReport,
	"table.orders_report.day":                 L10nOrdersReport_Day,
	"table.orders_report.orders":              L10nOrdersReport_Orders,
	"table.orders_report.paid":                L10nOrdersReport_Paid,
	"table.visits_report":                     L10nVisitsReport,
	"table.visits_report.page":                L10nVisitsReport_Page,
	"table.visits_report.visits":              L10nVisitsReport_Visits,
}

// L10n returns the label at path, or nil when there is none.
func L10n(path string) i18n.TKer { return l10n[path] }
