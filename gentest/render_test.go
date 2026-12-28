package gentest

import (
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"go/types"
	"maps"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/epistemer/genx/genxtest"
)

var update = flag.Bool("update", false, "rewrite the golden files")

// root is models' module root, which holds the metafile.
const root = ".."

const domain = "sqlc.request/v1"

// generators are models' generators, which share the checks of interface §6.
var generators = []string{"labels", "enums", "views", "pgx", "tables"}

var shopRequest = genxtest.Input{Path: "../testdata/shop/request.json", Domain: domain}

// render runs one generator twice and fails unless both runs give the same
// bytes (roadmap, definition of done 2).
func render(t *testing.T, generator string, params map[string]any, inputs ...genxtest.Input) map[string][]byte {
	t.Helper()
	first := genxtest.RenderParams(t, root, generator, params, inputs...)
	second := genxtest.RenderParams(t, root, generator, params, inputs...)
	if len(first) != len(second) {
		t.Fatalf("%s: two runs wrote %v and %v", generator, names(first), names(second))
	}
	for name, b := range first {
		if !bytes.Equal(b, second[name]) {
			t.Fatalf("%s: two runs gave different bytes for %s", generator, name)
		}
	}
	return first
}

func names(files map[string][]byte) []string {
	var ns []string
	for n := range files {
		ns = append(ns, n)
	}
	slices.Sort(ns)
	return ns
}

// only returns the one file a render wrote, failing unless it is name.
func only(t *testing.T, files map[string][]byte, name string) []byte {
	t.Helper()
	if got := names(files); len(got) != 1 || got[0] != name {
		t.Fatalf("wrote %v, want [%s]", got, name)
	}
	return files[name]
}

