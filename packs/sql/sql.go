// Package sql provides database steps: services, seeds, selections (with
// polling and JSONB containment), JSON column assertions, row locks and
// trigger fault injection, before a row's insert, update or delete (PostgreSQL, Oracle and Db2).
package sql

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/nimbusxr/axx/core"
)

// Pack returns the SQL pack.
func Pack() core.Pack { return pack{} }

type pack struct{}

// whereTable is the table of a step that picks rows by their values: rows
// says who holds them, like "the selected rows hold".
func whereTable(rows string) *core.TableDoc {
	return &core.TableDoc{
		Columns: []string{"column", "value"},
		Note: "Each row names a column and the value " + rows + " in it, of the column's type: a value of another type fails at once and says what to write " +
			"(`10115` on a text column asks for `\"10115\"`, and `12` on a decimal one for `12.0`); dates, times, UUIDs and the like are strings; `null` is `IS NULL`.",
		Values: core.JSONValues,
	}
}

// numbered is how selections are numbered, for the steps that retrieve one.
const numbered = "Selections are numbered in the order they are retrieved, whatever ordinal the step says; `the selection` means the first."

func (pack) Manifest() core.Manifest {
	return core.Manifest{
		Name:      "sql",
		Namespace: "sql",
		Doc: "Seed, query and assert on relational databases. PostgreSQL is fully supported (including JSONB and " +
			"trigger fault injection); Oracle and Db2 have all of it but JSONB; MySQL/MariaDB, SQL Server and H2 support seeds, selections, row counts and locks, " +
			"and SQLite all of them but locks. JDBC URLs (jdbc:postgresql://...) are accepted as-is.",
		Params: []core.ParamType{
			{
				Name: "dbService", Regexps: []string{`([^\s]+)`},
				Doc:      "the name of a database registered in the scenario",
				Examples: []string{"parcels-db"},
				Transform: func(sc *core.Scenario, name string, _ []*string) (any, error) {
					return stateKey.Of(sc).services.Get(name)
				},
			},
			{
				Name: "sqlState", Regexps: []string{`ORA-[0-9]{5}`, `[0-9A-Za-z]{5}`},
				Doc:      "a five-character SQLSTATE error code, like `40001` (serialization failure) or `23505` (unique violation); on Oracle, an ORA error, like `ORA-20001`, or its five digits",
				Examples: []string{"40001", "23505", "ORA-20001"},
			},
		},
		Steps: steps(),
	}
}

