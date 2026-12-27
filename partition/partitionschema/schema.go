// Package partitionschema declares partition's settings for a cfgx app, so every
// app declares them the same way:
//
//	var Partitions = partitionschema.Group(partitionschema.Table("orders"))
//	var Serve = dsl.Command("Serve").Uses(Partitions /* , ... */)
//
// The generated *settings.Serve then satisfies partition.Config, and has four
// getters for each table, such as PartitionsOrdersSize(), for the app's
// partition.Settings of it. Every key is Mutable, so admins change them while the
// app runs: the app needs a cfgx store (dsl.App(...).Store).
//
// It is a nested module so that partition never imports cfgx.
package partitionschema

import (
	"time"

	"github.com/epistemer/cfgx/dsl"

	"github.com/epistemer/models/partition"
)

// Group returns the cfgx group partitions: what all split tables share, and
// each one's own group, from Table.
func Group(tables ...*dsl.GroupDef) *dsl.GroupDef {
	members := []dsl.Member{
		dsl.String("quiet_hours", "When old partitions are closed and moved, such as 02:00-05:00; two equal times are the whole day").
			Default(partition.DefaultQuietHours).Validate(partition.ValidQuietHours).Mutable(),
		dsl.Location("quiet_zone", "Time zone of the quiet hours").Default("UTC").Mutable(),
		dsl.Duration("lock_wait", "How long a step that finds a table busy waits before it tries again").
			Default(partition.DefaultLockWait).Range(10*time.Millisecond, 30*time.Second).Mutable(),
	}
	for _, t := range tables {
		members = append(members, t)
	}
	return dsl.Group("partitions", "Large tables, split by date", members...).GoName("Partitions")
}

// Table returns the group of one split table. name is the key its settings are
// kept under, so it stays when the table is renamed.
func Table(name string) *dsl.GroupDef {
	return dsl.Group(name, "How "+name+" is split",
		dsl.Enum("size", "How much time one partition holds, for those made from now on",
			partition.Week, partition.Month, partition.Quarter).Default(partition.DefaultSize).Mutable(),
		dsl.Int("ahead", "Partitions that are ready before their time").Default(partition.DefaultAhead).Range(2, 24).Mutable(),
		dsl.Int("close_after_days", "Days after its last one that a partition is closed; 0 closes none. A closed one still takes changes").
			Default(partition.DefaultCloseAfterDays).Range(0, 36500).Mutable(),
		dsl.String("close_to", "PostgreSQL tablespace that closed partitions move to, while the whole table can stand still for minutes; empty leaves them where they are").Mutable(),
	)
}
