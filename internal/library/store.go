package library

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"syscall"

	_ "modernc.org/sqlite"
)

// Open 取得数据根目录锁并校验或初始化数据库。
func Open(root string) (*Store, error) {
	if err := os.MkdirAll(root, directoryMode); err != nil {
		return nil, err
	}
	absolute, err := filepath.Abs(root)
	if err != nil {
		return nil, err
	}
	root, err = filepath.EvalSymlinks(absolute)
	if err != nil {
		return nil, err
	}
	lock, err := acquireLock(root)
	if err != nil {
		return nil, err
	}
	store := &Store{root: root, lock: lock}
	if err := store.initialize(); err != nil {
		if store.db != nil {
			_ = store.db.Close()
		}
		_ = lock.Close()
		return nil, err
	}
	return store, nil
}

func acquireLock(root string) (*os.File, error) {
	lock, err := os.OpenFile(filepath.Join(root, "library.lock"), os.O_CREATE|os.O_RDWR, fileMode)
	if err != nil {
		return nil, err
	}
	if err := syscall.Flock(int(lock.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		_ = lock.Close()
		return nil, fmt.Errorf("data directory is already in use: %w", err)
	}
	return lock, nil
}

func (s *Store) initialize() error {
	mode, err := s.databaseMode()
	if err != nil {
		return err
	}
	uri := url.URL{Scheme: "file", Path: filepath.Join(s.root, "library.sqlite3")}
	query := url.Values{"mode": {mode}, "_pragma": {"foreign_keys(1)", "busy_timeout(5000)", "synchronous(FULL)"}}
	uri.RawQuery = query.Encode()
	s.db, err = sql.Open("sqlite", uri.String())
	if err != nil {
		return err
	}
	s.db.SetMaxOpenConns(maxConnections)
	if err := s.prepareSchema(); err != nil {
		return err
	}
	for _, name := range []string{"staging", "records", "quarantine"} {
		if err := ensureDirectory(filepath.Join(s.root, name)); err != nil {
			return err
		}
	}
	return s.recoverStaging()
}

func ensureDirectory(path string) error {
	if err := os.Mkdir(path, directoryMode); err != nil && !errors.Is(err, os.ErrExist) {
		return err
	}
	info, err := os.Lstat(path)
	if err != nil {
		return err
	}
	if !info.IsDir() {
		return errors.New("application data path must be a directory")
	}
	return nil
}

// Close 等待当前操作退出，完成检查点后关闭库并释放进程锁。
func (s *Store) Close() error {
	s.lifecycle.Lock()
	defer s.lifecycle.Unlock()
	if s.closed {
		return nil
	}
	s.closed = true
	ctx, cancel := context.WithTimeout(context.Background(), rollbackTimeout)
	defer cancel()
	var busy, pages, done int
	checkpointErr := s.db.QueryRowContext(ctx, "PRAGMA wal_checkpoint(TRUNCATE)").Scan(&busy, &pages, &done)
	if checkpointErr == nil && (busy != 0 || pages < 0 || done != pages) {
		checkpointErr = errors.New("database checkpoint did not complete")
	}
	closeErr := s.db.Close()
	walErr := verifyEmptyWAL(s.root)
	lockErr := s.lock.Close()
	return errors.Join(checkpointErr, closeErr, walErr, lockErr)
}

func verifyEmptyWAL(root string) error {
	info, err := os.Stat(filepath.Join(root, "library.sqlite3-wal"))
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	if info.Size() != 0 {
		return errors.New("database WAL still contains data")
	}
	return nil
}
