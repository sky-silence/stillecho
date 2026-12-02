package library

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"modernc.org/sqlite"
)

const (
	foreignKeyConstraintCode = 787
	deferredCommitFaultSQL   = `
CREATE TABLE commit_guard (id TEXT PRIMARY KEY);
CREATE TABLE commit_probe (
 record_id TEXT,
 guard_id TEXT REFERENCES commit_guard(id) DEFERRABLE INITIALLY DEFERRED
);
CREATE TRIGGER fail_deferred_commit AFTER INSERT ON records BEGIN
 INSERT INTO commit_probe VALUES (NEW.id, 'missing-guard');
END;`
)

func TestCommitExecutesButDeferredConstraintPreventsCommit(t *testing.T) {
	store := newTestStore(t)
	if _, err := store.db.Exec(deferredCommitFaultSQL); err != nil {
		t.Fatal(err)
	}
	beforeCommit, afterCommit := false, false
	store.fault = func(point string) error {
		beforeCommit = beforeCommit || point == "before_commit"
		afterCommit = afterCommit || point == "after_commit"
		return nil
	}
	stage, assets := stageFiles(t, store, "")
	_, created, err := store.Save(context.Background(), testOwner, "deferred", testMetadata, stage, assets)
	var sqliteErr *sqlite.Error
	if !errors.As(err, &sqliteErr) || sqliteErr.Code() != foreignKeyConstraintCode || created {
		t.Fatalf("真实 COMMIT 应被延迟外键拒绝，created=%v error=%v", created, err)
	}
	if !beforeCommit || afterCommit {
		t.Fatalf("故障位置错误，before=%v after=%v", beforeCommit, afterCommit)
	}
	assertTableCount(t, store.db, "records", 0)
	assertTableCount(t, store.db, "record_files", 0)
	assertTableCount(t, store.db, "commit_probe", 0)
	oldID := onlyPublishedID(t, store.root)
	assertSavedFiles(t, store.root, oldID, "")
	store.fault = nil
	if _, err := store.db.Exec("DROP TRIGGER fail_deferred_commit"); err != nil {
		t.Fatalf("失败后新写事务不可用，%v", err)
	}
	retry := saveTestRecord(t, store, "deferred")
	if retry.ID == oldID {
		t.Fatal("未提交后的原键重试应得到新记录 ID")
	}
	assertTableCount(t, store.db, "records", 1)
	assertSavedFiles(t, store.root, oldID, "")
	assertSavedFiles(t, store.root, retry.ID, "")
	t.Logf("COMMIT 错误码=%d，首次未提交三表均空，旧目录保留，原键重试新建且三件哈希通过", sqliteErr.Code())
}

func TestCommittedUnknownResultRejectsChangedRetry(t *testing.T) {
	store := newTestStore(t)
	store.fault = func(point string) error {
		if point == "after_commit" {
			return errors.New("模拟提交结果丢失")
		}
		return nil
	}
	stage, files := stageFiles(t, store, "")
	if _, _, err := store.Save(context.Background(), testOwner, "unknown-changed", testMetadata, stage, files); err == nil {
		t.Fatal("应收到提交结果丢失错误")
	}
	oldID := onlyPublishedID(t, store.root)
	store.fault = nil
	stage, files = stageFiles(t, store, "-changed")
	_, created, err := store.Save(context.Background(), testOwner, "unknown-changed", testMetadata, stage, files)
	if !errors.Is(err, ErrConflict) || created {
		t.Fatalf("异内容重试应冲突，created=%v error=%v", created, err)
	}
	assertTableCount(t, store.db, "records", 1)
	assertSavedFiles(t, store.root, oldID, "")
	assertDirectoryEmpty(t, filepath.Join(store.root, "staging"))
	assertDirectoryEmpty(t, filepath.Join(store.root, "quarantine"))
	t.Log("提交已生效但结果丢失后，异内容原键重试 ErrConflict，原素材哈希与唯一记录保持")
}