func golden(t *testing.T, name string, got []byte) {
	t.Helper()
	path := filepath.Join("testdata", "golden", name)
	if *update {
		if err := os.WriteFile(path, got, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	want, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, want) {
		t.Errorf("%s differs from its golden file; run go test -update and review the diff.\ngot:\n%s", name, got)
	}
}

// TestDefaults renders the shop fixture with every parameter at its
// default: package models in models/, no prefix. (genx.yaml covers the
// shop with its prefix, through TestGenerated.)
func TestDefaults(t *testing.T) {
	golden(t, "shop-defaults.labels.json",
		only(t, render(t, "labels", nil, shopRequest), "models/zz_models.labels.json"))
	golden(t, "shop-defaults_enums.go.txt",
		only(t, render(t, "enums", nil, shopRequest), "models/zz_models_enums.go"))
	golden(t, "shop-defaults_views.go.txt",
		only(t, render(t, "views", nil, shopRequest), "models/zz_models_views.go"))
	golden(t, "shop-defaults_pgx.go.txt",
		only(t, render(t, "pgx", nil, shopRequest), "models/zz_models_pgx.go"))
	golden(t, "shop-defaults_tables.go.txt",
		only(t, render(t, "tables", nil, shopRequest), "models/zz_models_tables.go"))
}

// TestDirAndPackage: the files follow dir and package.
func TestDirAndPackage(t *testing.T) {
	params := map[string]any{"dir": "internal/store", "package": "db"}
	labels := only(t, render(t, "labels", params, shopRequest), "internal/store/zz_db.labels.json")
	for _, want := range []string{`"dir": "internal/store"`, `"name": "db"`} {
		if !bytes.Contains(labels, []byte(want)) {
			t.Errorf("labels file lacks %s", want)
		}
	}
	enums := only(t, render(t, "enums", params, shopRequest), "internal/store/zz_db_enums.go")
	if !bytes.Contains(enums, []byte("\npackage db\n")) {
		t.Errorf("enums file isn't in package db:\n%s", enums)
	}
	views := only(t, render(t, "views", params, shopRequest), "internal/store/zz_db_views.go")
	if !bytes.Contains(views, []byte("\npackage db\n")) {
		t.Errorf("views file isn't in package db:\n%s", views)
	}
	pgx := only(t, render(t, "pgx", params, shopRequest), "internal/store/zz_db_pgx.go")
	if !bytes.Contains(pgx, []byte("\npackage db\n")) {
		t.Errorf("pgx file isn't in package db:\n%s", pgx)
	}
	tables := only(t, render(t, "tables", params, shopRequest), "internal/store/zz_db_tables.go")
	if !bytes.Contains(tables, []byte("\npackage db\n")) {
		t.Errorf("tables file isn't in package db:\n%s", tables)
	}
}

// TestPlain: a schema with no enums gets labels and no enums or pgx file.
func TestPlain(t *testing.T) {
	plain := genxtest.Input{Path: "../testdata/plain/request.json", Domain: domain}
	golden(t, "plain.labels.json",
		only(t, render(t, "labels", nil, plain), "models/zz_models.labels.json"))
	if files := render(t, "enums", nil, plain); len(files) != 0 {
		t.Errorf("enums wrote %v for a schema without enums", names(files))
	}
	if files := render(t, "views", nil, plain); len(files) != 0 {
		t.Errorf("views wrote %v for a schema without _view relations", names(files))
	}
	if files := render(t, "pgx", nil, plain); len(files) != 0 {
		t.Errorf("pgx wrote %v for a schema without enums", names(files))
	}
}

// request writes a small request with the given schemas and queries, as
// JSON fragments, and returns it as an input.
func request(t *testing.T, defaultSchema, schemas, queries string) genxtest.Input {
	t.Helper()
	return engineRequest(t, "postgresql", defaultSchema, schemas, queries)
}

// engineRequest is request for another engine.
func engineRequest(t *testing.T, engine, defaultSchema, schemas, queries string) genxtest.Input {
	t.Helper()
	body := fmt.Sprintf(`{"settings": {"engine": %q}, "catalog": {"default_schema": %q, "schemas": [%s]}, "queries": [%s]}`,
		engine, defaultSchema, schemas, queries)
	path := filepath.Join(t.TempDir(), "request.json")
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	return genxtest.Input{Path: path, Domain: domain}
}

func public(tables, enums string) string {
	return fmt.Sprintf(`{"name": "public", "tables": [%s], "enums": [%s]}`, tables, enums)
}

func table(name string, columns ...string) string {
	var cs []string
	for _, c := range columns {
		cs = append(cs, fmt.Sprintf(`{"name": %q, "comment": ""}`, c))
	}
	return fmt.Sprintf(`{"rel": {"name": %q}, "comment": "", "columns": [%s]}`, name, strings.Join(cs, ", "))
}

func enum(name string, values ...string) string {
	var vs []string
	for _, v := range values {
		vs = append(vs, fmt.Sprintf("%q", v))
	}
	return fmt.Sprintf(`{"name": %q, "vals": [%s]}`, name, strings.Join(vs, ", "))
}

// TestNothingToWrite: no request, or a schema that gives no label, writes
// nothing; an enum with no values still gets its Label().
func TestNothingToWrite(t *testing.T) {
	for _, g := range generators {
		if files := render(t, g, nil); len(files) != 0 {
			t.Errorf("%s with no request wrote %v", g, names(files))
		}
		if files := render(t, g, nil, request(t, "public", public("", ""), "")); len(files) != 0 {
			t.Errorf("%s with an empty schema wrote %v", g, names(files))
		}
	}
	empty := request(t, "public", public("", enum("nothing")), "")
	if files := render(t, "labels", nil, empty); len(files) != 0 {
		t.Errorf("labels for an enum with no values wrote %v", names(files))
	}
	got := only(t, render(t, "enums", nil, empty), "models/zz_models_enums.go")
	if !bytes.Contains(got, []byte("func (t Nothing) Label() i18n.TKer {")) {
		t.Errorf("no Label() for an enum with no values:\n%s", got)
	}
}

// TestOtherSystemSchemas: tables in pg_catalog, information_schema and
// pg_temp are skipped, not refused.
func TestOtherSystemSchemas(t *testing.T) {
	for _, schema := range []string{"pg_catalog", "information_schema", "pg_temp"} {
		in := request(t, "public",
			public(table("note", "id"), "")+`, {"name": "`+schema+`", "tables": [`+table("sys_table", "oid")+`], "enums": [`+enum("sys_enum", "a")+`]}`, "")
		labels := only(t, render(t, "labels", nil, in), "models/zz_models.labels.json")
		if bytes.Contains(labels, []byte("sys_")) {
			t.Errorf("labels for %s:\n%s", schema, labels)
		}
	}
}

// TestPackageForADirThatIsNotOne: package names the package when dir's last
// element couldn't.
func TestPackageForADirThatIsNotOne(t *testing.T) {
	params := map[string]any{"dir": "my-models", "package": "models"}
	only(t, render(t, "labels", params, shopRequest), "my-models/zz_models.labels.json")
	only(t, render(t, "enums", params, shopRequest), "my-models/zz_models_enums.go")
	only(t, render(t, "pgx", params, shopRequest), "my-models/zz_models_pgx.go")
}

// TestNotReservedOutsideASCII: sqlc keeps letters outside ASCII in its Go
// names, so a table "\u00e9l10n" is "\u00c9l10n" in sqlc, not reserved.
func TestNotReservedOutsideASCII(t *testing.T) {
	in := request(t, "public", public(table("\u00e9l10n", "id"), ""), "")
	only(t, render(t, "labels", nil, in), "models/zz_models.labels.json")
}

// TestLetterOutsideASCIIInAValue: sqlc's Go name drops it, and the key and the
// words keep it. The shop's schema has a symbol there: what sqlc writes for a
// value can't be an escape, and no file holds such a letter.
func TestLetterOutsideASCIIInAValue(t *testing.T) {
	in := request(t, "public", public("", enum("payment_method", "caf\u00e9")), "")
	got := string(only(t, render(t, "labels", nil, in), "models/zz_models.labels.json"))
	for _, want := range []string{"\"enum.payment_method.caf\u00e9\"", "\"Caf\u00e9\"", `PaymentMethodCaf"`} {
		if !strings.Contains(got, want) {
			t.Errorf("no %s in\n%s", want, got)
		}
	}
}

// TestParamsWithoutRequest: parameters are checked on every run (§3).
func TestParamsWithoutRequest(t *testing.T) {
	for _, params := range []map[string]any{{"dir": "models/"}, {"package": "type"}, {"dir": "my models", "package": "models"}} {
		for _, g := range generators {
			f := &failure{TB: t}
			genxtest.RenderParams(f, root, g, params)
			if !strings.Contains(f.msg, "models: parameter") {
				t.Errorf("%s with %v and no request: message %q, want a parameter refusal", g, params, f.msg)
			}
		}
	}
}

// failure records the message genxtest would fail the test with.
type failure struct {
	testing.TB
	msg string
}

func (f *failure) Helper() {}
func (f *failure) Fatalf(format string, args ...any) {
	if f.msg == "" {
		f.msg = fmt.Sprintf(format, args...)
	}
}

// TestRefusals: every case of interface §6 shared by the generators, for
// each of them.
func TestRefusals(t *testing.T) {
	note := func(t *testing.T) []genxtest.Input {
		return []genxtest.Input{request(t, "public", public(table("note", "id"), enum("kind", "a")), "")}
	}
	for _, c := range []struct {
		name   string
		params map[string]any
		inputs func(t *testing.T) []genxtest.Input
		want   string
	}{
		{"dir with a trailing slash", map[string]any{"dir": "models/"}, note, `models: parameter dir "models/": not a clean relative slash-separated path`},
		{"dir outside", map[string]any{"dir": "../models"}, note, `models: parameter dir "../models": not a clean relative slash-separated path`},
		{"dir absolute", map[string]any{"dir": "/models"}, note, `models: parameter dir "/models": not a clean relative slash-separated path`},
		{"dir empty element", map[string]any{"dir": "a//b"}, note, `models: parameter dir "a//b": not a clean relative slash-separated path`},
		{"dir dot element", map[string]any{"dir": "a/./b"}, note, `models: parameter dir "a/./b": not a clean relative slash-separated path`},
		{"dir empty", map[string]any{"dir": ""}, note, `models: parameter dir "": not a clean relative slash-separated path`},
		{"dir dot", map[string]any{"dir": "."}, note, `models: parameter dir ".": not a clean relative slash-separated path`},
		{"dir with a space", map[string]any{"dir": "my models", "package": "models"}, note, `models: parameter dir "my models": not a clean relative slash-separated path`},
		{"dir hidden", map[string]any{"dir": ".models", "package": "models"}, note, `models: parameter dir ".models": not a clean relative slash-separated path`},
		{"dir reserved on Windows", map[string]any{"dir": "db/aux.d", "package": "models"}, note, `models: parameter dir "db/aux.d": not a clean relative slash-separated path`},
		{"package empty", map[string]any{"package": ""}, note, `models: parameter package: "" is not a Go package name`},
		{"dir not a package name", map[string]any{"dir": "my-models"}, note, `models: parameter package: "my-models", the last element of dir, is not a Go package name; set package`},
		{"package with a dash", map[string]any{"package": "my-models"}, note, `models: parameter package: "my-models" is not a Go package name`},
		{"package keyword", map[string]any{"package": "type"}, note, `models: parameter package: "type" is not a Go package name`},
		{"package blank", map[string]any{"package": "_"}, note, `models: parameter package: "_" is not a Go package name`},
		{"package number", map[string]any{"package": 7}, note, `models: parameter package: 7 is not a Go package name`},
		{"two requests", nil, func(t *testing.T) []genxtest.Input {
			return append(note(t), note(t)...)
		}, `models: 2 sqlc requests; one is supported`},
		{"default schema missing", nil, func(t *testing.T) []genxtest.Input {
			return []genxtest.Input{request(t, "main", public(table("note", "id"), ""), "")}
		}, `models: the default schema "main" isn't in the request`},
		{"another schema with only an enum", nil, func(t *testing.T) []genxtest.Input {
			return []genxtest.Input{request(t, "public",
				public(table("note", "id"), "")+`, {"name": "audit", "tables": [], "enums": [`+enum("level", "a")+`]}`, "")}
		}, `models: schema "audit" has tables or enums; only the default schema "public" is supported`},
		{"another schema", nil, func(t *testing.T) []genxtest.Input {
			return []genxtest.Input{request(t, "public",
				public(table("note", "id"), "")+`, {"name": "audit", "tables": [`+table("log", "id")+`], "enums": []}`, "")}
		}, `models: schema "audit" has tables or enums; only the default schema "public" is supported`},
		{"enum outside ASCII", nil, func(t *testing.T) []genxtest.Input {
			return []genxtest.Input{request(t, "public", public("", enum("\u00e9tat", "a")), "")}
		}, "models: enum \"\u00e9tat\": sqlc's Go name for it can't be derived"},
		{"enum with no Go name", nil, func(t *testing.T) []genxtest.Input {
			return []genxtest.Input{request(t, "public", public("", enum("_", "a")), "")}
		}, `models: enum "_": sqlc's Go name for it can't be derived`},
		{"table not an identifier", nil, func(t *testing.T) []genxtest.Input {
			return []genxtest.Input{request(t, "public", public(table("first name", "id"), ""), "")}
		}, `models: table "first name" gives "First name", which isn't a Go identifier`},
		{"table empty after the prefix", map[string]any{"table_prefix": "app_"}, func(t *testing.T) []genxtest.Input {
			return []genxtest.Input{request(t, "public", public(table("app_", "id"), ""), "")}
		}, `models: table "app_" gives "", which isn't a Go identifier`},
		{"column with no name", nil, func(t *testing.T) []genxtest.Input {
			return []genxtest.Input{request(t, "public", public(table("note", "_"), ""), "")}
		}, `models: column "note"."_" gives "", which isn't a Go identifier`},
		{"two columns, one key", nil, func(t *testing.T) []genxtest.Input {
			return []genxtest.Input{request(t, "public", public(table("note", "user1", "user_1"), ""), "")}
		}, `models: column "note"."user1" and column "note"."user_1" both give the key "table.note.Note_User1"`},
		{"two tables, one variable", map[string]any{"table_prefix": "app_"}, func(t *testing.T) []genxtest.Input {
			return []genxtest.Input{request(t, "public", public(table("app_user")+", "+table("user"), ""), "")}
		}, `models: table "app_user" and table "user" both give the variable "L10nUser"`},
		{"sqlc's numbering clash", nil, func(t *testing.T) []genxtest.Input {
			return []genxtest.Input{request(t, "public", public("", enum("e", "value_1", "!!")), "")}
		}, `models: enum "e" value "value_1" and enum "e" value "!!" both give the variable "L10nEValue1"`},
		{"two enums, one Go type", nil, func(t *testing.T) []genxtest.Input {
			return []genxtest.Input{request(t, "public", public("", enum("user1", "a")+", "+enum("user_1", "b")), "")}
		}, `models: enum "user1" and enum "user_1" both give sqlc the Go type "User1"`},
		{"an option list named like an enum", nil, func(t *testing.T) []genxtest.Input {
			return []genxtest.Input{request(t, "public", public("", enum("x", "a")+", "+enum("all_x_options", "b")), "")}
		}, `models: enum "x" gives the function "AllXOptions", which is enum "all_x_options"'s Go type`},
		{"an option list named like an enum constant", nil, func(t *testing.T) []genxtest.Input {
			return []genxtest.Input{request(t, "public", public("", enum("x", "a")+", "+enum("all_x", "options")), "")}
		}, `models: enum "x" gives the function "AllXOptions", which is a constant of enum "all_x"`},
		{"table reserved", nil, func(t *testing.T) []genxtest.Input {
			return []genxtest.Input{request(t, "public", public(table("l10n_note", "id"), ""), "")}
		}, `models: table "l10n_note" gives sqlc the Go name "L10nNote"; names starting with "L10n" are reserved for labels`},
		{"enum reserved", nil, func(t *testing.T) []genxtest.Input {
			return []genxtest.Input{request(t, "public", public("", enum("l10n_kind", "a")), "")}
		}, `models: enum "l10n_kind" gives sqlc the Go name "L10nKind"; names starting with "L10n" are reserved for labels`},
		{"query reserved", nil, func(t *testing.T) []genxtest.Input {
			return []genxtest.Input{request(t, "public", public(table("note", "id"), ""), `{"name": "L10nNotes"}`)}
		}, `models: query "L10nNotes" gives sqlc the Go name "L10nNotes"; names starting with "L10n" are reserved for labels`},
	} {
		for _, g := range generators {
			t.Run(c.name+"/"+g, func(t *testing.T) {
				f := &failure{TB: t}
				files := genxtest.RenderParams(f, root, g, c.params, c.inputs(t)...)
				if f.msg == "" {
					t.Fatalf("no refusal; wrote %v", names(files))
				}
				if !strings.Contains(f.msg, c.want) {
					t.Errorf("message:\n%s\nwant it to contain:\n%s", f.msg, c.want)
				}
			})
		}
	}
}

// TestViewsNames: sqlc's names for a digit-led relation, an oxen relation
// (sqlc's one singular rule that ignores the end) and a keyword column; a
// query named Listings declares no type, so it isn't refused; a relation
// whose name merely contains _view gets nothing.
func TestViewsNames(t *testing.T) {
	in := request(t, "public", public(table("1_view", "order", "user_id")+", "+table("Oxen_view", "id")+", "+
		table("view_log", "id")+", "+table("preview", "id"), ""), `{"name": "Listings"}`)
	got := string(only(t, render(t, "views", nil, in), "models/zz_models_views.go"))
	for _, want := range []string{
		"func (q *Queries) List_1View(ctx context.Context, src listing.Source) ([]_1View, int64, error) {",
		`listing.Build(lq, "1_view", []string{`,
		"&i.Order,", "&i.UserID,",
		"func (q *Queries) ListOxView(ctx context.Context, src listing.Source) ([]OxView, int64, error) {",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("views file lacks %s:\n%s", want, got)
		}
	}
	for _, unwanted := range []string{"ViewLog", "Preview"} {
		if strings.Contains(got, unwanted) {
			t.Errorf("views file has %s:\n%s", unwanted, got)
		}
	}
}

