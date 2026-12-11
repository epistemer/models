// Package db holds the shop's migrations, embedded for models' migrate
// runner. The same directory is sqlc's schema.
package db

import (
	"embed"
	"io/fs"
)

//go:embed migrations/*.sql
var files embed.FS

// Migrations is the files at the root, as migrate.New takes them.
func Migrations() fs.FS {
	m, err := fs.Sub(files, "migrations")
	if err != nil {
		panic(err) // the directory is embedded above
	}
	return m
}