func steps() []core.StepDef {
	var out []core.StepDef
	out = append(out,
		core.StepDef{
			ID: "sql.service", Keyword: "Given", Arg: core.ArgTable,
			Expr: "a(n) {word} database with the following properties:",
			Also: []string{"the {word} database with the following properties:"},
			Doc: "Register a database.\n\n" +
				"- The first database registered in a scenario is the default.\n" +
				"- The scheme of the `url` says which database it is: PostgreSQL (`postgres://`, `postgresql://`, `jdbc:postgresql:`), " +
				"MySQL or MariaDB (`mysql://`, `jdbc:mysql:`, `jdbc:mariadb:`), SQL Server (`sqlserver://`, `jdbc:sqlserver:`), " +
				"Oracle (`oracle://host:1521/service`, `jdbc:oracle:thin:@//host:1521/service`), " +
				"Db2 (`jdbc:db2://host:50000/database`, `db2://host:50000/database`), " +
				"H2 (`jdbc:h2:tcp://host:9092/~/parcels` for an H2 server's database, `jdbc:h2:file:./data/parcels;AUTO_SERVER=TRUE` for a file " +
				"database its service opened with that setting) " +
				"or SQLite (`sqlite:`, `file:`, `jdbc:sqlite:`).\n" +
				"- An H2 database in a service's memory (`jdbc:h2:mem:`), or a file opened without `AUTO_SERVER=TRUE`, is that service's alone: " +
				"the step says what URL to give the service for its test runs.\n" +
				"- A PostgreSQL URL connects without TLS unless it sets `sslmode`; its `currentSchema` sets the default schema.\n" +
				"- A Db2 URL takes its properties after the database, as IBM's JDBC driver does (`jdbc:db2://host:50001/parcels:currentSchema=DEPOT;sslConnection=true;`): " +
				"`currentSchema` sets the default schema, `sslConnection=true` connects with TLS, and `sslCertLocation` names a file of the certificates, in PEM, " +
				"to hold the server's to. A server that takes no password as it is gets it encrypted, with AES.",
			Table: &core.TableDoc{
				Columns: []string{"property", "value"},
				Rows: []core.TableRow{
					{Name: "url", Takes: "where the database is: a native or JDBC URL, like `postgres://localhost:5432/parcels`", Required: true},
					{Name: "user", Takes: "the user axx connects as; SQLite ignores it, but the table needs it all the same", Required: true},
					{Name: "password", Takes: "the user's password, with the cell left empty for a user that has none, like H2's `sa`; SQLite ignores it, but the table needs it all the same", Required: true},
					{Name: "schema", Takes: "a schema, kept for code that builds on the pack; the steps don't use it, so name tables `schema.table` " +
						"(or set a PostgreSQL or Db2 URL's `currentSchema`)"},
				},
				Note: "`url`, `user` and `password` can take `${env:…}` and `${sys:…}` references.",
			},
			Examples: []string{"Given a parcels-db database with the following properties:\n" +
				"  | url      | postgres://localhost:5432/parcels |\n" +
				"  | user     | parcels                           |\n" +
				"  | password | parcels                           |"},
			Run: addService,
		},
		core.StepDef{
			ID: "sql.seed", Keyword: "Given",
			Expr: "a {filepath} db seed[[ on {dbService}]]",
			Also: []string{"a {filepath} database seed[[ on {dbService}]]"},
			Doc: "Insert the rows of a dataset file, in the file's order and in one transaction.\n\n" +
				"- A YAML file (`.yaml`, `.yml`) maps each `schema.table` to a list of rows, each a mapping of column to value.\n" +
				"- A flat XML file (`.xml`) has a `<schema.table column=\"value\"/>` element per row inside `<dataset>`.\n" +
				"- A JSON file (`.json`) maps each `schema.table` to an array of rows.\n" +
				"- A CSV file (`.csv`) stands for its directory, which has a `<schema.table>.csv` file per table, " +
				"in the order its `table-ordering.txt` lists or else by name; a first line names the columns, and `null` is NULL. " +
				"The step takes the directory itself too.\n" +
				"- An Excel file (`.xlsx`) has a sheet per table, named after it, with a first row that names the columns; an empty cell is NULL.\n" +
				"- A value can be `[null]` for NULL, `[UNIX_TIMESTAMP]` for the seconds since 1970, or a time counted from now, like " +
				"`[DAY,NOW]`, `[DAY,PLUS,1]` or `[HOUR,MINUS,2]` (the unit is `DAY`, `HOUR`, `MIN` or `SEC`). " +
				"It is counted from the database's own clock, in its time zone (SQLite has none, so it is the machine's), so it agrees with what the database compares it to, " +
				"like `SYSDATE` or `now()`, wherever axx runs. A column that holds a moment, like `timestamptz`, holds that very moment.\n" +
				"- In YAML and JSON, a value that is a list or an object is stored as JSON text.\n" +
				"- A PostgreSQL `bytea` column takes its bytes in hexadecimal after `\\x`, like `\\x0a1bff00`. " +
				"In YAML, write it plain or in single quotes: in double quotes YAML reads the backslash itself.\n" +
				"- A row can set an identity column, whether the database calls it `GENERATED ALWAYS` or `IDENTITY`: the column takes what the row names. " +
				"PostgreSQL's sequence stays where it was, so give seeded rows ids the service will not reach.\n" +
				"- A row the database refuses, like one whose key exists already, fails the step, and nothing of the file is written.\n" +
				"- Seeded rows are never deleted.",
			Examples: []string{
				"Given a seeds/manifest-kestrel.yaml db seed",
				"Given a seeds/dispatching.yaml db seed on parcels-db",
				"Given a seeds/manifests/csv/bulk-manifest/parcels.manifest_lines.csv db seed",
			},
			Run: seedStep,
		},
		core.StepDef{
			ID: "sql.lock", Keyword: "Given", Arg: core.ArgTable,
			Expr: "the rows in the {word} table[[ on {dbService}]] are locked where:",
			Doc: "Lock the rows that match, with `SELECT ... FOR UPDATE` on a separate connection.\n\n" +
				"- The locks hold until the row locks are released or the scenario ends.\n" +
				"- Rows locked elsewhere, like by another scenario, are waited for 10 seconds at most; then the step fails.\n" +
				"- SQLite has no row locks: the step fails on it.",
			Table: whereTable("the locked rows hold"),
			Examples: []string{"Given the rows in the parcels.parcels table are locked where:\n" +
				"  | reference | PX-DSP-2001 |"},
			Run: lockStep,
		},
		core.StepDef{
			ID: "sql.unlock", Keyword: "Then",
			Expr:     "the row locks[[ on {dbService}]] are released",
			Doc:      "Release all the row locks the lock step took on the database.",
			Examples: []string{"Then the row locks are released", "Then the row locks on parcels-db are released"},
			Run: func(sc *core.Scenario, a core.Args) error {
				svc, err := service(sc, a, 0)
				if err != nil {
					return err
				}
				return svc.releaseLocks()
			},
		},
		core.StepDef{
			ID: "sql.select", Keyword: "Then", Arg: core.ArgTable,
			Expr: "a[[ {ordinal}]] selection of rows is retrieved from the {word} table[[ on {dbService}]] where:",
			Also: []string{
				"a[[ {ordinal}]] selection of rows is retrieved from {word}[[ on {dbService}]] where:",
				"a[[ {ordinal}]] selection of rows is retrieved from {word} table[[ on {dbService}]] where:",
			},
			Doc:   "Select the rows that match (`SELECT * ... WHERE`) and keep them as the next selection, for the steps that check it. " + numbered,
			Table: whereTable("the selected rows hold"),
			Examples: []string{
				"Then a selection of rows is retrieved from the parcels.pickups table where:\n" +
					"  | reference | PX-WEB-5302 |\n" +
					"  | day       | Friday      |",
				"Then a 2nd selection of rows is retrieved from the parcels.manifest_lines table on parcels-db where:\n" +
					"  | manifest_id | M-KESTREL-0412 |\n" +
					"  | error       | null           |",
			},
			Run: selectStep,
		},
		core.StepDef{
			ID: "sql.select.poll", Keyword: "Then", Arg: core.ArgTable,
			Expr: "within {duration} a[[ {ordinal}]] selection of at least {int} row(s) is retrieved from the {word} table[[ on {dbService}]] where:",
			Also: []string{
				"within {duration} a[[ {ordinal}]] selection of at least {int} row(s) is retrieved from {word}[[ on {dbService}]] where:",
				"within {duration} a[[ {ordinal}]] selection of at least {int} row(s) is retrieved from {word} table[[ on {dbService}]] where:",
			},
			Doc: "Select the rows that match, again every 500ms, until at least that many come back, and keep them as the next selection.\n\n" +
				"- The step fails when the time is up with fewer rows.\n" +
				"- " + numbered,
			Table: whereTable("the selected rows hold"),
			Examples: []string{"Then within 10s a selection of at least 2 rows is retrieved from the parcels.manifest_lines table where:\n" +
				"  | manifest_id | M-KESTREL-0412 |\n" +
				"  | status      | IMPORTED       |"},
			Run: pollStep,
		},
		core.StepDef{
			ID: "sql.select.jsonb", Keyword: "Then", Arg: core.ArgTable,
			Expr: "a[[ {ordinal}]] selection of rows is retrieved from the {word} table[[ on {dbService}]] where the {word} jsonb column contains:",
			Doc: "Select the rows whose JSONB column contains the properties (`@>`), and keep them as the next selection.\n\n" +
				"- The database must be PostgreSQL.\n" +
				"- " + numbered,
			Table: jsonbTable,
			Examples: []string{"Then a selection of rows is retrieved from the parcels.parcels table where the details jsonb column contains:\n" +
				"  | manifestId | M-KESTREL-0412 |\n" +
				"  | source     | manifest       |"},
			Run: jsonbStep,
		},
		core.StepDef{
			ID: "sql.select.jsonb.poll", Keyword: "Then", Arg: core.ArgTable, Since: "0.6.9",
			Expr: "within {duration} a[[ {ordinal}]] selection of at least {int} row(s) is retrieved from the {word} table[[ on {dbService}]] where the {word} jsonb column contains:",
			Doc: "Select the rows whose JSONB column contains the properties (`@>`), again every 500ms, until at least that many come back, " +
				"and keep them as the next selection: for rows a service writes in the background.\n\n" +
				"- The step fails when the time is up with fewer rows.\n" +
				"- The database must be PostgreSQL.\n" +
				"- " + numbered,
			Table: jsonbTable,
			Examples: []string{"Then within 20s a selection of at least 2 rows is retrieved from the parcels.parcels table where the details jsonb column contains:\n" +
				"  | manifestId | M-HERON-0601 |\n" +
				"  | source     | manifest     |"},
			Run: jsonbPollStep,
		},
		core.StepDef{
			ID: "sql.rows.none", Keyword: "Then", Arg: core.ArgTable, Since: "0.6.9", Absence: true,
			Expr: "within {duration} the {word} table[[ on {dbService}]] has no rows where:",
			Doc: "Check that no row of the table matches, again every 500ms until none does: for rows a service deletes, " +
				"or changes so that they no longer match, in the background.\n\n" +
				"- The step fails when rows still match when the time is up.\n" +
				"- It also passes when no row ever matched, as when the service never wrote them: check what the service did too, " +
				"like the rows it wrote instead.",
			Table: whereTable("the rows that must be gone hold"),
			Examples: []string{"Then within 20s the parcels.manifest_lines table has no rows where:\n" +
				"  | manifest_id | M-MAPLE-0019 |\n" +
				"  | status      | PENDING      |"},
			Run: noRowsStep,
		},
		core.StepDef{
			ID: "sql.json.are", Keyword: "Then", Arg: core.ArgTable,
			Expr: "the {ordinal} row {word} property for the[[ {ordinal}]] selection[[ on {dbService}]] json properties are:",
			Doc: "Check the JSON a column holds in one row of a selection. " +
				"`the 1st row details property` is the `details` column of the selection's first row.",
			Table: &core.TableDoc{
				Columns:   []string{"JSONPath", "value"},
				Note:      "Each row names a JSONPath, like `source` or `$.recipient.city`, and the value there.",
				Values:    core.JSONValues,
				Undefined: true,
			},
			Examples: []string{"Then the 1st row details property for the selection json properties are:\n" +
				"  | source         | portal    |\n" +
				"  | signature      | true      |\n" +
				"  | customsInvoice | undefined |"},
			Run: func(sc *core.Scenario, a core.Args) error { return jsonProperties(sc, a, false) },
		},
		core.StepDef{
			ID: "sql.json.match", Keyword: "Then", Arg: core.ArgTable,
			Expr: "the {ordinal} row {word} property for the[[ {ordinal}]] selection[[ on {dbService}]] json properties match:",
			Doc: "Check the JSON a column holds in one row of a selection, like the `json properties are` step, " +
				"with regular expressions (Java syntax) that must match the whole value, as text.",
			Table: &core.TableDoc{
				Columns: []string{"JSONPath", "pattern"},
				Note:    "Each row names a JSONPath, like `zone` or `$.recipient.postcode`, and a regular expression its value must match.",
			},
			Examples: []string{"Then the 1st row recipient property for the 2nd selection json properties match:\n" +
				"  | postcode | \\d{5}    |\n" +
				"  | country  | [A-Z]{2} |"},
			Run: func(sc *core.Scenario, a core.Args) error { return jsonProperties(sc, a, true) },
		},
		core.StepDef{
			ID: "sql.column.is", Keyword: "Then", TypedArgs: []int{4}, Since: "0.3.1",
			Expr: "the {ordinal} row {word} column of the[[ {ordinal}]] selection[[ on {dbService}]] is {string}",
			Doc: "Check the value of one column in one row of a selection, of the column's type: `'850'` is an integer, `'12.5'` a decimal, `'true'` a boolean, `'null'` null, " +
				"and `'REGISTERED'` or `'\"10115\"'` a string.\n\n" +
				"- A value of another type fails, and says what to write.\n" +
				"- A date or a time compares as a moment: `'2026-09-24'`, `'2026-09-24 07:40:00'` or `'2026-09-24T07:40:00+02:00'`.\n" +
				"- The blanks a `CHAR` column pads its value with are no part of it.\n" +
				"- " + numbered,
			Examples: []string{
				"Then the 1st row status column of the selection is 'REGISTERED'",
				"Then the 2nd row weight_grams column of the 2nd selection on parcels-db is '850'",
			},
			Run: columnIs,
		},
		rowCount("sql.rows.eq", "has {int} row(s)", "exactly", func(got, want int) bool { return got == want }),
		rowCount("sql.rows.gt", "has more than {int} row(s)", "more than", func(got, want int) bool { return got > want }),
		rowCount("sql.rows.lt", "has fewer than {int} row(s)", "fewer than", func(got, want int) bool { return got < want }),
	)
	out = append(out, triggerSteps()...)
	return out
}