// TestViewsOtherEngine: another engine is refused only when there is a
// _view relation to list.
func TestViewsOtherEngine(t *testing.T) {
	in := engineRequest(t, "mysql", "public", public(table("note", "id"), ""), "")
	if files := render(t, "views", nil, in); len(files) != 0 {
		t.Errorf("views wrote %v", names(files))
	}
}

// TestViewsRefusals: the cases of interface §6 that are views' own. labels
// and enums make none of them.
func TestViewsRefusals(t *testing.T) {
	in := func(tables, enums, queries string) func(t *testing.T) genxtest.Input {
		return func(t *testing.T) genxtest.Input { return request(t, "public", public(tables, enums), queries) }
	}
	for _, c := range []struct {
		name  string
		input func(t *testing.T) genxtest.Input
		want  string
	}{
		{"another engine", func(t *testing.T) genxtest.Input {
			return engineRequest(t, "mysql", "public", public(table("order_view", "id"), ""), "")
		}, `models: views need PostgreSQL; the request's engine is "mysql"`},
		{"view outside ASCII", in(table("caf\u00e9_view", "id"), "", ""), "models: view \"caf\u00e9_view\": sqlc's Go name for it can't be derived"},
		{"column outside ASCII", in(table("order_view", "pr\u00e9nom"), "", ""), "models: view \"order_view\" column \"pr\u00e9nom\": sqlc's Go name for it can't be derived"},
		{"view with no columns", in(table("empty_view"), "", ""), `models: view "empty_view" has no columns`},
		// The keys' casing keeps these apart (Id, ID), so only views sees them.
		{"two columns, one field", in(table("dup_view", "id", "ID"), "", ""), `models: view "dup_view": columns "id" and "ID" both give the field "ID"`},
		{"two views, one type", in(table("id_view", "x")+", "+table("ID_view", "x"), "", ""), `models: views "id_view" and "ID_view" both give sqlc the Go type "IDView"`},
		{"query named like the method", in(table("order_view", "id"), "", `{"name": "ListOrderView"}`), `models: query "ListOrderView" clashes with the listing method of view "order_view"`},
		{"query with the constant listing", in(table("order_view", "id"), "", `{"name": "Listing"}`), `models: query "Listing" gives sqlc the constant "listing", which hides a name the views file uses`},
		{"query named listing", in(table("order_view", "id"), "", `{"name": "listing"}`), `models: query "listing" gives sqlc the constant "listing", which hides a name the views file uses`},
		{"query hiding len", in(table("order_view", "id"), "", `{"name": "Len"}`), `models: query "Len" gives sqlc the constant "len", which hides a name the views file uses`},
		{"query hiding column", in(table("order_view", "id"), "", `{"name": "Column"}`), `models: query "Column" gives sqlc the constant "column", which hides a name the views file uses`},
		{"query named like a column set", in(table("order_view", "id"), "", `{"name": "OrderViewColumns"}`), `models: view "order_view": its column set "OrderViewColumns" is already a query's, a relation's or an enum's Go name`},
		{"relation named like a column set", in(table("order_view", "id")+", "+table("order_view_columns", "id"), "", ""), `models: view "order_view": its column set "OrderViewColumns" is already a query's, a relation's or an enum's Go name`},
		{"query hiding context", in(table("order_view", "id"), "", `{"name": "Context"}`), `models: query "Context" gives sqlc the constant "context", which hides a name the views file uses`},
		{"query hiding any", in(table("order_view", "id"), "", `{"name": "Any"}`), `models: query "Any" gives sqlc the constant "any", which hides a name the views file uses`},
		{"query hiding panic", in(table("order_view", "id"), "", `{"name": "Panic"}`), `models: query "Panic" gives sqlc the constant "panic", which hides a name the views file uses`},
		{"enum constant named like a column set", in(table("order_view", "id"), enum("order_view", "columns"), ""), `models: view "order_view": its column set "OrderViewColumns" is already a query's, a relation's or an enum's Go name`},
		{"query named like an oxen method", in(table("oxen_view", "id"), "", `{"name": "ListOxView"}`), `models: query "ListOxView" clashes with the listing method of view "oxen_view"`},
		{"enum named Listings", in(table("order_view", "id"), enum("listings", "a"), ""), `models: enum "listings" gives sqlc the Go name "Listings", which views declares`},
	} {
		t.Run(c.name, func(t *testing.T) {
			f := &failure{TB: t}
			files := genxtest.RenderParams(f, root, "views", nil, c.input(t))
			if f.msg == "" {
				t.Fatalf("no refusal; wrote %v", names(files))
			}
			if !strings.Contains(f.msg, c.want) {
				t.Errorf("message:\n%s\nwant it to contain:\n%s", f.msg, c.want)
			}
			for _, g := range []string{"labels", "enums"} {
				f := &failure{TB: t}
				genxtest.RenderParams(f, root, g, nil, c.input(t))
				if f.msg != "" {
					t.Errorf("%s refused it too: %s", g, f.msg)
				}
			}
		})
	}
}

