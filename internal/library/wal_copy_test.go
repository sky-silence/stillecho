package library

import (
	"context"
	"database/sql"
	"os"
	"path/filepath"
	"testing"
)

func TestOpenRealMainOnlyWALCopyPreservesPublishedMedia(t *testing.T) {
	store := newTestStore(t)
	checkpointForWALCopy(t, store)
	reader, release := pinEmptySnapshot(t, store.root)
	defer release()
	record := saveTestRecord(t, store, "committed-in-wal")
	var oldCount int
	if err := reader.QueryRow("SELECT count(*) FROM records").Scan(&oldCount); err != nil || oldCount != 0 {
		t.Fatalf("旧读快照应看不到新记录，count=%d error=%v", oldCount, err)
	}
	assertTableCount(t, store.db, "records", 1)
	wal, err := os.Stat(filepath.Join(store.root, "library.sqlite3-wal"))
	if err != nil || wal.Size() == 0 {
		t.Fatalf("必须存在非空 WAL，错误 %v", err)
	}
	target := t.TempDir()
	copyMainAndRecord(t, store.root, target, record.ID)
	opened, err := Open(target)
	if err != nil {
		t.Fatal(err)
	}
	defer opened.Close()
	assertTableCount(t, opened.db, "records", 0)
	assertTableCount(t, opened.db, "record_files", 0)
	var check string
	if err := opened.db.QueryRow("PRAGMA quick_check").Scan(&check); err != nil || check != "ok" {
		t.Fatalf("缺 WAL 副本应仍可通过结构检查，check=%s error=%v", check, err)
	}
	assertSavedFiles(t, opened.root, record.ID, "")
	assertSavedFiles(t, store.root, record.ID, "")
	assertDirectoryEmpty(t, filepath.Join(opened.root, "quarantine"))
	t.Logf("源库记录=1，旧读快照=0，源 WAL=%d 字节；仅主库副本记录=0，quick_check=%s，三件哈希原位保持", wal.Size(), check)
}

func checkpointForWALCopy(t *testing.T, store *Store) {
	t.Helper()
	var busy, frames, done int
	if err := store.db.QueryRow("PRAGMA wal_checkpoint(TRUNCATE)").Scan(&busy, &frames, &done); err != nil {
		t.Fatal(err)
	}
	if busy != 0 || frames != 0 || done != 0 {
		t.Fatalf("准备旧主库失败，checkpoint=%d/%d/%d", busy, frames, done)
	}
}

func pinEmptySnapshot(t *testing.T, root string) (*sql.Tx, func()) {
	t.Helper()
	db, err := sql.Open("sqlite", filepath.Join(root, "library.sqlite3"))
	if err != nil {
		t.Fatal(err)
	}
	tx, err := db.BeginTx(context.Background(), &sql.TxOptions{ReadOnly: true})
	if err != nil {
		_ = db.Close()
		t.Fatal(err)
	}
	var count int
	if err := tx.QueryRow("SELECT count(*) FROM records").Scan(&count); err != nil || count != 0 {
		_ = tx.Rollback()
		_ = db.Close()
		t.Fatalf("准备旧读快照失败，count=%d error=%v", count, err)
	}
	return tx, func() {
		_ = tx.Rollback()
		_ = db.Close()
	}
}

func copyMainAndRecord(t *testing.T, source, target, id string) {
	t.Helper()
	paths := []string{"library.sqlite3"}
	for _, role := range mediaRoles {
		paths = append(paths, filepath.Join("records", id, role.filename))
	}
	for _, relative := range paths {
		data, err := os.ReadFile(filepath.Join(source, relative))
		if err != nil {
			t.Fatal(err)
		}
		path := filepath.Join(target, relative)
		if err := os.MkdirAll(filepath.Dir(path), directoryMode); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, data, fileMode); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := os.Stat(filepath.Join(target, "library.sqlite3-wal")); !os.IsNotExist(err) {
		t.Fatalf("副本意外携带 WAL，错误 %v", err)
	}
}
