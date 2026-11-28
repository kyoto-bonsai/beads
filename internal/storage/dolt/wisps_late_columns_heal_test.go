package dolt

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"testing"

	"github.com/steveyegge/beads/internal/storage/schema"
	"github.com/steveyegge/beads/internal/types"
)

// wispsLateColumnsIgnoredVersion is the ignored migration that adds
// wisps.no_history and wisps.started_at on a drifted clone (#8392).
const wispsLateColumnsIgnoredVersion = 32

// TestDoltNew_WispsLateColumnsSelfHealAtLatestCursor_RealDolt is the
// regression test for gastownhall/beads#8392. The #6080 repair from #8389
// (ensureWispsLateColumns) adds wisps.no_history and wisps.started_at only
// while migration 0053 is pending. wisps is clone-local, so a follower clone
// can pull a main cursor that another clone already advanced past 0053 while
// its own wisps table still lacks those columns. Nothing pending then reaches
// the repair, and every wisp write or read that names either column fails
// with Error 1054. The test builds the state such a clone is in when a binary
// carrying ignored 0032 first opens it: main cursor at latest, ignored cursor
// at 31, both columns dropped from wisps. It then asserts that the reopen
// runs ignored 0032, which restores them, and that a wisp round trip over
// both columns works.
func TestDoltNew_WispsLateColumnsSelfHealAtLatestCursor_RealDolt(t *testing.T) {
	skipIfNoDolt(t)

	ctx, cancel := testContext(t)
	defer cancel()

	tmpDir := t.TempDir()
	dbName := uniqueTestDBName(t)

	cfg := &Config{
		Path:            tmpDir,
		Database:        dbName,
		CreateIfMissing: true,
		MaxOpenConns:    1,
	}

	store, err := New(ctx, cfg)
	if err != nil {
		t.Fatalf("New (create): %v", err)
	}
	defer func() {
		dropCtx, dropCancel := context.WithTimeout(context.Background(), testTimeout)
		defer dropCancel()
		_, _ = store.db.ExecContext(dropCtx, fmt.Sprintf("DROP DATABASE IF EXISTS `%s`", dbName))
		store.Close()
	}()
	if err := store.SetConfig(ctx, "issue_prefix", "w8392"); err != nil {
		t.Fatalf("SetConfig issue_prefix: %v", err)
	}

	count := func(stage, query string) int {
		t.Helper()
		// wisps is dolt-ignored: close any read view predating the ALTER.
		_, _ = store.db.ExecContext(ctx, "COMMIT")
		var n int
		if err := store.db.QueryRowContext(ctx, query).Scan(&n); err != nil {
			t.Fatalf("%s: %v", stage, err)
		}
		return n
	}
	lateColumns := func(stage string) int {
		return count(stage, `SELECT COUNT(*) FROM INFORMATION_SCHEMA.COLUMNS
			WHERE TABLE_SCHEMA = DATABASE() AND TABLE_NAME = 'wisps'
			AND COLUMN_NAME IN ('no_history', 'started_at')`)
	}
	cursor := func(stage, table string) int {
		return count(stage, "SELECT COALESCE(MAX(version), 0) FROM "+table)
	}

	if got := lateColumns("fresh workspace"); got != 2 {
		t.Fatalf("fresh workspace: wisps has %d of no_history/started_at, want 2", got)
	}
	mainBefore := cursor("main cursor", "schema_migrations")
	ignoredBefore := cursor("ignored cursor", "ignored_schema_migrations")

	if ignoredBefore != wispsLateColumnsIgnoredVersion {
		t.Fatalf("fresh workspace ignored cursor = %d, want %d: renumber wispsLateColumnsIgnoredVersion with its migration", ignoredBefore, wispsLateColumnsIgnoredVersion)
	}

	// The #8392 shape: a wisps table without either late column while the
	// main cursor sits at latest, so migration 0053 and its repair are not
	// pending. The ignored cursor sits below 0032, as on every clone an older
	// binary last opened.
	for _, stmt := range []string{
		"ALTER TABLE wisps DROP COLUMN started_at",
		"ALTER TABLE wisps DROP COLUMN no_history",
		fmt.Sprintf("DELETE FROM ignored_schema_migrations WHERE version >= %d", wispsLateColumnsIgnoredVersion),
	} {
		if _, err := store.db.ExecContext(ctx, stmt); err != nil {
			t.Fatalf("%s: %v", stmt, err)
		}
	}
	if got := lateColumns("after break"); got != 0 {
		t.Fatalf("test setup left %d late wisps columns, want 0", got)
	}
	store.Close()

	store, err = New(ctx, cfg)
	if err != nil {
		t.Fatalf("New (reopen): %v", err)
	}
	if got := lateColumns("after reopen"); got != 2 {
		t.Fatalf("after reopen wisps has %d of no_history/started_at, want 2: a clone past migration 0053 without them stays broken (#8392)", got)
	}
	if got := cursor("main cursor after reopen", "schema_migrations"); got != mainBefore {
		t.Errorf("main cursor after reopen = %d, want unchanged %d", got, mainBefore)
	}
	if got := cursor("ignored cursor after reopen", "ignored_schema_migrations"); got != ignoredBefore {
		t.Errorf("ignored cursor after reopen = %d, want %d (ignored 0032 recorded again)", got, ignoredBefore)
	}

	// A wisp round trip over both columns: create writes no_history, the
	// in_progress update stamps started_at, and the read selects both.
	wisp := &types.Issue{ID: "w8392-wisp", Title: "wisp 8392", Status: types.StatusOpen, Priority: 2, IssueType: types.TypeTask, Ephemeral: true}
	if err := store.CreateIssue(ctx, wisp, "tester"); err != nil {
		t.Fatalf("CreateIssue (wisp) after heal: %v", err)
	}
	if err := store.UpdateIssue(ctx, wisp.ID, map[string]interface{}{"status": string(types.StatusInProgress)}, "tester"); err != nil {
		t.Fatalf("UpdateIssue (wisp in_progress) after heal: %v", err)
	}
	got, err := store.GetIssue(ctx, wisp.ID)
	if err != nil {
		t.Fatalf("GetIssue (wisp) after heal: %v", err)
	}
	if got.StartedAt == nil {
		t.Errorf("wisp %s started_at = nil after the in_progress update, want a stamp", wisp.ID)
	}

	// Idempotence: another open with both columns present must not error or
	// change them.
	store.Close()
	store, err = New(ctx, cfg)
	if err != nil {
		t.Fatalf("New (third open, idempotence): %v", err)
	}
	if got := lateColumns("after third open"); got != 2 {
		t.Fatalf("after third open wisps has %d of no_history/started_at, want 2", got)
	}
}