// TestEveryNameAFileUsesIsRefused: sqlc declares a constant for each query, and
// one with the name of a package the file imports, or of a predeclared name it
// uses, stops it from compiling. So each such name of the files as they are has
// to be in the generator's list.
func TestEveryNameAFileUsesIsRefused(t *testing.T) {
	golden := func(name string) []byte {
		b, err := os.ReadFile(filepath.Join("testdata", "golden", name))
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	state, view := enum("state", "a"), table("order_view", "id")
	report := query("GoodReport", ":many", day, col{name: "state", typ: "state"})
	for _, c := range []struct {
		name, generator, tables, queries string
		file                             []byte
	}{
		{"views", "views", view, "", golden("shop-defaults_views.go.txt")},
		{"a report alone", "views", "", report + ", ",
			only(t, render(t, "views", nil, request(t, "public", public("", state), report)), "models/zz_models_views.go")},
		{"enums", "enums", "", "", golden("shop-defaults_enums.go.txt")},
		{"pgx", "pgx", "", "", golden("shop-defaults_pgx.go.txt")},
		{"tables", "tables", view, "", golden("shop-defaults_tables.go.txt")},
	} {
		file, err := parser.ParseFile(token.NewFileSet(), c.name, c.file, 0)
		if err != nil {
			t.Fatal(err)
		}
		used := map[string]bool{}
		for _, i := range file.Imports {
			p := strings.Trim(i.Path.Value, `"`)
			if base := path.Base(p); len(base) > 1 && base[0] == 'v' && base[1] <= '9' { // pgx/v5 is package pgx
				p = path.Dir(p)
			}
			used[path.Base(p)] = true
		}
		ast.Inspect(file, func(n ast.Node) bool {
			if id, ok := n.(*ast.Ident); ok && types.Universe.Lookup(id.Name) != nil {
				used[id.Name] = true
			}
			return true
		})
		if len(used) < 3 && !(c.generator == "tables" && used["table"]) { // a tables file uses one name
			t.Errorf("%s: only %v found", c.name, used)
		}
		for name := range used {
			if name == "_" {
				continue
			}
			q := strings.ToUpper(name[:1]) + name[1:]
			in := request(t, "public", public(c.tables, state), c.queries+fmt.Sprintf(`{"name": %q}`, q))
			f := &failure{TB: t}
			genxtest.RenderParams(f, root, c.generator, nil, in)
			if want := fmt.Sprintf(`gives sqlc the constant %q, which hides a name`, name); !strings.Contains(f.msg, want) {
				t.Errorf("%s: the file uses %s, and a query named %s isn't refused: %q", c.name, name, q, f.msg)
			}
		}
	}
}

// TestViewsControlCharacter: a newline in a view's name never reaches the
// generated comment; the shared rule refuses it first.
func TestViewsControlCharacter(t *testing.T) {
	f := &failure{TB: t}
	genxtest.RenderParams(f, root, "views", nil, request(t, "public", public(table("order\n_view", "id"), ""), ""))
	if !strings.Contains(f.msg, "isn't a Go identifier") {
		t.Errorf("message %q", f.msg)
	}
}

// TestPgxNoEnums: a query hiding a pgx name is not refused when the schema has
// no enums, since pgx writes nothing.
func TestPgxNoEnums(t *testing.T) {
	in := request(t, "public", public(table("note", "id"), ""), `{"name": "Pgx"}`)
	if files := render(t, "pgx", nil, in); len(files) != 0 {
		t.Errorf("pgx wrote %v for a schema without enums", names(files))
	}
}

// TestPgxRefusals: the cases of interface §6 that are pgx's own. labels,
// enums and views make none of them.
func TestPgxRefusals(t *testing.T) {
	in := func(tables, enums, queries string) func(t *testing.T) genxtest.Input {
		return func(t *testing.T) genxtest.Input { return request(t, "public", public(tables, enums), queries) }
	}
	for _, c := range []struct {
		name  string
		input func(t *testing.T) genxtest.Input
		want  string
	}{
		{"enum named RegisterTypes", in("", enum("register_types", "a"), ""), `models: enum "register_types" gives sqlc the Go name "RegisterTypes", which pgx declares`},
		{"query hiding context", in("", enum("kind", "a"), `{"name": "Context"}`), `models: query "Context" gives sqlc the constant "context", which hides a name the pgx file uses`},
		{"query hiding pgx", in("", enum("kind", "a"), `{"name": "Pgx"}`), `models: query "Pgx" gives sqlc the constant "pgx", which hides a name the pgx file uses`},
		{"query named pgx", in("", enum("kind", "a"), `{"name": "pgx"}`), `models: query "pgx" gives sqlc the constant "pgx", which hides a name the pgx file uses`},
		{"query hiding string", in("", enum("kind", "a"), `{"name": "String"}`), `models: query "String" gives sqlc the constant "string", which hides a name the pgx file uses`},
		{"query hiding error", in("", enum("kind", "a"), `{"name": "Error"}`), `models: query "Error" gives sqlc the constant "error", which hides a name the pgx file uses`},
		{"query hiding nil", in("", enum("kind", "a"), `{"name": "Nil"}`), `models: query "Nil" gives sqlc the constant "nil", which hides a name the pgx file uses`},
	} {
		t.Run(c.name, func(t *testing.T) {
			f := &failure{TB: t}
			files := genxtest.RenderParams(f, root, "pgx", nil, c.input(t))
			if f.msg == "" {
				t.Fatalf("no refusal; wrote %v", names(files))
			}
			if !strings.Contains(f.msg, c.want) {
				t.Errorf("message:\n%s\nwant it to contain:\n%s", f.msg, c.want)
			}
			others := []string{"labels", "views"}
			if !strings.Contains(c.want, `"string"`) && !strings.Contains(c.want, `"error"`) && !strings.Contains(c.want, `"nil"`) {
				others = append(others, "enums") // names the enums file doesn't use
			}
			for _, g := range others {
				f := &failure{TB: t}
				genxtest.RenderParams(f, root, g, nil, c.input(t))
				if f.msg != "" {
					t.Errorf("%s refused it too: %s", g, f.msg)
				}
			}
		})
	}
}

// TestTables: a relation's variable is sqlc's Go type for it and "Table",
// whatever the prefix, and its value is the name in SQL, as it is.
func TestTables(t *testing.T) {
	in := request(t, "public", public(strings.Join([]string{table("app_orders", "id"), table("people", "id"),
		table("order_view", "id"), table("2nd_status", "id")}, ", "), ""), "")
	got := only(t, render(t, "tables", map[string]any{"table_prefix": "app_"}, in), "models/zz_models_tables.go")
	for _, want := range []string{
		`AppOrderTable = table.Of("app_orders")`, `PersonTable = table.Of("people")`,
		`OrderViewTable = table.Of("order_view")`, `_2ndStatusTable = table.Of("2nd_status")`,
	} {
		if !bytes.Contains(squeeze(got), []byte(want)) {
			t.Errorf("no %s in\n%s", want, got)
		}
	}
}

// squeeze makes one space of each run of them, which gofmt's alignment adds.
func squeeze(b []byte) []byte { return []byte(strings.Join(strings.Fields(string(b)), " ")) }

// TestLargeSchema: a schema of a grown app, with 500 tables, 200 of them views, 1,600 queries and
// 160 enums. genx ends a generator after 30 seconds, and tables, which looked for each
// name among all the others, one by one, needed longer.
func TestLargeSchema(t *testing.T) {
	var tables, enums, queries []string
	for i := range 500 {
		name := fmt.Sprintf("customer_categories_%d_entries", i)
		if i < 200 {
			name = fmt.Sprintf("customer_%d_view", i)
		}
		tables = append(tables, table(name, "id", "name"))
	}
	for i := range 160 {
		enums = append(enums, enum(fmt.Sprintf("state_%d", i), "new", "paid", "sent", "done"))
	}
	for i := range 1600 {
		queries = append(queries, fmt.Sprintf(`{"name":"Query%d","cmd":":exec"}`, i))
	}
	in := request(t, "public", public(strings.Join(tables, ","), strings.Join(enums, ",")), strings.Join(queries, ","))
	took := map[string]time.Duration{}
	for _, g := range generators {
		start := time.Now()
		if files := genxtest.RenderParams(t, root, g, nil, in); len(files) != 1 {
			t.Errorf("%s wrote %v", g, names(files))
		}
		took[g] = time.Since(start)
		t.Logf("%s: %v", g, took[g].Round(time.Millisecond))
	}
	// Against each other and not the clock, which the race detector and a busy
	// machine stretch for all of them. views, the slowest, takes 2 to 3 times as
	// long as the fastest; when it looked names up one by one it took 40 times.
	fastest := slices.Min(slices.Collect(maps.Values(took)))
	for g, d := range took {
		if d > 8*fastest {
			t.Errorf("%s took %v, %d times the fastest generator's %v", g, d.Round(time.Millisecond), d/fastest, fastest.Round(time.Millisecond))
		}
	}
}

// TestTablesRefusals: the cases of interface §6 that are tables' own. labels
// refuses none of them.
func TestTablesRefusals(t *testing.T) {
	in := func(tables, enums, queries string) func(t *testing.T) genxtest.Input {
		return func(t *testing.T) genxtest.Input { return request(t, "public", public(tables, enums), queries) }
	}
	note := table("note", "id")
	for _, c := range []struct {
		name  string
		input func(t *testing.T) genxtest.Input
		want  string
	}{
		{"query hiding table", in(note, "", `{"name": "Table"}`), `models: query "Table" gives sqlc the constant "table", which hides a name the tables file uses`},
		{"outside ASCII", in(table("caf\u00e9", "id"), "", ""), "models: table \"caf\u00e9\": sqlc's Go name for it can't be derived"},
		{"no name in the singular", in(table("s", "id"), "", ""), `models: table "s": sqlc's Go name for it can't be derived`},
		{"a query of that name", in(note, "", `{"name": "NoteTable"}`), `models: table "note": its name's variable "NoteTable" is already a query's, a relation's or an enum's Go name`},
		{"a table of that name", in(note+", "+table("note_tables", "id"), "", ""), `models: table "note": its name's variable "NoteTable" is already a query's, a relation's or an enum's Go name`},
		{"an enum of that name", in(note, enum("note_table", "a"), ""), `models: table "note": its name's variable "NoteTable" is already a query's, a relation's or an enum's Go name`},
		{"an enum's constant of that name", in(note, enum("note", "table"), ""), `models: table "note": its name's variable "NoteTable" is already a query's, a relation's or an enum's Go name`},
		{"two tables, one type", in(note+", "+table("notes", "id"), "", ""), `models: tables "note" and "notes" both give the variable "NoteTable"`},
	} {
		t.Run(c.name, func(t *testing.T) {
			f := &failure{TB: t}
			files := genxtest.RenderParams(f, root, "tables", nil, c.input(t))
			if f.msg == "" {
				t.Fatalf("no refusal; wrote %v", names(files))
			}
			if !strings.Contains(f.msg, c.want) {
				t.Errorf("message:\n%s\nwant it to contain:\n%s", f.msg, c.want)
			}
			f = &failure{TB: t}
			genxtest.RenderParams(f, root, "labels", nil, c.input(t))
			if f.msg != "" {
				t.Errorf("labels refused it too: %s", f.msg)
			}
		})
	}
}

// TestEnumsRefusals: a query whose constant hides a name the enums file
// uses (§6, A5). labels makes no such refusal; a schema without enums
// writes no enums file and refuses nothing.
func TestEnumsRefusals(t *testing.T) {
	for _, name := range []string{"Fmt", "I18n", "Option", "String", "Error", "Nil", "Byte", "fmt"} {
		t.Run(name, func(t *testing.T) {
			q := `{"name": "` + name + `"}`
			c := strings.ToLower(name[:1]) + name[1:]
			f := &failure{TB: t}
			files := genxtest.RenderParams(f, root, "enums", nil, request(t, "public", public("", enum("kind", "a")), q))
			want := `models: query "` + name + `" gives sqlc the constant "` + c + `", which hides a name the enums file uses`
			if !strings.Contains(f.msg, want) {
				t.Fatalf("message %q, want %q; wrote %v", f.msg, want, names(files))
			}
			f = &failure{TB: t}
			genxtest.RenderParams(f, root, "labels", nil, request(t, "public", public("", enum("kind", "a")), q))
			if f.msg != "" {
				t.Errorf("labels refused it too: %s", f.msg)
			}
			f = &failure{TB: t}
			genxtest.RenderParams(f, root, "enums", nil, request(t, "public", public(table("note", "id"), ""), q))
			if f.msg != "" {
				t.Errorf("enums refused it without an enum: %s", f.msg)
			}
		})
	}
}

// TestReadableValue: enum values' English text follows readableValue (§5.1, §5.3, A5.5),
// while tables and columns keep readable.
func TestReadableValue(t *testing.T) {
	in := request(t, "public", public(
		table("user_note", "userID"),
		enum("a",
			"in_review", "credit-card", "bank/transfer", "cash:on:delivery",
			"userID", "HTTPServer", "ABcDEf", "u2f", "level_3",
			"caf\u00e9", "\u00e9tat", "!!", "", "__", "id",
		)+", "+enum("b", "inReview"),
	), "")
	raw := only(t, render(t, "labels", nil, in), "models/zz_models.labels.json")
	var doc struct {
		Labels []struct {
			Key  string `json:"key"`
			Path string `json:"path"`
			Text string `json:"text"`
			Var  string `json:"var"`
		} `json:"labels"`
	}
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatal(err)
	}
	got := make(map[string]string, len(doc.Labels))
	for _, l := range doc.Labels {
		got[l.Key] = l.Text
	}
	for _, tc := range []struct {
		key, want string
	}{
		{"enum.a.in_review", "In Review"},
		{"enum.a.credit-card", "Credit Card"},
		{"enum.a.bank/transfer", "Bank/transfer"},
		{"enum.a.cash:on:delivery", "Cash:on:delivery"},
		{"enum.b.inReview", "In Review"},
		{"enum.a.userID", "User ID"},
		{"enum.a.HTTPServer", "HTTP Server"},
		{"enum.a.ABcDEf", "A Bc D Ef"},
		{"enum.a.u2f", "U2f"},
		{"enum.a.level_3", "Level 3"},
		{"enum.a.caf\u00e9", "Caf\u00e9"},
		{"enum.a.\u00e9tat", "\u00e9tat"},
		{"enum.a.!!", "!!"},
		{"enum.a.", ""},
		{"enum.a.__", "__"},
		{"enum.a.id", "Id"},
		{"table.user_note", "User Note"},
		{"table.user_note.UserNote_UserID", "UserID"},
	} {
		if g, ok := got[tc.key]; !ok || g != tc.want {
			t.Errorf("key %q: got %q (present=%v), want %q", tc.key, g, ok, tc.want)
		}
	}
}

