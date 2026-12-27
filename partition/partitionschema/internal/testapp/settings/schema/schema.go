// Package schema is a toy app's configuration, to check that what cfgx
// generates from partitionschema's groups satisfies partition's interfaces.
package schema

import (
	"github.com/epistemer/cfgx/dsl"

	"github.com/epistemer/models/partition/partitionschema"
)

var storePath = dsl.Path("bolt", "Settings store file").Default("app.db")

// Storage holds the store that admins' changes are kept in.
var Storage = dsl.Group("storage", "Storage", storePath)

// Partitions is partition's own fragment, with two tables.
var Partitions = partitionschema.Group(partitionschema.Table("orders"), partitionschema.Table("page_visits"))

// App is the toy app.
var App = dsl.App("toy", "A toy app", Storage, Partitions).Store(storePath)

// Serve runs the toy app.
var Serve = dsl.Command("Serve").Uses(Partitions)
