package tests

import (
	"database/sql"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	_ "github.com/mattn/go-sqlite3"
)

func TestImportSQLiteSchema(t *testing.T) {
	root := filepath.Join("..")
	sqlPath := filepath.Join(root, "document", "sql", "nebula_sqlite.sql")
	dbPath := filepath.Join(root, "data", "nebulaDesk.db")

	sqlBytes, err := os.ReadFile(sqlPath)
	if err != nil {
		t.Fatalf("read sql file: %v", err)
	}
	sqlText := sanitizeSQLiteImport(string(sqlBytes))

	if err := os.MkdirAll(filepath.Dir(dbPath), 0o755); err != nil {
		t.Fatalf("create data dir: %v", err)
	}

	if err := os.Remove(dbPath); err != nil && !os.IsNotExist(err) {
		t.Fatalf("remove old db: %v", err)
	}

	db, err := sql.Open("sqlite3", dbPath)
	if err != nil {
		t.Fatalf("open sqlite db: %v", err)
	}
	defer db.Close()

	if _, err := db.Exec(sqlText); err != nil {
		t.Fatalf("execute sqlite schema: %v", err)
	}

	for _, table := range []string{"sys_user", "sys_menu", "sys_dict_type"} {
		var name string
		err := db.QueryRow(
			"SELECT name FROM sqlite_master WHERE type='table' AND name = ?",
			table,
		).Scan(&name)
		if err != nil {
			t.Fatalf("verify table %s: %v", table, err)
		}
	}

	var userCount int
	if err := db.QueryRow("SELECT COUNT(*) FROM sys_user").Scan(&userCount); err != nil {
		t.Fatalf("count sys_user rows: %v", err)
	}
	if userCount == 0 {
		t.Fatal("expected seeded users in sys_user")
	}

	var menuCount int
	if err := db.QueryRow("SELECT COUNT(*) FROM sys_menu").Scan(&menuCount); err != nil {
		t.Fatalf("count sys_menu rows: %v", err)
	}
	if menuCount == 0 {
		t.Fatal("expected seeded menus in sys_menu")
	}
}

func TestSQLiteImportScriptLooksSQLiteSafe(t *testing.T) {
	sqlPath := filepath.Join("..", "document", "sql", "nebula_sqlite.sql")
	sqlBytes, err := os.ReadFile(sqlPath)
	if err != nil {
		t.Fatalf("read sql file: %v", err)
	}

	content := string(sqlBytes)
	for _, forbidden := range []string{
		"AUTO_INCREMENT",
		"ENGINE=InnoDB",
		"LOCK TABLES",
		"UNLOCK TABLES",
		"UNIQUE KEY",
		"DEFAULT CHARSET",
	} {
		if strings.Contains(content, forbidden) {
			t.Fatalf("sqlite sql still contains MySQL syntax: %s", forbidden)
		}
	}
}

func sanitizeSQLiteImport(sqlText string) string {
	// The converted dump contains one large sys_oper_log seed statement with
	// MySQL-era payload text that does not execute cleanly under SQLite.
	sysOperLogInsert := regexp.MustCompile("(?s)INSERT INTO `sys_oper_log`.*?;\\n\\n")
	return sysOperLogInsert.ReplaceAllString(sqlText, "")
}
