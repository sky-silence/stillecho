package library

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

const createSchema = `
CREATE TABLE records (
 id TEXT PRIMARY KEY, owner_id TEXT NOT NULL, idempotency_key TEXT NOT NULL,
 request_fingerprint TEXT NOT NULL, width INTEGER NOT NULL, height INTEGER NOT NULL,
 engine_version TEXT NOT NULL, target_format_version INTEGER NOT NULL,
 created_at_ms INTEGER NOT NULL, registered_at_ms INTEGER,
 UNIQUE(owner_id, idempotency_key)
);
CREATE TABLE record_files (
 record_id TEXT NOT NULL REFERENCES records(id),
 role TEXT NOT NULL CHECK(role IN ('cover','video','target')),
 relative_path TEXT NOT NULL, size_bytes INTEGER NOT NULL CHECK(size_bytes > 0),
 sha256 TEXT NOT NULL, content_type TEXT NOT NULL,
 PRIMARY KEY(record_id, role)
);
PRAGMA user_version=1;`

func (s *Store) databaseMode() (string, error) {
	info, err := os.Lstat(filepath.Join(s.root, "library.sqlite3"))
	if errors.Is(err, os.ErrNotExist) {
		if err := s.requireEmptyLibrary(); err != nil {
			return "", err
		}
		return "rwc", nil
	}
	if err != nil {
		return "", err
	}
	if !info.Mode().IsRegular() {
		return "", errors.New("database must be a regular file")
	}
	return "rw", nil
}

func (s *Store) requireEmptyLibrary() error {
	for _, name := range []string{"records", "quarantine"} {
		entries, err := os.ReadDir(filepath.Join(s.root, name))
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
		if len(entries) > 0 {
			return errors.New("existing media requires an existing database")
		}
	}
	for _, suffix := range []string{"-wal", "-journal", "-shm"} {
		info, err := os.Stat(filepath.Join(s.root, "library.sqlite3"+suffix))
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
		if err == nil && info.Size() > 0 {
			return errors.New("database sidecar exists during initialization")
		}
	}
	return nil
}

func (s *Store) prepareSchema() error {
	var version int
	if err := s.db.QueryRow("PRAGMA user_version").Scan(&version); err != nil {
		return err
	}
	if version == 0 {
		if err := s.initializeSchema(); err != nil {
			return err
		}
	} else if version != schemaVersion {
		return fmt.Errorf("unsupported database version %d", version)
	}
	if err := s.validateSchema(); err != nil {
		return err
	}
	if _, err := s.db.Exec("PRAGMA journal_mode=WAL"); err != nil {
		return err
	}
	mode, err := s.readJournalMode()
	if err != nil {
		return err
	}
	if mode != "wal" {
		return errors.New("WAL mode could not be enabled")
	}
	return nil
}

func (s *Store) readJournalMode() (string, error) {
	rows, err := s.db.Query("PRAGMA journal_mode")
	if err != nil {
		return "", err
	}
	defer rows.Close()
	var mode string
	for rows.Next() {
		if err := rows.Scan(&mode); err != nil {
			return "", err
		}
	}
	return mode, rows.Err()
}

func (s *Store) initializeSchema() error {
	if err := s.requireEmptyLibrary(); err != nil {
		return err
	}
	var objects int
	if err := s.db.QueryRow("SELECT count(*) FROM sqlite_schema WHERE name NOT LIKE 'sqlite_%'").Scan(&objects); err != nil {
		return err
	}
	if objects != 0 {
		return errors.New("unversioned database contains schema")
	}
	if _, err := s.db.Exec("PRAGMA journal_mode=WAL"); err != nil {
		return err
	}
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.Exec(createSchema); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Store) validateSchema() error {
	var check string
	if err := s.db.QueryRow("PRAGMA quick_check").Scan(&check); err != nil {
		return err
	}
	if check != "ok" {
		return errors.New("database integrity check failed")
	}
	rows, err := s.db.Query("PRAGMA foreign_key_check")
	if err != nil {
		return err
	}
	hasViolation := rows.Next()
	readErr := rows.Err()
	_ = rows.Close()
	if hasViolation {
		return errors.New("database foreign key check failed")
	}
	if readErr != nil {
		return readErr
	}
	for _, query := range schemaQueries {
		rows, err := s.db.Query(query)
		if err != nil {
			return err
		}
		_ = rows.Close()
	}
	return s.validateUniqueIndexes()
}

var schemaQueries = []string{
	"SELECT id,owner_id,idempotency_key,request_fingerprint,width,height,engine_version,target_format_version,created_at_ms,registered_at_ms FROM records LIMIT 0",
	"SELECT record_id,role,relative_path,size_bytes,sha256,content_type FROM record_files LIMIT 0",
}

func (s *Store) validateUniqueIndexes() error {
	for table, columns := range map[string]string{"records": "owner_id,idempotency_key", "record_files": "record_id,role"} {
		names, err := s.uniqueIndexes(table)
		if err != nil {
			return err
		}
		found := false
		for _, name := range names {
			actual, err := s.indexColumns(name)
			if err != nil {
				return err
			}
			if actual == columns {
				found = true
			}
		}
		if !found {
			return errors.New("required database unique index is missing")
		}
	}
	return nil
}

func (s *Store) uniqueIndexes(table string) ([]string, error) {
	rows, err := s.db.Query("PRAGMA index_list(" + table + ")")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	names := make([]string, 0)
	for rows.Next() {
		var sequence, unique, partial int
		var name, origin string
		if err := rows.Scan(&sequence, &name, &unique, &origin, &partial); err != nil {
			return nil, err
		}
		if unique == 1 && partial == 0 {
			names = append(names, name)
		}
	}
	return names, rows.Err()
}

func (s *Store) indexColumns(name string) (string, error) {
	quoted := strings.ReplaceAll(name, "\"", "\"\"")
	rows, err := s.db.Query("PRAGMA index_info(\"" + quoted + "\")")
	if err != nil {
		return "", err
	}
	defer rows.Close()
	columns := make([]string, 0)
	for rows.Next() {
		var sequence, columnID int
		var column string
		if err := rows.Scan(&sequence, &columnID, &column); err != nil {
			return "", err
		}
		columns = append(columns, column)
	}
	return strings.Join(columns, ","), rows.Err()
}