// wispsLateColumnShape reads the two late columns' definitions from SHOW
// COLUMNS (field, type, null, default), in column order.
func wispsLateColumnShape(ctx context.Context, t *testing.T, db *sql.DB) []string {
	t.Helper()
	// wisps is dolt-ignored: close any read view predating the ALTER.
	_, _ = db.ExecContext(ctx, "COMMIT")
	rows, err := db.QueryContext(ctx, "SHOW COLUMNS FROM wisps")
	if err != nil {
		t.Fatalf("SHOW COLUMNS FROM wisps: %v", err)
	}
	defer func() { _ = rows.Close() }()
	var shape []string
	for rows.Next() {
		var field, typ, null, key, extra string
		var def sql.NullString
		if err := rows.Scan(&field, &typ, &null, &key, &def, &extra); err != nil {
			t.Fatalf("scan SHOW COLUMNS FROM wisps: %v", err)
		}
		if field == "no_history" || field == "started_at" {
			shape = append(shape, fmt.Sprintf("%s %s null=%s default=%v/%s", field, typ, null, def.Valid, def.String))
		}
	}
	if err := rows.Err(); err != nil {
		t.Fatalf("SHOW COLUMNS FROM wisps: %v", err)
	}
	return shape
}

// TestIgnored0032KeepsWholeWisps pins the guard
// on a clone whose wisps already has both columns: running ignored 0032
// changes neither definition and records the cursor.
func TestIgnored0032KeepsWholeWisps(t *testing.T) {
	skipIfNoDolt(t)

	ctx, cancel := testContext(t)
	defer cancel()

	dbName := uniqueTestDBName(t)
	cfg := &Config{Path: t.TempDir(), Database: dbName, CreateIfMissing: true, MaxOpenConns: 1}
	store, err := New(ctx, cfg)
	if err != nil {
		t.Fatalf("New (create): %v", err)
	}
	defer func() {
		dropCtx, dropCancel := context.WithTimeout(context.Background(), testTimeout)
		defer dropCancel()
		_, _ = store.db.ExecContext(dropCtx, fmt.Sprintf("DROP DATABASE IF EXISTS `%s`", dbName))
		store.Close()
	}()

	before := wispsLateColumnShape(ctx, t, store.db)
	if len(before) != 2 {
		t.Fatalf("fresh workspace wisps late columns = %v, want both", before)
	}
	if _, err := store.db.ExecContext(ctx, "DELETE FROM ignored_schema_migrations WHERE version >= ?", wispsLateColumnsIgnoredVersion); err != nil {
		t.Fatalf("mark ignored 0032 pending: %v", err)
	}
	if _, err := schema.MigrateUp(ctx, store.db); err != nil {
		t.Fatalf("MigrateUp with ignored 0032 pending: %v", err)
	}
	if after := wispsLateColumnShape(ctx, t, store.db); strings.Join(after, "; ") != strings.Join(before, "; ") {
		t.Errorf("ignored 0032 changed a whole wisps table:\nbefore %v\nafter  %v", before, after)
	}
	var cursor int
	if err := store.db.QueryRowContext(ctx, "SELECT COALESCE(MAX(version), 0) FROM ignored_schema_migrations").Scan(&cursor); err != nil {
		t.Fatalf("read ignored cursor: %v", err)
	}
	if cursor != wispsLateColumnsIgnoredVersion {
		t.Errorf("ignored cursor after MigrateUp = %d, want %d", cursor, wispsLateColumnsIgnoredVersion)
	}
}