// Reports (interface §4.3, A10). A column of a query, as sqlc v1.29.0
// writes it: a type of sqlc's, and whether it is NOT NULL.
type col struct {
	name, typ string
	notNull   bool
	table     string // the table it is read from, if it is
}

func (c col) json() string {
	table := "null"
	if c.table != "" {
		table = fmt.Sprintf(`{"schema": "", "name": %q}`, c.table)
	}
	return fmt.Sprintf(`{"name": %q, "original_name": %q, "not_null": %v, "type": {"schema": "", "name": %q}, "table": %s, "embed_table": null}`,
		c.name, c.name, c.notNull, c.typ, table)
}

func jsons(cols []col) string {
	var cs []string
	for _, c := range cols {
		cs = append(cs, c.json())
	}
	return strings.Join(cs, ", ")
}

func query(name, cmd string, cols ...col) string {
	return fmt.Sprintf(`{"name": %q, "cmd": %q, "columns": [%s]}`, name, cmd, jsons(cols))
}

func typedTable(name string, cols ...col) string {
	return fmt.Sprintf(`{"rel": {"name": %q}, "comment": "", "columns": [%s]}`, name, jsons(cols))
}

var (
	day   = col{name: "day", typ: "date", notNull: true}
	total = col{name: "total", typ: "pg_catalog.numeric", notNull: true}
)