func rowCount(id, tail, words string, ok func(got, want int) bool) core.StepDef {
	return core.StepDef{
		ID: id, Keyword: "Then",
		Expr:     "the[[ {ordinal}]] selection[[ on {dbService}]] " + tail,
		Also:     []string{"the[[ {ordinal}]] selection " + tail + " on {dbService}"},
		Doc:      fmt.Sprintf("Check that a selection has %s the given number of rows. `the selection` means the first selection of the scenario.", words),
		Examples: []string{"Then the selection " + strings.ReplaceAll(tail, "{int} row(s)", "2 rows"), "Then the 2nd selection on parcels-db " + strings.ReplaceAll(tail, "{int} row(s)", "1 row")},
		Run: func(sc *core.Scenario, a core.Args) error {
			svc, err := service(sc, a, 1)
			if err != nil {
				return err
			}
			sel, err := svc.selection(a.IntOr(0, 1) - 1)
			if err != nil {
				return err
			}
			want := a.Int(2)
			if !ok(len(sel.Rows), want) {
				return core.Fail(fmt.Sprintf("expected the selection from %s to have %s %d row(s)%s", sel.Table, words, want, sel.hints()), want, len(sel.Rows))
			}
			return nil
		},
	}
}

func columnIs(sc *core.Scenario, a core.Args) error {
	svc, err := service(sc, a, 3)
	if err != nil {
		return err
	}
	sel, err := svc.selection(a.IntOr(2, 1) - 1)
	if err != nil {
		return err
	}
	want, err := core.ParseValue(a.String(4), false, false)
	if err != nil {
		return err
	}
	column := a.String(1)
	got, err := sel.Value(a.Int(0)-1, column)
	if err != nil {
		return err
	}
	same, hint, actual := svc.cellIs(sc.Context(), sel, column, got, want)
	if same {
		return nil
	}
	if hint != "" {
		hint = " (" + hint + ")"
	}
	return core.Fail(fmt.Sprintf("the %s column of row %d of the selection from %s differs%s", column, a.Int(0), sel.Table, hint), want.Text(), actual)
}

