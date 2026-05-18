package database

import (
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/gogf/gf/frame/g"
	"github.com/gogf/gf/os/gcron"
	_ "github.com/mattn/go-sqlite3"
)

const (
	sqliteBackupJobName  = "sqliteDailyBackup"
	sqliteBackupSchedule = "0 5 3 * * *"
	sqliteBackupKeepDays = 7
)

var sqliteSysOperLogInsert = regexp.MustCompile("(?s)INSERT INTO `sys_oper_log`.*?;\\n\\n")

func StartSQLiteMaintenance() {
	dbPath := sqliteDatabasePath()
	if dbPath == "" {
		return
	}

	if err := ensureSQLiteDatabaseReady(dbPath); err != nil {
		g.Log().Error(err)
	}
	if err := cleanupBackupFiles(backupDirectory(dbPath), backupPrefix(dbPath), filepath.Ext(dbPath), sqliteBackupKeepDays); err != nil {
		g.Log().Error(err)
	}

	if gcron.Search(sqliteBackupJobName) != nil {
		return
	}
	if _, err := gcron.AddSingleton(sqliteBackupSchedule, backupCurrentSQLiteDatabase, sqliteBackupJobName); err != nil {
		g.Log().Error(err)
		return
	}
	gcron.Start(sqliteBackupJobName)
}

func backupCurrentSQLiteDatabase() {
	dbPath := sqliteDatabasePath()
	if dbPath == "" {
		return
	}
	if err := backupSQLiteDatabase(dbPath, time.Now()); err != nil {
		g.Log().Error(err)
	}
}

func sqliteDatabasePath() string {
	link := strings.TrimSpace(g.Cfg().GetString("database.link"))
	if !strings.HasPrefix(strings.ToLower(link), "sqlite:") {
		return ""
	}
	path := strings.TrimSpace(strings.TrimPrefix(link, "sqlite:"))
	if path == "" {
		return ""
	}
	return filepath.Clean(path)
}

func legacySQLiteDatabasePath(current string) string {
	if current == "" {
		return ""
	}
	base := filepath.Base(current)
	if strings.EqualFold(base, "nebulaDesk.db") {
		return filepath.Join(filepath.Dir(current), "nebula.db")
	}
	return ""
}

func ensureSQLiteDatabaseReady(current string) error {
	if current == "" {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(current), 0o755); err != nil {
		return err
	}
	if _, err := os.Stat(current); err == nil {
		return nil
	}
	legacy := legacySQLiteDatabasePath(current)
	if legacy == "" {
		return nil
	}
	if _, err := os.Stat(legacy); err != nil {
		if os.IsNotExist(err) {
			return initializeSQLiteDatabase(current, sqliteSchemaPath())
		}
		return err
	}
	return os.Rename(legacy, current)
}

func initializeSQLiteDatabase(dbPath, schemaPath string) error {
	if strings.TrimSpace(dbPath) == "" {
		return nil
	}
	sqlBytes, err := os.ReadFile(schemaPath)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(dbPath), 0o755); err != nil {
		return err
	}
	db, err := sql.Open("sqlite3", dbPath)
	if err != nil {
		return err
	}
	defer db.Close()

	if _, err := db.Exec(sanitizeSQLiteImport(string(sqlBytes))); err != nil {
		_ = db.Close()
		_ = os.Remove(dbPath)
		return err
	}
	return nil
}

func backupSQLiteDatabase(dbPath string, now time.Time) error {
	if err := ensureSQLiteDatabaseReady(dbPath); err != nil {
		return err
	}
	if _, err := os.Stat(dbPath); err != nil {
		return err
	}

	dir := backupDirectory(dbPath)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}

	ext := filepath.Ext(dbPath)
	prefix := backupPrefix(dbPath)
	target := filepath.Join(dir, fmt.Sprintf("%s-%s%s", prefix, now.Format("2006-01-02"), ext))
	temp := target + ".tmp"
	_ = os.Remove(temp)
	_ = os.Remove(target)

	db, err := sql.Open("sqlite3", dbPath)
	if err != nil {
		return err
	}
	defer db.Close()

	if _, err := db.Exec(vacuumIntoSQL(temp)); err != nil {
		_ = os.Remove(temp)
		return err
	}
	if err := os.Rename(temp, target); err != nil {
		_ = os.Remove(temp)
		return err
	}

	return cleanupBackupFiles(dir, prefix, ext, sqliteBackupKeepDays)
}

func vacuumIntoSQL(path string) string {
	return "VACUUM INTO '" + strings.ReplaceAll(path, "'", "''") + "'"
}

func backupDirectory(dbPath string) string {
	return filepath.Join(filepath.Dir(dbPath), "backups")
}

func backupPrefix(dbPath string) string {
	return strings.TrimSuffix(filepath.Base(dbPath), filepath.Ext(dbPath))
}

func sqliteSchemaPath() string {
	return filepath.Clean(filepath.Join("document", "sql", "nebula_sqlite.sql"))
}

func sanitizeSQLiteImport(sqlText string) string {
	return sqliteSysOperLogInsert.ReplaceAllString(sqlText, "")
}

func cleanupBackupFiles(dir, prefix, ext string, keep int) error {
	if keep <= 0 {
		return nil
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}

	matches := make([]string, 0, len(entries))
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		name := entry.Name()
		if strings.HasPrefix(name, prefix+"-") && strings.HasSuffix(name, ext) {
			matches = append(matches, filepath.Join(dir, name))
		}
	}
	sort.Strings(matches)
	if len(matches) <= keep {
		return nil
	}
	for _, path := range matches[:len(matches)-keep] {
		if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
			return err
		}
	}
	return nil
}