// TestWithoutReports: without a report, what the shop fixture gives is what
// it gave before reports: the golden files, up to the first report. The
// queries stay, under names that don't end in Report.
func TestWithoutReports(t *testing.T) {
	b, err := os.ReadFile(shopRequest.Path)
	if err != nil {
		t.Fatal(err)
	}
	b = bytes.ReplaceAll(b, []byte(`Report",`), []byte(`Rows",`))
	in := genxtest.Input{Path: filepath.Join(t.TempDir(), "request.json"), Domain: domain}
	if err := os.WriteFile(in.Path, b, 0o644); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct{ generator, file, golden, report string }{
		{"views", "models/zz_models_views.go", "shop-defaults_views.go.txt", "\n// KindsReportColumns are"},
		{"labels", "models/zz_models.labels.json", "shop-defaults.labels.json", ",\n    {\n      \"key\": \"table.kinds_report\""},
	} {
		want, err := os.ReadFile(filepath.Join("testdata", "golden", c.golden))
		if err != nil {
			t.Fatal(err)
		}
		before, reports, ok := bytes.Cut(want, []byte(c.report))
		if !ok {
			t.Fatalf("%s has no report", c.golden)
		}
		if c.generator == "labels" { // the end of the file
			i := bytes.Index(reports, []byte("\n  ],"))
			before = append(bytes.Clone(before), reports[i:]...)
		}
		if got := only(t, render(t, c.generator, nil, in), c.file); !bytes.Equal(got, before) {
			t.Errorf("%s: without reports, got:\n%s", c.generator, got)
		}
	}
}

// TestArrays: the arrays that get a column (§4.6, A12), in a view and in a
// report, by how sqlc v1.29.0 writes their type: in a view its schema is part
// of the name. Every other one is left out, since sqlc's field is no slice
// that column.Each reads, and the package would panic when it is initialized.
func TestArrays(t *testing.T) {
	for _, tc := range []struct {
		schema, name string
		dims         int
		want         string // the kind of its values, or how the comment writes it
	}{
		{"", "text", 1, "column.Text"},
		{"pg_catalog", "varchar", 1, "column.Text"},
		{"pg_catalog", "bpchar", 1, "column.Text"},
		{"", "citext", 1, "column.Text"},
		{"pg_catalog", "int8", 1, "column.Integer"},
		{"", "mood", 1, "column.Enum"},
		{"public", "mood", 1, "column.Enum"},
		{"", "text", 2, "text[][]"},
		{"", "text", 0, "text"},   // sqlc's field is no slice
		{"", "_int2", 0, "_int2"}, // pg_constraint.conkey
		{"", "uuid", 1, "uuid[]"},
		{"", "date", 1, "date[]"},
		{"", "char", 1, "char[]"},
		{"pg_catalog", "char", 1, "char[]"},
		{"pg_catalog", "text", 1, "text[]"},
		{"", "varchar", 1, "varchar[]"},
		{"", "bpchar", 1, "bpchar[]"},
	} {
		column := func(schema, name string) string {
			return fmt.Sprintf(`{"name": "xs", "not_null": true, "is_array": true, "array_dims": %d, "type": {"schema": %q, "name": %q}}`, tc.dims, schema, name)
		}
		flat := tc.name
		if tc.schema != "" {
			flat = tc.schema + "." + tc.name
		}
		in := request(t, "public",
			public(fmt.Sprintf(`{"rel": {"name": "toy_view"}, "comment": "", "columns": [%s]}`, column("", flat)), enum("mood", "happy")),
			fmt.Sprintf(`{"name": "ToysReport", "cmd": ":many", "columns": [%s, %s]}`, day.json(), column(tc.schema, tc.name)))
		views := string(only(t, render(t, "views", nil, in), "models/zz_models_views.go"))
		getters, left := "column.Each("+tc.want+",", "xs ("+tc.want+")"
		if n := strings.Count(views, getters) + strings.Count(views, left); n != 2 {
			t.Errorf("%s with %d dimensions: want %s in the view's set and in the report's:\n%s", flat, tc.dims, tc.want, views)
		}
	}
}