func addService(sc *core.Scenario, a core.Args) error {
	pairs, err := a.Table.Pairs()
	if err != nil {
		return err
	}
	props := map[string]string{}
	for _, p := range pairs {
		// An empty password is one: H2's `sa` has it until someone sets another.
		if !p.Null || p.Key == "password" {
			props[p.Key] = p.Value
		}
	}
	get := func(k string) (string, error) {
		v, ok := props[k]
		if !ok {
			return "", fmt.Errorf("Property %q is required", k) //nolint:staticcheck // user-facing message
		}
		return v, nil
	}
	url, err := get("url")
	if err != nil {
		return err
	}
	user, err := get("user")
	if err != nil {
		return err
	}
	password, err := get("password")
	if err != nil {
		return err
	}
	svc, err := Connect(sc, a.String(0), url, user, password, props["schema"])
	if err != nil {
		return fmt.Errorf("Could not connect to database: %w", err) //nolint:staticcheck // user-facing message
	}
	if err := Context(sc).AddService(svc); err != nil {
		return err
	}
	sc.Exchanged(core.Exchange{Peer: svc.Name, Kind: "database"})
	return nil
}

func seedStep(sc *core.Scenario, a core.Args) error {
	svc, err := service(sc, a, 1)
	if err != nil {
		return err
	}
	path, err := sc.ResolvePath(a.String(0))
	if err != nil {
		return fmt.Errorf("Could not perform seed: %w", err) //nolint:staticcheck // user-facing message
	}
	ds, err := LoadDataset(path)
	if err != nil {
		return fmt.Errorf("Could not perform seed: %w", err) //nolint:staticcheck // user-facing message
	}
	now, err := svc.databaseNow(sc.Context())
	if err != nil {
		return fmt.Errorf("Could not perform seed: could not read the database's clock: %w", err) //nolint:staticcheck // user-facing message
	}
	if err := svc.insert(sc.Context(), ds, now); err != nil {
		return fmt.Errorf("Could not perform seed: %w", err) //nolint:staticcheck // user-facing message
	}
	svc.seeded(sc, ds)
	return nil
}

