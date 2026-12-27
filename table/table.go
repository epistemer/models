// Package table holds an app's table names as values, for packages that work on
// whole tables, such as models' partition. The generator `tables` writes one
// for each table of the schema, so an app writes models.OrderTable, never
// "orders": a table that is renamed breaks the build.
package table

// Name is the SQL name of one table of the schema. The zero Name names none.
type Name struct{ sql string }

// Of is for generated code: it names the table that is called sql.
func Of(sql string) Name { return Name{sql} }

// String returns the table's SQL name, as the schema has it, without quotes.
func (n Name) String() string { return n.sql }
