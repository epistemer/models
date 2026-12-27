module github.com/epistemer/models/partition/partitionschema

go 1.26.0

tool github.com/epistemer/cfgx/cmd/cfgx

require (
	github.com/epistemer/cfgx v0.6.0
	github.com/epistemer/models/partition v0.1.0
	github.com/spf13/cobra v1.10.2
)

require (
	github.com/epistemer/models v0.10.0 // indirect
	github.com/inconshreveable/mousetrap v1.1.0 // indirect
	github.com/jackc/pgpassfile v1.0.0 // indirect
	github.com/jackc/pgservicefile v0.0.0-20240606120523-5a60cdf6a761 // indirect
	github.com/jackc/pgx/v5 v5.9.2 // indirect
	github.com/jackc/puddle/v2 v2.2.2 // indirect
	github.com/spf13/pflag v1.0.10 // indirect
	go.etcd.io/bbolt v1.5.0 // indirect
	go.yaml.in/yaml/v4 v4.0.0 // indirect
	golang.org/x/mod v0.42.0 // indirect
	golang.org/x/sync v0.24.0 // indirect
	golang.org/x/sys v0.49.0 // indirect
	golang.org/x/text v0.29.0 // indirect
	golang.org/x/tools v0.52.0 // indirect
	google.golang.org/protobuf v1.36.12 // indirect
)

// For work in this repository; an app gets the versions above.
replace (
	github.com/epistemer/models => ../../
	github.com/epistemer/models/partition => ../
)
