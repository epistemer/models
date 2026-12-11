module github.com/epistemer/models/gentest

go 1.26.0

replace github.com/epistemer/models => ../

require (
	github.com/epistemer/genx v0.2.0
	github.com/epistemer/i18n v0.2.0
	github.com/epistemer/models v0.0.0-20261114012404-fbeb5e9d81be
	github.com/google/uuid v1.6.0
	github.com/jackc/pgx/v5 v5.9.2
	github.com/shopspring/decimal v1.6.0
)

require (
	github.com/golang-migrate/migrate/v4 v4.20.1 // indirect
	github.com/jackc/pgerrcode v0.0.0-20220416144525-469b46aa5efa // indirect
	github.com/jackc/puddle/v2 v2.2.2 // indirect
	golang.org/x/sync v0.21.0 // indirect
)

require (
	github.com/epistemer/models/migrate v0.0.0
	github.com/itchyny/gojq v0.12.20 // indirect
	github.com/itchyny/timefmt-go v0.1.9 // indirect
	github.com/jackc/pgpassfile v1.0.0 // indirect
	github.com/jackc/pgservicefile v0.0.0-20240606120523-5a60cdf6a761 // indirect
	go.etcd.io/bbolt v1.5.0 // indirect
	go.yaml.in/yaml/v4 v4.0.0 // indirect
	golang.org/x/sys v0.46.0 // indirect
	golang.org/x/text v0.38.0 // indirect
	google.golang.org/protobuf v1.36.12 // indirect
)

tool github.com/epistemer/genx/cmd/genx

replace github.com/epistemer/models/migrate => ../migrate
