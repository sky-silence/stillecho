package library

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestBeginErrorAfterAcquiringLockDoesNotPoisonPool(t *testing.T) {
	store := newTestStore(t)
	store.fault = func(point string) error {
		if point == "after_begin" {
			return context.DeadlineExceeded
		}
		if point == "before_rollback" {
			return errors.New("rollback failed")
		}
		return nil
	}
	stage, assets := stageFiles(t, store, "")
	_, _, err := store.Save(context.Background(), testOwner, "failed-begin", testMetadata, stage, assets)
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("begin result: %v", err)
	}
	store.fault = nil
	saveTestRecord(t, store, "after-failed-begin")
	entries, err := os.ReadDir(filepath.Join(store.root, "staging"))
	if err != nil || len(entries) != 0 {
		t.Fatal("failed begin leaked staging")
	}
}

func TestCloseRejectsNonWALCheckpointResult(t *testing.T) {
	store := newTestStore(t)
	if _, err := store.db.Exec("PRAGMA journal_mode=DELETE"); err != nil {
		t.Fatal(err)
	}
	if err := store.Close(); err == nil {
		t.Fatal("accepted non-WAL checkpoint")
	}
	if next, err := Open(store.root); err != nil {
		t.Fatal(err)
	} else {
		next.Close()
	}
}

func TestPhysicalConnectionsHavePragmasAndWaitForWriter(t *testing.T) {
	store := newTestStore(t)
	ctx := context.Background()
	first, err := store.db.Conn(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer first.Close()
	second, err := store.db.Conn(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer second.Close()
	for _, connection := range []queryer{first, second} {
		for pragma, expected := range map[string]int{"foreign_keys": 1, "synchronous": 2, "busy_timeout": 5000} {
			var actual int
			if err := connection.QueryRowContext(ctx, "PRAGMA "+pragma).Scan(&actual); err != nil || actual != expected {
				t.Fatalf("pragma %s=%d err=%v", pragma, actual, err)
			}
		}
	}
	if _, err := first.ExecContext(ctx, "BEGIN IMMEDIATE"); err != nil {
		t.Fatal(err)
	}
	acquired := make(chan error, 1)
	go func() { _, err := second.ExecContext(ctx, "BEGIN IMMEDIATE"); acquired <- err }()
	select {
	case err := <-acquired:
		t.Fatalf("second writer did not wait: %v", err)
	case <-time.After(100 * time.Millisecond):
	}
	if _, err := first.ExecContext(ctx, "ROLLBACK"); err != nil {
		t.Fatal(err)
	}
	if err := <-acquired; err != nil {
		t.Fatal(err)
	}
	if _, err := second.ExecContext(ctx, "ROLLBACK"); err != nil {
		t.Fatal(err)
	}
}

func TestCorruptDatabaseAndBrokenSchemaRefuseStartup(t *testing.T) {
	for _, scenario := range []string{"corrupt", "schema"} {
		t.Run(scenario, func(t *testing.T) {
			store := newTestStore(t)
			record := saveTestRecord(t, store, "keep")
			if scenario == "schema" {
				if _, err := store.db.Exec("DROP TABLE record_files"); err != nil {
					t.Fatal(err)
				}
			}
			if err := store.Close(); err != nil {
				t.Fatal(err)
			}
			if scenario == "corrupt" {
				if err := os.WriteFile(filepath.Join(store.root, "library.sqlite3"), []byte("corrupt"), fileMode); err != nil {
					t.Fatal(err)
				}
			}
			if reopened, err := Open(store.root); err == nil {
				reopened.Close()
				t.Fatal("invalid database accepted")
			}
			if _, err := os.Stat(filepath.Join(store.root, "records", record.ID, "video.mp4")); err != nil {
				t.Fatal("media affected")
			}
		})
	}
}
