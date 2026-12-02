package library

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
)

func TestCommitResultUnknownPreservesPublishedMedia(t *testing.T) {
	store := newTestStore(t)
	store.fault = func(point string) error {
		if point == "after_commit" {
			return errors.New("lost commit result")
		}
		return nil
	}
	stage, assets := stageFiles(t, store, "")
	_, _, err := store.Save(context.Background(), testOwner, "uncertain", testMetadata, stage, assets)
	if err == nil {
		t.Fatal("injected commit error missing")
	}
	list, err := store.List(context.Background(), testOwner)
	if err != nil || len(list) != 1 {
		t.Fatal("commit did not survive")
	}
	store.fault = nil
	stage, assets = stageFiles(t, store, "")
	record, created, err := store.Save(context.Background(), testOwner, "uncertain", testMetadata, stage, assets)
	if err != nil || created || record.ID != list[0].ID {
		t.Fatalf("retry: %v", err)
	}
	for _, role := range []string{"cover", "video", "target"} {
		if _, err := store.Media(context.Background(), testOwner, record.ID, role); err != nil {
			t.Fatal(err)
		}
	}
	saveTestRecord(t, store, "new-after-discard")
}

func TestRollbackFailureDiscardsConnection(t *testing.T) {
	store := newTestStore(t)
	var afterRename atomic.Bool
	store.fault = func(point string) error {
		if point == "after_rename" {
			afterRename.Store(true)
			return errors.New("insert failed")
		}
		if point == "before_rollback" {
			return errors.New("rollback failed")
		}
		return nil
	}
	stage, assets := stageFiles(t, store, "")
	_, _, err := store.Save(context.Background(), testOwner, "rollback", testMetadata, stage, assets)
	if err == nil || !afterRename.Load() {
		t.Fatal("fault not reached")
	}
	entries, err := os.ReadDir(filepath.Join(store.root, "records"))
	if err != nil || len(entries) != 1 {
		t.Fatal("uncertain directory was removed")
	}
	store.fault = nil
	saveTestRecord(t, store, "after-rollback-failure")
	list, err := store.List(context.Background(), testOwner)
	if err != nil || len(list) != 1 {
		t.Fatal("uncommitted row visible")
	}
}

func TestKnownRollbackRemovesOnlyCurrentDirectory(t *testing.T) {
	store := newTestStore(t)
	first := saveTestRecord(t, store, "existing")
	store.fault = func(point string) error {
		if point == "before_commit" {
			return context.DeadlineExceeded
		}
		return nil
	}
	stage, assets := stageFiles(t, store, "")
	_, _, err := store.Save(context.Background(), testOwner, "fails", testMetadata, stage, assets)
	if err == nil {
		t.Fatal("expected failed save")
	}
	store.fault = nil
	entries, err := os.ReadDir(filepath.Join(store.root, "records"))
	if err != nil || len(entries) != 1 || entries[0].Name() != first.ID {
		t.Fatal("rollback cleanup affected wrong files")
	}
	saveTestRecord(t, store, "after-known-rollback")
}

func TestMissingDatabaseDoesNotTouchExistingMedia(t *testing.T) {
	root := t.TempDir()
	id := "00000000000000000000000000000001"
	directory := filepath.Join(root, "records", id)
	if err := os.MkdirAll(directory, directoryMode); err != nil {
		t.Fatal(err)
	}
	store, err := Open(root)
	if err == nil {
		store.Close()
		t.Fatal("created missing database over existing media")
	}
	if _, err := os.Stat(directory); err != nil {
		t.Fatal("existing directory changed")
	}
	if _, err := os.Stat(filepath.Join(root, "library.sqlite3")); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("database was created")
	}
}

func TestOldSnapshotKeepsUnreferencedMedia(t *testing.T) {
	store := newTestStore(t)
	id := "00000000000000000000000000000001"
	path := filepath.Join(store.root, "records", id)
	if err := os.Mkdir(path, directoryMode); err != nil {
		t.Fatal(err)
	}
	stage, _ := stageFiles(t, store, "")
	if err := store.Close(); err != nil {
		t.Fatal(err)
	}
	reopened, err := Open(store.root)
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.Close()
	if _, err := os.Stat(path); err != nil {
		t.Fatal("unreferenced media was moved")
	}
	if _, err := os.Stat(stage); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("orphan staging remains")
	}
}

func TestSecondStoreLockAndDoubleClose(t *testing.T) {
	store := newTestStore(t)
	second, err := Open(store.root)
	if err == nil {
		second.Close()
		t.Fatal("second store acquired lock")
	}
	if err := store.Close(); err != nil {
		t.Fatal(err)
	}
	if err := store.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := store.NewStage(); err == nil {
		t.Fatal("closed store accepted staging")
	}
	if _, err := os.Stat(filepath.Join(store.root, "library.lock")); err != nil {
		t.Fatal("lock inode missing")
	}
	second, err = Open(store.root)
	if err != nil {
		t.Fatal(err)
	}
	second.Close()
}

func TestDataRootMove(t *testing.T) {
	store := newTestStore(t)
	record := saveTestRecord(t, store, "move")
	if err := store.Close(); err != nil {
		t.Fatal(err)
	}
	target := filepath.Join(t.TempDir(), "restored")
	if err := os.Rename(store.root, target); err != nil {
		t.Fatal(err)
	}
	restored, err := Open(target)
	if err != nil {
		t.Fatal(err)
	}
	defer restored.Close()
	media, err := restored.Media(context.Background(), testOwner, record.ID, "video")
	canonical, pathErr := filepath.EvalSymlinks(target)
	if err != nil || pathErr != nil || filepath.Dir(filepath.Dir(filepath.Dir(media.Path))) != canonical {
		t.Fatalf("restored media: %v", err)
	}
}