func selectStep(sc *core.Scenario, a core.Args) error {
	svc, err := service(sc, a, 2)
	if err != nil {
		return err
	}
	f, err := tableAndWhere(sc.Context(), svc, a.String(1), a.Table)
	if err != nil {
		return err
	}
	sel, err := svc.queryTyped(sc.Context(), f.table, "SELECT "+f.columns+" FROM "+f.table+" WHERE "+f.where, f.types)
	if err != nil {
		return fmt.Errorf("Could not perform selection: %w", typeMismatch(err)) //nolint:staticcheck // user-facing message
	}
	keepStored(sel, f.untyped)
	svc.addSelection(sel)
	svc.selected(sc, sel, asked(a.Table))
	return nil
}

func pollStep(sc *core.Scenario, a core.Args) error {
	svc, err := service(sc, a, 4)
	if err != nil {
		return err
	}
	d := a.Value(0).(time.Duration)
	minRows := a.Int(2)
	deadline := time.Now().Add(d)
	var last *Selection
	var lastErr error
	for {
		// Each time: the table may be one the service has yet to create. A
		// value of the wrong type fails here, at once, as no wait can mend it.
		var lookup *columnTypesError
		f, err := tableAndWhere(sc.Context(), svc, a.String(3), a.Table)
		switch {
		case errors.As(err, &lookup):
			lastErr = err // a connection may come back, and a wait can mend that
		case err != nil:
			return err
		default:
			sel, err := svc.queryTyped(sc.Context(), f.table, "SELECT "+f.columns+" FROM "+f.table+" WHERE "+f.where, f.types)
			if err != nil {
				lastErr = err
				break
			}
			keepStored(sel, f.untyped)
			last = sel
		}
		if last != nil && len(last.Rows) >= minRows {
			break
		}
		if time.Now().Add(500 * time.Millisecond).After(deadline) {
			break
		}
		select {
		case <-sc.Context().Done():
			return sc.Context().Err()
		case <-time.After(500 * time.Millisecond):
		}
	}
	if last == nil {
		return fmt.Errorf("Could not perform polling selection; no result was obtained within %s: %w", d, typeMismatch(lastErr)) //nolint:staticcheck // user-facing message
	}
	svc.addSelection(last)
	svc.selected(sc, last, asked(a.Table))
	if len(last.Rows) < minRows {
		return core.Fail(fmt.Sprintf("expected at least %d row(s) from %s within %s%s", minRows, last.Table, d, last.hints()), minRows, len(last.Rows))
	}
	return nil
}