// TestReportsIgnored: another command, or a name that doesn't end in
// Report, makes no report.
func TestReportsIgnored(t *testing.T) {
	for _, q := range []string{
		query("FeesReport", ":one", day, total),
		query("FeesReport", ":exec"),
		query("FeesReport", ":execrows"),
		query("FeesReport", ":batchmany", day, total),
		query("ReportFees", ":many", day, total),
		query("FeesReports", ":many", day, total),
		query("Feesreport", ":many", day, total),
	} {
		in := request(t, "public", public(table("note", "id"), ""), q)
		if files := render(t, "views", nil, in); len(files) != 0 {
			t.Errorf("views wrote %v for %s", names(files), q)
		}
		if labels := only(t, render(t, "labels", nil, in), "models/zz_models.labels.json"); bytes.Contains(labels, []byte("eport")) {
			t.Errorf("labels for %s:\n%s", q, labels)
		}
	}
}

// TestReportNames: the names a report gives (§5.2). Its set and row are
// named after the query as written, its labels after it in snake case, as a
// view of that name. A file with no view declares no Listings, imports no
// listing, and lets a query hide the names only a listing uses.
func TestReportNames(t *testing.T) {
	fee := col{name: "shop_fee", typ: "numeric"}
	in := request(t, "public", public("", ""), strings.Join([]string{
		query("RevenueReport", ":many", day, fee),
		query("HTTPTop10FeesReport", ":many", day, col{name: "customer_id", typ: "bigint", notNull: true}),
		query("Shop_FeesReport", ":many", day, total),
		query("Report", ":many", day, total),
		query("Listing", ":one", day),
	}, ", "))
	params := map[string]any{"table_prefix": "shop_"}
	views := string(only(t, render(t, "views", params, in), "models/zz_models_views.go"))
	for _, want := range []string{
		"// RevenueReportColumns are the RevenueReport query's columns, for a table package (A10).\nvar RevenueReportColumns = struct {",
		"ShopFee column.Column[RevenueReportRow]",
		`"shop_fee"`, "L10nRevenueReport_Fee,",
		"var HTTPTop10FeesReportColumns = struct {", "CustomerID column.Column[HTTPTop10FeesReportRow]", "L10nHttpTop10FeesReport_CustomerId,",
		"var Shop_FeesReportColumns = struct {", "column.Column[Shop_FeesReportRow]", "L10nFeesReport_Total,",
		"var ReportColumns = struct {", "L10nReport_Total,",
	} {
		if !strings.Contains(views, want) {
			t.Errorf("views file lacks %s:\n%s", want, views)
		}
	}
	for _, unwanted := range []string{"Listings", "models/listing", `"context"`} {
		if strings.Contains(views, unwanted) {
			t.Errorf("views file has %s:\n%s", unwanted, views)
		}
	}
	labels := string(only(t, render(t, "labels", params, in), "models/zz_models.labels.json"))
	for _, want := range []string{
		`"key": "table.revenue_report",
      "path": "table.revenue_report",
      "text": "Revenue Report",
      "var": "L10nRevenueReport"`,
		`"key": "table.revenue_report.RevenueReport_Fee",
      "path": "table.revenue_report.shop_fee",
      "text": "Fee",
      "var": "L10nRevenueReport_Fee"`,
		`"key": "table.http_top10_fees_report.HttpTop10FeesReport_CustomerId"`,
		`"key": "table.shop_fees_report",
      "path": "table.shop_fees_report",
      "text": "Fees Report",
      "var": "L10nFeesReport"`,
	} {
		if !strings.Contains(labels, want) {
			t.Errorf("labels file lacks %s:\n%s", want, labels)
		}
	}
}

// TestReportRowType: the type of a report's rows. When its columns are
// exactly a table's, sqlc returns the table's own struct, named after the
// table's singular. Every want is what sqlc v1.29.0 generated for the same
// tables and queries (2026-12-22); the shop fixture and gentest compile one
// of each.
func TestReportRowType(t *testing.T) {
	id := col{name: "id", typ: "pg_catalog.int8", notNull: true}
	of := func(table string, cols ...col) []col {
		out := slices.Clone(cols)
		for i := range out {
			out[i].table = table
		}
		return out
	}
	null := func(c col) col { c.notNull = false; return c }
	for _, c := range []struct {
		name  string
		table string
		has   []col // the table's columns
		query []col
		want  string
	}{
		{"a table's columns", "daily_totals", []col{day, total}, of("daily_totals", day, total), "DailyTotal"},
		{"a city", "shop_cities", []col{id, day}, of("shop_cities", id, day), "ShopCity"},
		{"data", "order_data", []col{id, day}, of("order_data", id, day), "OrderDatum"},
		{"status", "statuses", []col{id, day}, of("statuses", id, day), "Status"},
		{"upper case", "Boxes", []col{id, day}, of("Boxes", id, day), "Box"},
		{"news", "news", []col{id, day}, of("news", id, day), "News"},
		{"people", "people", []col{id, day}, of("people", id, day), "Person"},
		{"another order", "daily_totals", []col{day, total}, of("daily_totals", total, day), "FeesReportRow"},
		{"fewer columns", "daily_totals", []col{id, day, total}, of("daily_totals", day, total), "FeesReportRow"},
		{"one computed", "daily_totals", []col{day, total}, append(of("daily_totals", day), total), "FeesReportRow"},
		{"of a CTE", "daily_totals", []col{day, total}, of("x", day, total), "FeesReportRow"},
		{"an outer join, a bigint among them", "daily_totals", []col{id, day}, of("daily_totals", null(id), null(day)), "FeesReportRow"},
	} {
		t.Run(c.name, func(t *testing.T) {
			in := request(t, "public", public(typedTable(c.table, c.has...), ""), query("FeesReport", ":many", c.query...))
			views := string(only(t, render(t, "views", nil, in), "models/zz_models_views.go"))
			if !strings.Contains(views, "column.Column["+c.want+"]{") {
				t.Errorf("the rows aren't %s:\n%s", c.want, views)
			}
		})
	}
}

// TestReportRowTypeOfOddRequests: what a request may hold that sqlc v1.29.0
// wasn't seen to write: no original_name, and an enum's type with its schema.
func TestReportRowTypeOfOddRequests(t *testing.T) {
	status := col{name: "status", typ: "public.order_status", notNull: true}
	joined := []col{{name: "day", typ: "date", table: "days"}, {name: "status", typ: "public.order_status", table: "days"}}
	same := []col{{name: "day", typ: "date", notNull: true, table: "days"}, {name: "status", typ: "public.order_status", notNull: true, table: "days"}}
	for _, c := range []struct{ name, query, want string }{
		{"no original_name", strings.NewReplacer(`"original_name": "day"`, `"original_name": ""`, `"original_name": "status"`, `"original_name": ""`).Replace(query("FeesReport", ":many", same...)), "Day"},
		{"an outer join of an enum", query("FeesReport", ":many", joined...), "FeesReportRow"},
	} {
		in := request(t, "public", public(typedTable("days", day, status), enum("order_status", "paid")), c.query)
		views := string(only(t, render(t, "views", nil, in), "models/zz_models_views.go"))
		if !strings.Contains(views, "column.Column["+c.want+"]{") {
			t.Errorf("%s: the rows aren't %s:\n%s", c.name, c.want, views)
		}
	}
}

