module github.com/epistemer/models/partition

go 1.26.0

require (
	github.com/epistemer/models v0.8.0
	github.com/jackc/pgx/v5 v5.9.2
)

require (
	github.com/jackc/pgpassfile v1.0.0 // indirect
	github.com/jackc/pgservicefile v0.0.0-20240606120523-5a60cdf6a761 // indirect
	github.com/jackc/puddle/v2 v2.2.2 // indirect
	golang.org/x/sync v0.17.0 // indirect
	golang.org/x/text v0.29.0 // indirect
)

// The package table is released with this module's first tag: until then the
// root is the one beside it.
replace github.com/epistemer/models => ../
