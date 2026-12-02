package library

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"os"
	"path/filepath"
	"sync"
	"testing"
)

const testOwner = "member-a"

var testMetadata = Metadata{Width: 800, Height: 600, EngineVersion: "1.2.5", TargetFormatVersion: 2}

func newTestStore(t *testing.T) *Store {
	t.Helper()
	store, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })
	return store
}

func stageFiles(t *testing.T, store *Store, suffix string) (string, map[string]Asset) {
	t.Helper()
	stage, err := store.NewStage()
	if err != nil {
		t.Fatal(err)
	}
	assets := make(map[string]Asset)
	for role, name := range map[string]string{"cover": "cover.jpg", "video": "video.mp4", "target": "target.mind"} {
		data := []byte(role + suffix)
		if err := os.WriteFile(filepath.Join(stage, name), data, 0600); err != nil {
			t.Fatal(err)
		}
		hash := sha256.Sum256(data)
		assets[role] = Asset{Size: int64(len(data)), SHA256: hex.EncodeToString(hash[:])}
	}
	return stage, assets
}

func saveTestRecord(t *testing.T, store *Store, key string) Record {
	t.Helper()
	stage, files := stageFiles(t, store, "")
	record, created, err := store.Save(context.Background(), testOwner, key, testMetadata, stage, files)
	if err != nil || !created {
		t.Fatalf("save created=%v err=%v", created, err)
	}
	return record
}

func TestSaveReopenAndRegister(t *testing.T) {
	store := newTestStore(t)
	record := saveTestRecord(t, store, "first")
	if record.RegisteredAt != nil {
		t.Fatal("new record already registered")
	}
	registered, err := store.Register(context.Background(), testOwner, record.ID)
	if err != nil || registered.RegisteredAt == nil {
		t.Fatalf("register: %v", err)
	}
	again, err := store.Register(context.Background(), testOwner, record.ID)
	if err != nil || !again.RegisteredAt.Equal(*registered.RegisteredAt) {
		t.Fatal("registration changed")
	}
	if err := store.Close(); err != nil {
		t.Fatal(err)
	}
	reopened, err := Open(store.root)
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.Close()
	loaded, err := reopened.Get(context.Background(), testOwner, record.ID)
	if err != nil || loaded.ID != record.ID || loaded.Width != 800 {
		t.Fatalf("reopen: %+v %v", loaded, err)
	}
	if !loaded.RegisteredAt.Equal(*registered.RegisteredAt) {
		t.Fatal("lost registration")
	}
	for _, role := range []string{"cover", "video", "target"} {
		media, err := reopened.Media(context.Background(), testOwner, record.ID, role)
		if err != nil {
			t.Fatal(err)
		}
		data, err := os.ReadFile(media.Path)
		if err != nil || string(data) != role {
			t.Fatalf("media %s: %v", role, err)
		}
	}
}

func TestIdempotencyAndOwnership(t *testing.T) {
	store := newTestStore(t)
	first := saveTestRecord(t, store, "key")
	stage, files := stageFiles(t, store, "")
	again, created, err := store.Save(context.Background(), testOwner, "key", testMetadata, stage, files)
	if err != nil || created || again.ID != first.ID {
		t.Fatalf("retry: %v %v", created, err)
	}
	stage, files = stageFiles(t, store, "changed")
	_, _, err = store.Save(context.Background(), testOwner, "key", testMetadata, stage, files)
	if !errors.Is(err, ErrConflict) {
		t.Fatalf("conflict: %v", err)
	}
	list, err := store.List(context.Background(), "member-b")
	if err != nil || len(list) != 0 {
		t.Fatal("other member sees records")
	}
	_, err = store.Get(context.Background(), "member-b", first.ID)
	if !errors.Is(err, ErrNotFound) {
		t.Fatalf("get authorization: %v", err)
	}
	_, err = store.Register(context.Background(), "member-b", first.ID)
	if !errors.Is(err, ErrNotFound) {
		t.Fatalf("register authorization: %v", err)
	}
	_, err = store.Media(context.Background(), "member-b", first.ID, "video")
	if !errors.Is(err, ErrNotFound) {
		t.Fatalf("media authorization: %v", err)
	}
	entries, err := os.ReadDir(filepath.Join(store.root, "staging"))
	if err != nil || len(entries) != 0 {
		t.Fatal("retry leaked staging")
	}
}

func TestConcurrentSaveSameKey(t *testing.T) {
	store := newTestStore(t)
	stages := make([]string, 2)
	assets := make([]map[string]Asset, 2)
	for i := range stages {
		stages[i], assets[i] = stageFiles(t, store, "")
	}
	var group sync.WaitGroup
	results := make([]Record, 2)
	created := make([]bool, 2)
	errorsFound := make([]error, 2)
	for i := range stages {
		group.Add(1)
		go func(index int) {
			defer group.Done()
			results[index], created[index], errorsFound[index] = store.Save(context.Background(), testOwner, "parallel", testMetadata, stages[index], assets[index])
		}(i)
	}
	group.Wait()
	for _, err := range errorsFound {
		if err != nil {
			t.Fatal(err)
		}
	}
	if created[0] == created[1] || results[0].ID != results[1].ID {
		t.Fatal("parallel duplicate")
	}
	list, err := store.List(context.Background(), testOwner)
	if err != nil || len(list) != 1 {
		t.Fatalf("list: %d %v", len(list), err)
	}
}

func TestMissingMediaAndInvalidStage(t *testing.T) {
	store := newTestStore(t)
	record := saveTestRecord(t, store, "first")
	media, err := store.Media(context.Background(), testOwner, record.ID, "video")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(media.Path, []byte("x"), 0600); err != nil {
		t.Fatal(err)
	}
	_, err = store.Media(context.Background(), testOwner, record.ID, "video")
	if !errors.Is(err, ErrMediaUnavailable) {
		t.Fatalf("size mismatch: %v", err)
	}
	outside := t.TempDir()
	_, _, err = store.Save(context.Background(), testOwner, "bad", testMetadata, outside, nil)
	if err == nil {
		t.Fatal("accepted outside stage")
	}
	if _, err := os.Stat(outside); err != nil {
		t.Fatal("outside path modified")
	}
}