// TestReportRefusals: the reports views refuses (§6, A10). labels and enums
// don't, since an app may use them without views: labels leaves the report's
// labels out.
func TestReportRefusals(t *testing.T) {
	const orRename = `, or give the query a name that doesn't end in "Report"`
	note := table("note", "id")
	named := func(name string) col { return col{name: name, typ: "bigint", notNull: true} }
	unnamed, embed := named(""), strings.Replace(query("FeesReport", ":many", named("note"), day), `"embed_table": null`, `"embed_table": {"name": "note"}`, 1)
	outer := []col{{name: "day", typ: "date", table: "days"}, {name: "total", typ: "pg_catalog.numeric", table: "days"}}
	for _, c := range []struct {
		name                          string
		engine, tables, enums, prefix string
		query                         string
		want                          string
	}{
		{name: "another engine", engine: "mysql", tables: note, query: query("FeesReport", ":many", day, total),
			want: `models: query "FeesReport": a report's columns need PostgreSQL, and the request's engine is "mysql"; leave views out of the generators` + orRename},
		{name: "a name outside ASCII", tables: note, query: query("Caf\u00e9Report", ":many", day, total),
			want: "models: query \"Caf\u00e9Report\": a report's name has only ASCII letters, digits and _, and starts with no digit; rename it" + orRename},
		{name: "a name that starts with a digit", tables: note, query: query("2FeesReport", ":many", day, total),
			want: `models: query "2FeesReport": a report's name has only ASCII letters, digits and _, and starts with no digit; rename it` + orRename},
		{name: "a name with a hyphen", tables: note, query: query("Daily-FeesReport", ":many", day, total),
			want: `models: query "Daily-FeesReport": a report's name has only ASCII letters, digits and _, and starts with no digit; rename it` + orRename},
		{name: "a name that is the prefix", tables: note, prefix: "fees_report", query: query("FeesReport", ":many", day, total),
			want: `models: query "FeesReport": nothing is left of its name, "fees_report" in snake case, after table_prefix; rename it` + orRename},
		{name: "an embedded struct", tables: note, query: embed,
			want: `models: query "FeesReport": its row has a struct from sqlc.embed, not a column; select that table's columns by name` + orRename},
		{name: "no columns", tables: note, query: query("FeesReport", ":many"),
			want: `models: query "FeesReport": it returns no columns; select some` + orRename},
		{name: "one column", tables: note, query: query("FeesReport", ":many", total),
			want: `models: query "FeesReport": it returns one column, so sqlc gives it a bare value and no row type; select a second column` + orRename},
		{name: "a column with no name", tables: note, query: query("FeesReport", ":many", day, unnamed),
			want: `models: query "FeesReport": its column 2 has no name; name it with AS` + orRename},
		{name: "a column that is no identifier", tables: note, query: query("FeesReport", ":many", day, named("Total (EGP)")),
			want: `models: query "FeesReport": its column "Total (EGP)" gives no Go identifier; name it with AS, in letters, digits and _` + orRename},
		{name: "a column outside ASCII", tables: note, query: query("FeesReport", ":many", day, named("pr\u00e9nom")),
			want: "models: query \"FeesReport\": its column \"pr\u00e9nom\" gives no Go identifier; name it with AS, in letters, digits and _" + orRename},
		{name: "two columns, one name", tables: note, query: query("FeesReport", ":many", day, named("count"), named("count")),
			want: `models: query "FeesReport": its columns "count" and "count" both give the field "Count"; name them apart with AS` + orRename},
		{name: "two columns, one key", tables: note, query: query("FeesReport", ":many", named("id"), named("Id")),
			want: `models: query "FeesReport" column "id" and query "FeesReport" column "Id" both give the key "table.fees_report.FeesReport_Id"; rename one` + orRename},
		{name: "a row only sqlc's options decide", tables: typedTable("days", day, total), query: query("FeesReport", ":many", outer...),
			want: `models: query "FeesReport": whether sqlc returns table "days"'s struct or "FeesReportRow" depends on its Go options, which models can't see; add a column or rename one with AS` + orRename},
		{name: "a query named like the set", tables: note, query: query("FeesReport", ":many", day, total) + ", " + query("FeesReportColumns", ":one", day),
			want: `models: query "FeesReport": its column set "FeesReportColumns" is already a query's, a relation's or an enum's Go name; rename one` + orRename},
		{name: "an enum named like the set", tables: note, enums: enum("fees_report_columns", "a"), query: query("FeesReport", ":many", day, total),
			want: `models: query "FeesReport": its column set "FeesReportColumns" is already a query's, a relation's or an enum's Go name; rename one` + orRename},
		{name: "an enum's constant named like the set", tables: note, enums: enum("fees", "report_columns"), query: query("FeesReport", ":many", day, total),
			want: `models: query "FeesReport": its column set "FeesReportColumns" is already a query's, a relation's or an enum's Go name; rename one` + orRename},
		{name: "an enum's Null type named like the set", tables: note, enums: enum("fees_report_columns", "a"), query: query("NullFeesReport", ":many", day, total),
			want: `models: query "NullFeesReport": its column set "NullFeesReportColumns" is already a query's, a relation's or an enum's Go name; rename one` + orRename},
		{name: "a query's constant named like the set", tables: note, query: query("feesReport", ":many", day, total) + ", " + query("FeesReportColumns", ":one", day),
			want: `models: query "feesReport": its column set "feesReportColumns" is already a query's, a relation's or an enum's Go name; rename one` + orRename},
		{name: "a table named like the report", tables: table("fees_report", "id"), query: query("FeesReport", ":many", day, total),
			want: `models: table "fees_report" and query "FeesReport" both give the key "table.fees_report"; rename one` + orRename},
		{name: "a table with its variable", tables: table("app_fees_report", "id"), prefix: "app_", query: query("FeesReport", ":many", day, total),
			want: `models: table "app_fees_report" and query "FeesReport" both give the variable "L10nFeesReport"; rename one` + orRename},
		{name: "an enum value with its variable", tables: note, enums: enum("fees", "report"), query: query("FeesReport", ":many", day, total),
			want: `models: enum "fees" value "report" and query "FeesReport" both give the variable "L10nFeesReport"; rename one` + orRename},
		{name: "two reports, one relation", tables: note, query: query("FeesReport", ":many", day, total) + ", " + query("Fees_Report", ":many", day, total),
			want: `models: query "FeesReport" and query "Fees_Report" both give the key "table.fees_report"; rename one` + orRename},
		{name: "a query hiding any", tables: note, query: query("GoodReport", ":many", day, total) + ", " + query("Any", ":one", day),
			want: `models: query "Any" gives sqlc the constant "any", which hides a name the views file uses`},
	} {
		t.Run(c.name, func(t *testing.T) {
			engine := c.engine
			if engine == "" {
				engine = "postgresql"
			}
			in := engineRequest(t, engine, "public", public(c.tables, c.enums), c.query)
			params := map[string]any{"table_prefix": c.prefix}
			f := &failure{TB: t}
			files := genxtest.RenderParams(f, root, "views", params, in)
			if f.msg == "" {
				t.Fatalf("no refusal; wrote %v", names(files))
			}
			if !strings.Contains(f.msg, c.want) {
				t.Errorf("message:\n%s\nwant it to contain:\n%s", f.msg, c.want)
			}
			render(t, "enums", params, in)
			if !strings.Contains(c.want, "eesReport") && !strings.Contains(c.want, "Caf\u00e9Report") {
				return // the report itself is fine
			}
			without := engineRequest(t, engine, "public", public(c.tables, c.enums), "")
			const file = "models/zz_models.labels.json"
			got, want := render(t, "labels", params, in)[file], render(t, "labels", params, without)[file]
			if !bytes.Equal(got, want) {
				t.Errorf("labels for a refused report:\n%s\nwant:\n%s", got, want)
			}
		})
	}
}