// jsonbTable is the table of the steps that select rows by what a JSONB column contains.
var jsonbTable = &core.TableDoc{
	Columns: []string{"property", "value"},
	Note:    "Each row names a property, dotted (`recipient.city`) for one inside an object, and the JSON value it holds.",
	Values:  core.JSONValues,
}

func jsonbStep(sc *core.Scenario, a core.Args) error {
	svc, err := service(sc, a, 2)
	if err != nil {
		return err
	}
	c, err := containing(svc, a.String(1), a.String(3), a.Table)
	if err != nil {
		return err
	}
	sel, err := c.query(sc.Context(), svc)
	if err != nil {
		return fmt.Errorf("Could not perform JSONB containment selection: %w", err) //nolint:staticcheck // user-facing message
	}
	svc.addSelection(sel)
	svc.selected(sc, sel, c.asked(a.Table))
	return nil
}

func jsonbPollStep(sc *core.Scenario, a core.Args) error {
	svc, err := service(sc, a, 4)
	if err != nil {
		return err
	}
	c, err := containing(svc, a.String(3), a.String(5), a.Table)
	if err != nil {
		return err
	}
	d := a.Value(0).(time.Duration)
	minRows := a.Int(2)
	var last *Selection
	err = poll(sc, d, func() (bool, error) {
		sel, err := c.query(sc.Context(), svc)
		if err != nil {
			return false, err
		}
		last = sel
		return len(sel.Rows) >= minRows, nil
	})
	if last == nil {
		return fmt.Errorf("Could not perform JSONB containment selection; no result was obtained within %s: %w", d, err) //nolint:staticcheck // user-facing message
	}
	svc.addSelection(last)
	svc.selected(sc, last, c.asked(a.Table))
	if len(last.Rows) < minRows {
		return core.Fail(fmt.Sprintf("expected at least %d row(s) from %s whose %s contains the properties within %s%s", minRows, last.Table, c.column, d, last.hints()), minRows, len(last.Rows))
	}
	return nil
}

// containment is a selection of the rows whose JSONB column contains properties.
type containment struct {
	table, column, q string
	pairs            []core.Pair
}