// TestIgnored0032NoOpWithoutWisps runs the frozen file in a
// database with no wisps table, the state ignored 0001 later fills with the
// whole shape: every guarded step must succeed and create nothing.
func TestIgnored0032NoOpWithoutWisps(t *testing.T) {
	skipIfNoDolt(t)

	ctx, cancel := testContext(t)
	defer cancel()

	dbName := uniqueTestDBName(t)
	cfg := &Config{Path: t.TempDir(), Database: dbName, CreateIfMissing: true, MaxOpenConns: 1}
	store, err := New(ctx, cfg)
	if err != nil {
		t.Fatalf("New (create): %v", err)
	}
	bare := dbName + "_nowisps"
	defer func() {
		dropCtx, dropCancel := context.WithTimeout(context.Background(), testTimeout)
		defer dropCancel()
		_, _ = store.db.ExecContext(dropCtx, fmt.Sprintf("DROP DATABASE IF EXISTS `%s`", bare))
		_, _ = store.db.ExecContext(dropCtx, fmt.Sprintf("DROP DATABASE IF EXISTS `%s`", dbName))
		store.Close()
	}()

	upSQL, err := schema.IgnoredMigrationSQL("0032_add_wisps_late_columns.up.sql")
	if err != nil {
		t.Fatalf("IgnoredMigrationSQL(0032): %v", err)
	}
	conn, err := store.db.Conn(ctx)
	if err != nil {
		t.Fatalf("Conn: %v", err)
	}
	defer func() { _ = conn.Close() }()
	// The pooled connection goes back to the store's database before it is
	// returned, so later store queries never land in the bare one.
	defer func() { _, _ = conn.ExecContext(context.Background(), fmt.Sprintf("USE `%s`", dbName)) }()
	for _, stmt := range []string{
		fmt.Sprintf("CREATE DATABASE `%s`", bare),
		fmt.Sprintf("USE `%s`", bare),
	} {
		if _, err := conn.ExecContext(ctx, stmt); err != nil {
			t.Fatalf("%s: %v", stmt, err)
		}
	}
	var body []string
	for _, line := range strings.Split(upSQL, "\n") {
		if !strings.HasPrefix(strings.TrimSpace(line), "--") {
			body = append(body, line)
		}
	}
	for _, stmt := range strings.Split(strings.Join(body, "\n"), ";") {
		if stmt = strings.TrimSpace(stmt); stmt == "" {
			continue
		}
		if _, err := conn.ExecContext(ctx, stmt); err != nil {
			t.Fatalf("ignored 0032 statement failed without wisps: %v\n%s", err, stmt)
		}
	}
	var tables int
	if err := conn.QueryRowContext(ctx, `SELECT COUNT(*) FROM INFORMATION_SCHEMA.TABLES WHERE TABLE_SCHEMA = DATABASE()`).Scan(&tables); err != nil {
		t.Fatalf("count tables: %v", err)
	}
	if tables != 0 {
		t.Errorf("ignored 0032 left %d tables in a database without wisps, want 0", tables)
	}
}
