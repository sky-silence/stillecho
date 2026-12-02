package library

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"log"
	"os"
	"path/filepath"
)

func randomID() (string, error) {
	bytes := make([]byte, idBytes)
	if _, err := rand.Read(bytes); err != nil {
		return "", err
	}
	return hex.EncodeToString(bytes), nil
}

func validID(id string) bool {
	if len(id) != idBytes*2 {
		return false
	}
	for _, char := range id {
		if !(char >= '0' && char <= '9') && !(char >= 'a' && char <= 'f') {
			return false
		}
	}
	return true
}

// NewStage 创建仅属于当前上传尝试的暂存目录。
func (s *Store) NewStage() (string, error) {
	s.lifecycle.RLock()
	defer s.lifecycle.RUnlock()
	if s.closed {
		return "", errors.New("store is closed")
	}
	id, err := randomID()
	if err != nil {
		return "", err
	}
	stage := filepath.Join(s.root, "staging", id)
	if err := os.Mkdir(stage, directoryMode); err != nil {
		return "", err
	}
	return stage, nil
}

func (s *Store) validateStage(stage string) error {
	if !validID(filepath.Base(stage)) || filepath.Dir(stage) != filepath.Join(s.root, "staging") {
		return errors.New("invalid staging path")
	}
	info, err := os.Lstat(stage)
	if err != nil {
		return err
	}
	if !info.IsDir() {
		return errors.New("staging path must be a directory")
	}
	return nil
}

func syncDirectory(path string) error {
	directory, err := os.Open(path)
	if err != nil {
		return err
	}
	defer directory.Close()
	return directory.Sync()
}

func verifyStage(stage string, assets map[string]Asset) error {
	if len(assets) != len(mediaRoles) {
		return errors.New("three media assets are required")
	}
	entries, err := os.ReadDir(stage)
	if err != nil {
		return err
	}
	if len(entries) != len(mediaRoles) {
		return errors.New("unexpected staging contents")
	}
	for _, role := range mediaRoles {
		asset, ok := assets[role.name]
		if !ok || asset.Size <= 0 {
			return errors.New("invalid media metadata")
		}
		if err := verifyFile(filepath.Join(stage, role.filename), asset); err != nil {
			return err
		}
	}
	return syncDirectory(stage)
}

func verifyFile(path string, asset Asset) error {
	info, err := os.Lstat(path)
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() || info.Size() != asset.Size {
		return errors.New("invalid media file")
	}
	file, err := os.OpenFile(path, os.O_RDWR, 0)
	if err != nil {
		return err
	}
	defer file.Close()
	hash := sha256.New()
	if _, err := io.Copy(hash, file); err != nil {
		return err
	}
	if hex.EncodeToString(hash.Sum(nil)) != asset.SHA256 {
		return errors.New("media checksum mismatch")
	}
	return file.Sync()
}

func (s *Store) recoverStaging() error {
	entries, err := os.ReadDir(filepath.Join(s.root, "staging"))
	if err != nil {
		return err
	}
	for _, entry := range entries {
		if entry.IsDir() && validID(entry.Name()) {
			if err := os.RemoveAll(filepath.Join(s.root, "staging", entry.Name())); err != nil {
				return err
			}
		}
	}
	return s.reportUnreferenced()
}

func (s *Store) reportUnreferenced() error {
	entries, err := os.ReadDir(filepath.Join(s.root, "records"))
	if err != nil {
		return err
	}
	for _, entry := range entries {
		if !entry.IsDir() || !validID(entry.Name()) {
			continue
		}
		var count int
		err := s.db.QueryRow("SELECT count(*) FROM records WHERE id=?", entry.Name()).Scan(&count)
		if err != nil {
			return err
		}
		if count == 0 {
			log.Printf("unreferenced record directory retained: %s", entry.Name())
		}
	}
	return nil
}