func containing(svc *Service, table, column string, t *core.Table) (containment, error) {
	if !svc.Target.Dialect.Postgres {
		return containment{}, fmt.Errorf("JSONB containment requires PostgreSQL (db service %s is %s)", svc.Name, svc.Target.Dialect.Name)
	}
	tbl, err := Ident(table)
	if err != nil {
		return containment{}, err
	}
	col, err := Ident(column)
	if err != nil {
		return containment{}, err
	}
	pairs, err := t.Pairs()
	if err != nil {
		return containment{}, err
	}
	doc, err := containmentJSON(pairs)
	if err != nil {
		return containment{}, err
	}
	q := "SELECT * FROM " + tbl + " WHERE " + col + " @> " + svc.Target.Dialect.Literal(doc) + "::jsonb"
	return containment{table: tbl, column: col, q: q, pairs: pairs}, nil
}

func (c containment) query(ctx context.Context, svc *Service) (*Selection, error) {
	sel, err := svc.query(ctx, c.table, c.q)
	if err != nil {
		return nil, err
	}
	keepContaining(sel, c.column, c.pairs)
	return sel, nil
}

func noRowsStep(sc *core.Scenario, a core.Args) error {
	svc, err := service(sc, a, 2)
	if err != nil {
		return err
	}
	d := a.Value(0).(time.Duration)
	var last *Selection
	err = poll(sc, d, func() (bool, error) {
		// Each time, as the selection that waits does: the table may be one the service has
		// yet to create, and a lost connection may come back. A value of the wrong type
		// fails at once, as no wait can mend it.
		f, err := tableAndWhere(sc.Context(), svc, a.String(1), a.Table)
		var lookup *columnTypesError
		switch {
		case errors.As(err, &lookup):
			return false, err
		case err != nil:
			return false, stop{err}
		}
		sel, err := svc.queryTyped(sc.Context(), f.table, "SELECT "+f.columns+" FROM "+f.table+" WHERE "+f.where, f.types)
		if err != nil {
			return false, err
		}
		keepStored(sel, f.untyped)
		last = sel
		return len(sel.Rows) == 0, nil
	})
	var st stop
	switch {
	case errors.As(err, &st):
		return st.error
	case last == nil:
		return fmt.Errorf("Could not check the rows of %s; no result was obtained within %s: %w", a.String(1), d, typeMismatch(err)) //nolint:staticcheck // user-facing message
	}
	svc.selected(sc, last, asked(a.Table))
	if n := len(last.Rows); n > 0 {
		return core.Fail(fmt.Sprintf("expected no rows of %s to match within %s, but %d still %s%s", last.Table, d, n, pluralVerb(n, "does", "do"), last.hints()), 0, n)
	}
	return nil
}

// poll calls check every 500ms until it reports done or d has passed. An error
// from check ends the wait only when it is a stop, which poll returns as it is;
// otherwise the last one is returned when the time is up.
func poll(sc *core.Scenario, d time.Duration, check func() (bool, error)) error {
	deadline := time.Now().Add(d)
	for {
		done, err := check()
		if done {
			return nil
		}
		var st stop
		if errors.As(err, &st) {
			return err
		}
		if time.Now().Add(500 * time.Millisecond).After(deadline) {
			return err
		}
		select {
		case <-sc.Context().Done():
			return sc.Context().Err()
		case <-time.After(500 * time.Millisecond):
		}
	}
}

// stop is an error no wait can mend, which ends a poll at once.
type stop struct{ error }

func pluralVerb(n int, one, many string) string {
	if n == 1 {
		return one
	}
	return many
}

// containmentJSON builds {"a":{"b":"v","n":3}} from dotted keys; each leaf is
// the value as the table writes it (core.ParseValue): `v` and `"3"` strings,
// `3` a number, `true` a boolean, `null` null, `{...}` and `[...]` JSON.
func containmentJSON(pairs []core.Pair) (string, error) {
	root := orderedObject{}
	for _, p := range pairs {
		keys := strings.Split(p.Key, ".")
		cur := &root
		for _, k := range keys[:len(keys)-1] {
			next, ok := cur.get(k).(*orderedObject)
			if !ok {
				next = &orderedObject{}
				cur.set(k, next)
			}
			cur = next
		}
		v, err := core.ParseValue(p.Value, p.Null, false)
		if err != nil {
			return "", fmt.Errorf("%s: %w", p.Key, err)
		}
		cur.set(keys[len(keys)-1], json.RawMessage(v.JSON()))
	}
	b, err := json.Marshal(&root)
	return string(b), err
}

type orderedObject struct {
	keys []string
	vals map[string]any
}

