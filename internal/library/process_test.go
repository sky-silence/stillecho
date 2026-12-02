package library

import (
	"bufio"
	"context"
	"database/sql"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"
)

const (
	processRootEnv  = "STILLECHO_CRASH_TEST_ROOT"
	processPointEnv = "STILLECHO_CRASH_TEST_POINT"
	processReady    = "stillecho-crash-boundary"
	processKey      = "process-save"
	processTimeout  = 15 * time.Second
)

func TestCrashChildFixture(t *testing.T) {
	root := os.Getenv(processRootEnv)
	if root == "" {
		t.Skip("由进程重启测试启动")
	}
	store, err := Open(root)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	store.fault = func(point string) error {
		if point == os.Getenv(processPointEnv) {
			fmt.Fprintln(os.Stdout, processReady)
			time.Sleep(2 * processTimeout)
		}
		return nil
	}
	saveTestRecord(t, store, processKey)
}

func killAtSaveBoundary(t *testing.T, root, boundary string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), processTimeout)
	defer cancel()
	child := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestCrashChildFixture$")
	child.Env = append(os.Environ(), processRootEnv+"="+root, processPointEnv+"="+boundary)
	child.Stderr = os.Stderr
	output, err := child.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := child.Start(); err != nil {
		t.Fatal(err)
	}
	scanner := bufio.NewScanner(output)
	for scanner.Scan() {
		if scanner.Text() == processReady {
			if err := child.Process.Kill(); err != nil {
				_ = child.Wait()
				t.Fatal(err)
			}
			if err := child.Wait(); err == nil {
				t.Fatal("子进程应以被终止状态退出")
			}
			return
		}
	}
	_ = child.Wait()
	t.Fatalf("没有到达故障位置 %s", boundary)
}

func TestKilledProcessPreservesMediaAndRetry(t *testing.T) {
	for _, boundary := range []string{"after_rename", "after_commit"} {
		t.Run(boundary, func(t *testing.T) {
			root := t.TempDir()
			killAtSaveBoundary(t, root, boundary)
			entries, err := os.ReadDir(filepath.Join(root, "records"))
			if err != nil || len(entries) != 1 {
				t.Fatalf("原发布目录缺失，错误 %v", err)
			}
			oldID := entries[0].Name()
			store, err := Open(root)
			if err != nil {
				t.Fatal(err)
			}
			defer store.Close()
			if _, err = os.Stat(filepath.Join(root, "records", oldID, "target.mind")); err != nil {
				t.Fatalf("重启移动了原发布目录，错误 %v", err)
			}
			stage, files := stageFiles(t, store, "")
			record, created, err := store.Save(context.Background(), testOwner, processKey, testMetadata, stage, files)
			shouldCreate := boundary == "after_rename"
			if err != nil || created != shouldCreate || (record.ID == oldID) == shouldCreate {
				t.Fatalf("重试结果不符，created=%v id=%s oldID=%s error=%v", created, record.ID, oldID, err)
			}
		})
	}
}

func TestRequestCancellationAfterPublish(t *testing.T) {
	store := newTestStore(t)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	store.fault = func(point string) error {
		if point == "after_rename" {
			cancel()
		}
		return nil
	}
	stage, files := stageFiles(t, store, "")
	first, created, err := store.Save(ctx, testOwner, processKey, testMetadata, stage, files)
	if err != nil || !created || ctx.Err() == nil {
		t.Fatalf("发布阶段取消后应完成保存，created=%v error=%v", created, err)
	}
	stage, files = stageFiles(t, store, "")
	replay, created, err := store.Save(context.Background(), testOwner, processKey, testMetadata, stage, files)
	if err != nil || created || replay.ID != first.ID {
		t.Fatalf("同键重试应返回原记录，created=%v error=%v", created, err)
	}
}

func TestCheckpointBlockedByReaderRejectsMainOnlyMigration(t *testing.T) {
	store := newTestStore(t)
	ctx := context.Background()
	reader, err := sql.Open("sqlite", filepath.Join(store.root, "library.sqlite3"))
	if err != nil {
		t.Fatal(err)
	}
	defer reader.Close()
	tx, err := reader.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	var count int
	if err := tx.QueryRowContext(ctx, "SELECT count(*) FROM records").Scan(&count); err != nil || count != 0 {
		t.Fatalf("initial reader: count=%d error=%v", count, err)
	}
	saveTestRecord(t, store, "checkpoint-blocked")
	if err := store.Close(); err == nil {
		t.Fatal("读事务占用旧快照时不应确认检查点成功")
	}
	info, err := os.Stat(filepath.Join(store.root, "library.sqlite3-wal"))
	if err != nil || info.Size() == 0 {
		t.Fatalf("检查点失败时应保留 WAL，错误 %v", err)
	}
}
