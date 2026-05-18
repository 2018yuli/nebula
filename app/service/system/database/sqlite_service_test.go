package database

import (
	"database/sql"
	"os"
	"path/filepath"
	"testing"

	_ "github.com/mattn/go-sqlite3"
)

func TestLegacySQLiteDatabasePath(t *testing.T) {
	got := legacySQLiteDatabasePath(filepath.Join("data", "nebulaDesk.db"))
	want := filepath.Join("data", "nebula.db")
	if got != want {
		t.Fatalf("legacySQLiteDatabasePath() = %q, want %q", got, want)
	}
}

func TestCleanupBackupFilesKeepsLatestSeven(t *testing.T) {
	dir := t.TempDir()
	for _, name := range []string{
		"nebulaDesk-2026-04-01.db",
		"nebulaDesk-2026-04-02.db",
		"nebulaDesk-2026-04-03.db",
		"nebulaDesk-2026-04-04.db",
		"nebulaDesk-2026-04-05.db",
		"nebulaDesk-2026-04-06.db",
		"nebulaDesk-2026-04-07.db",
		"nebulaDesk-2026-04-08.db",
		"nebulaDesk-2026-04-09.db",
	} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("backup"), 0o644); err != nil {
			t.Fatalf("write backup file: %v", err)
		}
	}

	if err := cleanupBackupFiles(dir, "nebulaDesk", ".db", 7); err != nil {
		t.Fatalf("cleanupBackupFiles() error = %v", err)
	}

	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("ReadDir() error = %v", err)
	}
	if len(entries) != 7 {
		t.Fatalf("expected 7 backups after cleanup, got %d", len(entries))
	}
	if entries[0].Name() != "nebulaDesk-2026-04-03.db" {
		t.Fatalf("expected oldest retained backup to be 2026-04-03, got %s", entries[0].Name())
	}
}

func TestInitializeSQLiteDatabase(t *testing.T) {
	dir := t.TempDir()
	dbPath := filepath.Join(dir, "nebulaDesk.db")
	schemaPath := filepath.Join(dir, "nebula_sqlite.sql")
	schema := `
DROP TABLE IF EXISTS sys_user;
CREATE TABLE sys_user (
  user_id INTEGER PRIMARY KEY,
  login_name TEXT NOT NULL
);
INSERT INTO sys_user(user_id, login_name) VALUES (1, 'admin');
`
	if err := os.WriteFile(schemaPath, []byte(schema), 0o644); err != nil {
		t.Fatalf("write schema file: %v", err)
	}

	if err := initializeSQLiteDatabase(dbPath, schemaPath); err != nil {
		t.Fatalf("initializeSQLiteDatabase() error = %v", err)
	}

	db, err := sql.Open("sqlite3", dbPath)
	if err != nil {
		t.Fatalf("open sqlite db: %v", err)
	}
	defer db.Close()

	var count int
	if err := db.QueryRow("SELECT COUNT(*) FROM sys_user").Scan(&count); err != nil {
		t.Fatalf("count sys_user rows: %v", err)
	}
	if count != 1 {
		t.Fatalf("expected 1 seeded row, got %d", count)
	}
}