func (o *orderedObject) get(k string) any { return o.vals[k] }

func (o *orderedObject) set(k string, v any) {
	if o.vals == nil {
		o.vals = map[string]any{}
	}
	if _, ok := o.vals[k]; !ok {
		o.keys = append(o.keys, k)
	}
	o.vals[k] = v
}

func (o *orderedObject) MarshalJSON() ([]byte, error) {
	var b strings.Builder
	b.WriteByte('{')
	for i, k := range o.keys {
		if i > 0 {
			b.WriteByte(',')
		}
		kb, _ := json.Marshal(k)
		b.Write(kb)
		b.WriteByte(':')
		vb, err := json.Marshal(o.vals[k])
		if err != nil {
			return nil, err
		}
		b.Write(vb)
	}
	b.WriteByte('}')
	return []byte(b.String()), nil
}

// tableAndWhere validates the table name, builds the WHERE clause and holds each
// of its values to its column's type (holdToColumns); it returns the conditions
// on columns with no declared type, which keepStored applies to what comes back.
func tableAndWhere(ctx context.Context, svc *Service, table string, t *core.Table) (filter, error) {
	tbl, err := Ident(table)
	if err != nil {
		return filter{}, err
	}
	types, err := svc.columnTypes(ctx, tbl)
	if err != nil {
		return filter{}, err
	}
	where, err := whereClauseOf(t, "", svc.comparisons(types))
	if err != nil {
		return filter{}, err
	}
	untyped, err := svc.holdToColumns(types, tbl, t)
	if err != nil {
		return filter{}, err
	}
	return filter{table: tbl, where: where, untyped: untyped, types: types, columns: svc.selectList(tbl, types)}, nil
}

// selectList is what a selection of the table asks the database for: all of its
// columns, which is `*` unless a database needs one of them asked for another way.
func (svc *Service) selectList(tbl string, types map[string]string) string {
	if svc.Target.Dialect.Oracle {
		return svc.oracleSelectList(tbl, types)
	}
	return "*"
}

// filter is what a step's table of conditions asks of a table.
type filter struct {
	table, where string
	// untyped are its conditions on columns with no declared type (keepStored).
	untyped []untypedCondition
	// types are the table's column types, for the query that follows.
	types map[string]string
	// columns is what that query selects: all of the table's (selectList).
	columns string
}

// whereClauseOf turns key/value rows into conditions joined with AND. A value means what
// it says (core.ParseValue, ADR 0014) and is a SQL value of its type (Dialect.Value):
// `col = 'PX-1'` for a string, `col = 42` for a number; `null` is `col IS NULL`. compare
// writes each condition, as its column's type asks (Service.comparisons). What keeps the
// database from converting either side is holdToColumns, which runs before the query.
func whereClauseOf(t *core.Table, prefix string, compare func(left, column string, v core.Value) string) (string, error) {
	pairs, err := t.Pairs()
	if err != nil {
		return "", err
	}
	if len(pairs) == 0 {
		return "", fmt.Errorf("No conditions provided") //nolint:staticcheck // user-facing message
	}
	parts := make([]string, 0, len(pairs))
	for _, p := range pairs {
		col, err := Ident(p.Key)
		if err != nil {
			return "", err
		}
		v, err := core.ParseValue(p.Value, p.Null, false)
		if err != nil {
			return "", fmt.Errorf("%s: %w", p.Key, err)
		}
		if v.IsNull() {
			parts = append(parts, prefix+col+" IS NULL")
		} else {
			parts = append(parts, compare(prefix+col, col, v))
		}
	}
	return strings.Join(parts, " AND "), nil
}

// typeMismatch completes the error of a query that compares a column with a
// value of another type which holdToColumns did not see, like the JSON a step
// gives a database as it is: PostgreSQL (no such operator) and SQL Server (a
// failed conversion) refuse it. holdToColumns has already said what to write
// for any other value.
func typeMismatch(err error) error {
	var pg interface{ SQLState() string }
	var ms interface{ SQLErrorNumber() int32 }
	if errors.As(err, &pg) && pg.SQLState() == "42883" || errors.As(err, &ms) && ms.SQLErrorNumber() == 245 || h2Code(err) == h2DataConversion || db2Conversions[db2Code(err)] {
		return fmt.Errorf("%w; a value must be of its column's type: a text column's number is in double quotes (\"10115\"), "+
			"a decimal column's is written 12.0, and an integer column's 12", err)
	}
	return err
}
