package library

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"database/sql/driver"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"time"
)

type saveOperation struct {
	store           *Store
	conn            *sql.Conn
	ctx             context.Context
	owner           string
	key             string
	fingerprint     string
	stage           string
	published       string
	commitAttempted bool
	committed       bool
}

// Save 发布完整素材并在一个事务中创建可读取的 AR 记录。
func (s *Store) Save(ctx context.Context, owner, key string, meta Metadata, stage string, files map[string]Asset) (Record, bool, error) {
	s.lifecycle.RLock()
	defer s.lifecycle.RUnlock()
	if s.closed {
		return Record{}, false, errors.New("store is closed")
	}
	if err := s.validateStage(stage); err != nil {
		return Record{}, false, err
	}
	defer os.RemoveAll(stage)
	if owner == "" || key == "" {
		return Record{}, false, errors.New("owner and key are required")
	}
	if err := ctx.Err(); err != nil {
		return Record{}, false, err
	}
	if err := verifyStage(stage, files); err != nil {
		return Record{}, false, err
	}
	opCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), operationTimeout)
	defer cancel()
	conn, err := s.db.Conn(opCtx)
	if err != nil {
		return Record{}, false, err
	}
	op := saveOperation{store: s, conn: conn, ctx: opCtx, owner: owner, key: key, stage: stage, fingerprint: fingerprint(meta, files)}
	defer conn.Close()
	if err := op.begin(); err != nil {
		return Record{}, false, err
	}
	defer op.finish()
	record, found, err := op.existing()
	if err != nil || found {
		return record, false, err
	}
	return op.publish(meta, files)
}

func (op *saveOperation) begin() error {
	_, err := op.conn.ExecContext(op.ctx, "BEGIN IMMEDIATE")
	if err == nil {
		err = op.store.inject("after_begin")
	}
	if err != nil {
		op.finish()
	}
	return err
}

func fingerprint(meta Metadata, files map[string]Asset) string {
	fields := []any{"se001-v1", files["cover"].SHA256, files["video"].SHA256, files["target"].SHA256, meta.Width, meta.Height, meta.EngineVersion, meta.TargetFormatVersion}
	bytes, _ := json.Marshal(fields)
	hash := sha256.Sum256(bytes)
	return hex.EncodeToString(hash[:])
}

func (op *saveOperation) existing() (Record, bool, error) {
	var id, actual string
	err := op.conn.QueryRowContext(op.ctx, "SELECT id,request_fingerprint FROM records WHERE owner_id=? AND idempotency_key=?", op.owner, op.key).Scan(&id, &actual)
	if errors.Is(err, sql.ErrNoRows) {
		return Record{}, false, nil
	}
	if err != nil {
		return Record{}, false, err
	}
	if actual != op.fingerprint {
		return Record{}, true, ErrConflict
	}
	record, err := queryRecord(op.ctx, op.conn, op.owner, id)
	return record, true, err
}

func (op *saveOperation) publish(meta Metadata, files map[string]Asset) (Record, bool, error) {
	id, err := randomID()
	if err != nil {
		return Record{}, false, err
	}
	record := Record{ID: id, Metadata: meta, CreatedAt: time.Now().UTC().Truncate(time.Millisecond)}
	op.published = filepath.Join(op.store.root, "records", id)
	if err := os.Rename(op.stage, op.published); err != nil {
		op.published = ""
		return Record{}, false, err
	}
	if err := op.syncPublished(); err != nil {
		return Record{}, false, err
	}
	if err := op.store.inject("after_rename"); err != nil {
		return Record{}, false, err
	}
	if err := op.insert(record, files); err != nil {
		return Record{}, false, err
	}
	if err := op.store.inject("before_commit"); err != nil {
		return Record{}, false, err
	}
	if err := op.ctx.Err(); err != nil {
		return Record{}, false, err
	}
	op.commitAttempted = true
	if _, err := op.conn.ExecContext(context.Background(), "COMMIT"); err != nil {
		return Record{}, false, err
	}
	if err := op.store.inject("after_commit"); err != nil {
		return Record{}, false, err
	}
	op.committed = true
	return record, true, nil
}

func (op *saveOperation) syncPublished() error {
	if err := syncDirectory(filepath.Join(op.store.root, "records")); err != nil {
		return err
	}
	return syncDirectory(filepath.Join(op.store.root, "staging"))
}

func (op *saveOperation) insert(record Record, files map[string]Asset) error {
	query := `INSERT INTO records(id,owner_id,idempotency_key,request_fingerprint,width,height,engine_version,target_format_version,created_at_ms) VALUES(?,?,?,?,?,?,?,?,?)`
	_, err := op.conn.ExecContext(op.ctx, query, record.ID, op.owner, op.key, op.fingerprint, record.Width, record.Height, record.EngineVersion, record.TargetFormatVersion, record.CreatedAt.UnixMilli())
	if err != nil {
		return err
	}
	for _, role := range mediaRoles {
		asset := files[role.name]
		path := filepath.ToSlash(filepath.Join("records", record.ID, role.filename))
		_, err := op.conn.ExecContext(op.ctx, "INSERT INTO record_files VALUES(?,?,?,?,?,?)", record.ID, role.name, path, asset.Size, asset.SHA256, role.contentType)
		if err != nil {
			return err
		}
	}
	return nil
}

func (op *saveOperation) finish() {
	if op.committed {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), rollbackTimeout)
	defer cancel()
	err := op.store.inject("before_rollback")
	if err == nil {
		_, err = op.conn.ExecContext(ctx, "ROLLBACK")
	}
	if err != nil {
		_ = op.conn.Raw(func(any) error { return driver.ErrBadConn })
		return
	}
	// 仅回收本次创建且从未尝试提交的目录。
	if !op.commitAttempted && op.published != "" {
		_ = os.RemoveAll(op.published)
	}
}

func (s *Store) inject(point string) error {
	if s.fault != nil {
		return s.fault(point)
	}
	return nil
}