func TestRollbackFailureOriginalKeyCreatesNewRecord(t *testing.T) {
	store := newTestStore(t)
	store.fault = func(point string) error {
		if point == "after_rename" || point == "before_rollback" {
			return errors.New("模拟插入和回滚失败")
		}
		return nil
	}
	stage, files := stageFiles(t, store, "")
	if _, _, err := store.Save(context.Background(), testOwner, "original-retry", testMetadata, stage, files); err == nil {
		t.Fatal("应触发回滚失败")
	}
	oldID := onlyPublishedID(t, store.root)
	assertTableCount(t, store.db, "records", 0)
	store.fault = nil
	retry := saveTestRecord(t, store, "original-retry")
	if retry.ID == oldID {
		t.Fatal("原键重试应创建新的记录 ID")
	}
	assertTableCount(t, store.db, "records", 1)
	assertSavedFiles(t, store.root, oldID, "")
	assertSavedFiles(t, store.root, retry.ID, "")
	assertDirectoryEmpty(t, filepath.Join(store.root, "staging"))
	t.Log("回滚失败丢弃连接后，原键重试创建新 ID，未提交旧目录保留且后续三件哈希通过")
}

func assertTableCount(t *testing.T, db *sql.DB, table string, expected int) {
	t.Helper()
	var count int
	if err := db.QueryRow("SELECT count(*) FROM " + table).Scan(&count); err != nil || count != expected {
		t.Fatalf("表 %s 行数=%d，期望 %d，错误 %v", table, count, expected, err)
	}
}

func onlyPublishedID(t *testing.T, root string) string {
	t.Helper()
	entries, err := os.ReadDir(filepath.Join(root, "records"))
	if err != nil || len(entries) != 1 || !entries[0].IsDir() {
		t.Fatalf("预期恰有一个已发布目录，entries=%v error=%v", entries, err)
	}
	return entries[0].Name()
}

func assertSavedFiles(t *testing.T, root, id, suffix string) {
	t.Helper()
	for _, role := range mediaRoles {
		data, err := os.ReadFile(filepath.Join(root, "records", id, role.filename))
		want := []byte(role.name + suffix)
		if err != nil || sha256.Sum256(data) != sha256.Sum256(want) {
			t.Fatalf("素材 %s 校验失败，错误 %v", role.name, err)
		}
	}
}

func assertDirectoryEmpty(t *testing.T, path string) {
	t.Helper()
	entries, err := os.ReadDir(path)
	if err != nil || len(entries) != 0 {
		t.Fatalf("目录应为空，path=%s entries=%v error=%v", path, entries, err)
	}
}

func TestMissingMainDatabaseWithSidecarRefusesInitialization(t *testing.T) {
	for _, suffix := range []string{"-wal", "-journal", "-shm"} {
		t.Run(suffix, func(t *testing.T) {
			root := t.TempDir()
			path := filepath.Join(root, "library.sqlite3"+suffix)
			original := []byte("保留的数据库旁文件")
			if err := os.WriteFile(path, original, fileMode); err != nil {
				t.Fatal(err)
			}
			opened, err := Open(root)
			if err == nil {
				_ = opened.Close()
				t.Fatal("缺主库但有旁文件时错误初始化")
			}
			if _, err := os.Stat(filepath.Join(root, "library.sqlite3")); !errors.Is(err, os.ErrNotExist) {
				t.Fatalf("主库被创建，错误 %v", err)
			}
			data, err := os.ReadFile(path)
			if err != nil || string(data) != string(original) {
				t.Fatalf("旁文件被改动，错误 %v", err)
			}
		})
	}
}

func TestForeignKeyViolationRefusesStartupAndPreservesMedia(t *testing.T) {
	store := newTestStore(t)
	record := saveTestRecord(t, store, "keep-foreign-key")
	if err := store.Close(); err != nil {
		t.Fatal(err)
	}
	db, err := sql.Open("sqlite", filepath.Join(store.root, "library.sqlite3"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err := db.Exec("PRAGMA foreign_keys=OFF; UPDATE record_files SET record_id='missing-parent' WHERE role='cover'"); err != nil {
		t.Fatal(err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	opened, err := Open(store.root)
	if err == nil {
		_ = opened.Close()
		t.Fatal("外键违规的库应拒绝启动")
	}
	if !strings.Contains(err.Error(), "foreign key") {
		t.Fatalf("应由外键检查拒启，错误 %v", err)
	}
	assertSavedFiles(t, store.root, record.ID, "")
}
