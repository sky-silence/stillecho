package library

import (
	"context"
	"database/sql"
	"errors"
	"os"
	"path/filepath"
	"time"
)

const recordColumns = "id,width,height,engine_version,target_format_version,created_at_ms,registered_at_ms"

type queryer interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}

type scanner interface{ Scan(...any) error }

func scanRecord(row scanner) (Record, error) {
	var record Record
	var created int64
	var registered sql.NullInt64
	err := row.Scan(&record.ID, &record.Width, &record.Height, &record.EngineVersion, &record.TargetFormatVersion, &created, &registered)
	if errors.Is(err, sql.ErrNoRows) {
		return Record{}, ErrNotFound
	}
	if err != nil {
		return Record{}, err
	}
	record.CreatedAt = time.UnixMilli(created).UTC()
	if registered.Valid {
		timestamp := time.UnixMilli(registered.Int64).UTC()
		record.RegisteredAt = &timestamp
	}
	return record, nil
}

func queryRecord(ctx context.Context, db queryer, owner, id string) (Record, error) {
	return scanRecord(db.QueryRowContext(ctx, "SELECT "+recordColumns+" FROM records WHERE owner_id=? AND id=?", owner, id))
}

// Get 返回当前成员拥有的记录。
func (s *Store) Get(ctx context.Context, owner, id string) (Record, error) {
	s.lifecycle.RLock()
	defer s.lifecycle.RUnlock()
	return queryRecord(ctx, s.db, owner, id)
}

// List 按创建时间倒序返回当前成员的记录。
func (s *Store) List(ctx context.Context, owner string) ([]Record, error) {
	s.lifecycle.RLock()
	defer s.lifecycle.RUnlock()
	rows, err := s.db.QueryContext(ctx, "SELECT "+recordColumns+" FROM records WHERE owner_id=? ORDER BY created_at_ms DESC,id DESC", owner)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	records := make([]Record, 0)
	for rows.Next() {
		record, err := scanRecord(rows)
		if err != nil {
			return nil, err
		}
		records = append(records, record)
	}
	return records, rows.Err()
}

// Register 只写入首次打印登记时间。
func (s *Store) Register(ctx context.Context, owner, id string) (Record, error) {
	s.lifecycle.RLock()
	defer s.lifecycle.RUnlock()
	query := "UPDATE records SET registered_at_ms=COALESCE(registered_at_ms,?) WHERE owner_id=? AND id=? RETURNING " + recordColumns
	return scanRecord(s.db.QueryRowContext(ctx, query, time.Now().UTC().UnixMilli(), owner, id))
}

// Media 完成归属与文件检查后返回媒体描述，调用方可以释放数据库后发流。
func (s *Store) Media(ctx context.Context, owner, id, role string) (Media, error) {
	s.lifecycle.RLock()
	defer s.lifecycle.RUnlock()
	var relative string
	var media Media
	query := "SELECT f.relative_path,f.size_bytes FROM record_files f JOIN records r ON r.id=f.record_id WHERE r.owner_id=? AND r.id=? AND f.role=?"
	err := s.db.QueryRowContext(ctx, query, owner, id, role).Scan(&relative, &media.Size)
	if errors.Is(err, sql.ErrNoRows) {
		return Media{}, ErrNotFound
	}
	if err != nil {
		return Media{}, err
	}
	if !validMediaPath(id, role, relative) {
		return Media{}, ErrMediaUnavailable
	}
	directory, err := os.Lstat(filepath.Join(s.root, "records", id))
	if err != nil || !directory.IsDir() {
		return Media{}, ErrMediaUnavailable
	}
	media.Path = filepath.Join(s.root, filepath.FromSlash(relative))
	info, err := os.Lstat(media.Path)
	if err != nil || !info.Mode().IsRegular() || info.Size() != media.Size {
		return Media{}, ErrMediaUnavailable
	}
	return media, nil
}

func validMediaPath(id, role, relative string) bool {
	if !validID(id) {
		return false
	}
	for _, candidate := range mediaRoles {
		if candidate.name == role {
			return relative == "records/"+id+"/"+candidate.filename
		}
	}
	return false
}
