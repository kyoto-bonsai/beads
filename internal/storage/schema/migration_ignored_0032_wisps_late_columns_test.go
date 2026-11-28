package schema

import (
	"strings"
	"testing"
)

const ignoredMigration0032Up = "0032_add_wisps_late_columns.up.sql"

// TestLatestIgnoredVersionIs0032 pins the ignored slot the
// wisps late-column cure claims (gastownhall/beads#8392), directly above the
// pre-upgrade events restore's (ignored 0031).
func TestLatestIgnoredVersionIs0032(t *testing.T) {
	const wantIgnored = 32
	if got := LatestIgnoredVersion(); got != wantIgnored {
		t.Fatalf("LatestIgnoredVersion() = %d, want %d (wisps late columns on drifted clones)", got, wantIgnored)
	}
}

// TestIgnored0032GuardsEachColumn is a DB-independent
// check of the frozen text: each column is added only when wisps exists and
// lacks it, with the definitions ignored/0001 and the #6080 repair use, and
// the file never touches issues, a replicated table the ignored series does
// not own. The behavior on a drifted, a whole and an absent wisps table is
// pinned against real Dolt in internal/storage/dolt.
func TestIgnored0032GuardsEachColumn(t *testing.T) {
	upSQL, err := IgnoredMigrationSQL(ignoredMigration0032Up)
	if err != nil {
		t.Fatalf("IgnoredMigrationSQL(%s) error = %v", ignoredMigration0032Up, err)
	}
	for _, col := range []struct{ name, ddl string }{
		{"no_history", "'ALTER TABLE wisps ADD COLUMN no_history TINYINT(1) DEFAULT 0'"},
		{"started_at", "'ALTER TABLE wisps ADD COLUMN started_at DATETIME'"},
	} {
		if !strings.Contains(upSQL, col.ddl) {
			t.Errorf("ignored/0032 missing %s\nfull SQL:\n%s", col.ddl, upSQL)
		}
		if guard := "AND COLUMN_NAME = '" + col.name + "') = 0"; !strings.Contains(upSQL, guard) {
			t.Errorf("ignored/0032 adds %s without the column-absent guard %q", col.name, guard)
		}
	}
	if got := strings.Count(upSQL, "WHERE TABLE_SCHEMA = DATABASE() AND TABLE_NAME = 'wisps') > 0"); got != 2 {
		t.Errorf("ignored/0032 has %d wisps-exists guards, want one per column (2)", got)
	}
	if got := strings.Count(upSQL, "PREPARE stmt FROM @sql"); got != 2 {
		t.Errorf("ignored/0032 has %d guarded steps, want 2", got)
	}
	for _, line := range strings.Split(upSQL, "\n") {
		if strings.HasPrefix(strings.TrimSpace(line), "--") {
			continue
		}
		if strings.Contains(strings.ToLower(line), "issues") {
			t.Errorf("ignored/0032 must not touch issues: %q", line)
		}
	}
}
