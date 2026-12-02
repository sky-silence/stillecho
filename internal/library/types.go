package library

import (
	"database/sql"
	"errors"
	"os"
	"sync"
	"time"
)

var (
	ErrConflict         = errors.New("idempotency conflict")
	ErrNotFound         = errors.New("record not found")
	ErrMediaUnavailable = errors.New("media unavailable")
)

const (
	schemaVersion    = 1
	fileMode         = 0600
	directoryMode    = 0700
	idBytes          = 16
	operationTimeout = 30 * time.Second
	rollbackTimeout  = 5 * time.Second
	maxConnections   = 4
)

type Metadata struct {
	Width               int    `json:"width"`
	Height              int    `json:"height"`
	EngineVersion       string `json:"engineVersion"`
	TargetFormatVersion int    `json:"targetFormatVersion"`
}

type Record struct {
	ID string `json:"id"`
	Metadata
	CreatedAt    time.Time  `json:"createdAt"`
	RegisteredAt *time.Time `json:"registeredAt"`
}

type Asset struct {
	Size   int64
	SHA256 string
}

type Media struct {
	Path string
	Size int64
}

type Store struct {
	root      string
	db        *sql.DB
	lock      *os.File
	lifecycle sync.RWMutex
	closed    bool
	// 故障钩子仅供包内测试注入事务边界错误。
	fault func(string) error
}

type mediaRole struct {
	name        string
	filename    string
	contentType string
}

var mediaRoles = []mediaRole{
	{"cover", "cover.jpg", "image/jpeg"},
	{"video", "video.mp4", "video/mp4"},
	{"target", "target.mind", "application/octet-stream"},
}
