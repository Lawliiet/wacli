package store

import (
	"path/filepath"
	"strings"
	"testing"
)

// openAsLegacyFork opens path the way the 0.21-based fork build did: chat lists
// recorded as migration 30 and media auto downloads as 31.
func openAsLegacyFork(t *testing.T, path string) *DB {
	t.Helper()
	full := schemaMigrations
	defer func() { schemaMigrations = full }()
	schemaMigrations = append(append([]migration{}, full[:29]...),
		migration{version: 30, name: "chat lists", up: ensureChatListTables},
		migration{version: 31, name: "media auto downloads", up: ensureMediaAutoDownloadsTable},
	)
	return mustOpen(t, path)
}

func migrationNames(t *testing.T, db *DB) map[int]string {
	t.Helper()
	rows, err := db.sql.Query(`SELECT version, name FROM schema_migrations`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	got := map[int]string{}
	for rows.Next() {
		var v int
		var n string
		if err := rows.Scan(&v, &n); err != nil {
			t.Fatal(err)
		}
		got[v] = n
	}
	return got
}

func TestLegacyForkMarkersAreMovedAndUpstreamMigrationsRun(t *testing.T) {
	path := filepath.Join(t.TempDir(), "wacli.db")
	old := openAsLegacyFork(t, path)
	// The fork store predates the retrieval and change-journal migrations.
	for _, table := range []string{"retrieval_state", "change_state", "message_changes"} {
		if _, err := old.sql.Exec(`DROP TABLE IF EXISTS ` + table); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := old.sql.Exec(`DELETE FROM schema_migrations WHERE version IN (32, 33)`); err != nil {
		t.Fatal(err)
	}
	if err := old.UpsertChatList(ChatList{ID: "L1", Name: "Clients", UpdatedAtMS: 1000}); err != nil {
		t.Fatal(err)
	}
	if err := old.SetChatListMember("L1", "123@s.whatsapp.net", true, 1000); err != nil {
		t.Fatal(err)
	}
	if got := migrationNames(t, old); got[30] != "chat lists" || got[31] != "media auto downloads" {
		t.Fatalf("legacy markers missing: %v", got)
	}
	old.Close()

	db := mustOpen(t, path)
	defer db.Close()
	got := migrationNames(t, db)
	for version, name := range map[int]string{
		30: "retrieval identity, revision and sync state",
		31: "content-free message change journal",
		34: "chat lists",
		35: "media auto downloads",
	} {
		if got[version] != name {
			t.Fatalf("migration %d = %q, want %q (all: %v)", version, got[version], name, got)
		}
	}
	for _, table := range []string{"retrieval_state", "change_state", "message_changes", "chat_lists", "media_auto_downloads"} {
		if !db.hasTable(table) {
			t.Fatalf("table %s missing after reconciliation", table)
		}
	}
	if err := db.RecordSuccessfulSync(nowUTC()); err != nil {
		t.Fatalf("RecordSuccessfulSync: %v", err)
	}
	members, err := db.ChatListMembers("L1")
	if err != nil || len(members) != 1 {
		t.Fatalf("chat list data lost: %v %v", members, err)
	}

	// A second open changes nothing.
	db.Close()
	again := mustOpen(t, path)
	defer again.Close()
	if second := migrationNames(t, again); len(second) != len(got) {
		t.Fatalf("second open changed migrations: %v vs %v", second, got)
	}
}

func TestLegacyForkReconciliationRefusesToOverwriteOtherMigrations(t *testing.T) {
	path := filepath.Join(t.TempDir(), "wacli.db")
	old := openAsLegacyFork(t, path)
	if _, err := old.sql.Exec(`INSERT INTO schema_migrations(version,name,applied_at) VALUES(34,'something else',1)`); err != nil {
		t.Fatal(err)
	}
	old.Close()
	if _, err := Open(path); err == nil || !strings.Contains(err.Error(), "cannot reconcile fork migrations") {
		t.Fatalf("Open error = %v, want reconcile refusal", err)
	}
}
