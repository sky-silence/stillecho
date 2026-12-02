package httpapi

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"image/jpeg"
	"io"
	"mime"
	"mime/multipart"
	"net/http"
	"os"
	"path/filepath"

	"stillecho/internal/library"
)

const (
	mebibyte       = 1 << 20
	maxBody        = 149 * mebibyte
	maxMetadata    = 4 << 10
	maxKeyLength   = 128
	maxImagePixels = 50_000_000
	maxTargetEdge  = 1024
	maxFtyp        = 64 << 10
	engineVersion  = "1.2.5"
	targetFormat   = 2
)

type fileSpec struct {
	name, contentType, invalidCode string
	limit                          int64
}

var uploadFiles = map[string]fileSpec{
	"cover":  {"cover.jpg", "image/jpeg", "INVALID_COVER", 16 * mebibyte},
	"video":  {"video.mp4", "video/mp4", "INVALID_VIDEO", 128 * mebibyte},
	"target": {"target.mind", "application/octet-stream", "INVALID_MIND", 4 * mebibyte},
}

type uploadError struct {
	status  int
	code    string
	message string
}

func (e *uploadError) Error() string { return e.message }

var (
	errBadUpload = &uploadError{400, "INVALID_REQUEST", "请选择一份封面、视频和识别目标。"}
	errTooLarge  = &uploadError{413, "PAYLOAD_TOO_LARGE", "素材超出本机验证的文件大小限制。"}
	errBadTarget = &uploadError{422, "INVALID_MIND", "识别目标无法读取，请重新准备。"}
)

func (s *server) create(w http.ResponseWriter, r *http.Request) {
	key := r.Header.Values("Idempotency-Key")
	if len(key) != 1 || !validKey(key[0]) {
		writeError(w, 400, "INVALID_REQUEST", "缺少有效的提交标识。")
		return
	}
	reader, err := uploadReader(w, r)
	if err != nil {
		writeUploadError(w, err)
		return
	}
	stage, err := s.store.NewStage()
	if err != nil {
		writeStoreError(w, err)
		return
	}
	defer func() {
		if err := os.RemoveAll(stage); err != nil && s.options.Logger != nil {
			s.options.Logger.Print("上传暂存清理失败")
		}
	}()
	meta, files, err := readUpload(reader, stage)
	if err == nil {
		_, bodyErr := io.Copy(io.Discard, r.Body)
		if bodyErr != nil {
			err = malformedUpload(bodyErr)
		}
	}
	if err == nil {
		err = s.checkTarget(stage, meta)
	}
	if err != nil {
		writeUploadError(w, err)
		return
	}
	record, created, err := s.store.Save(r.Context(), s.owner(r), key[0], meta, stage, files)
	if err != nil {
		writeStoreError(w, err)
		return
	}
	status := http.StatusOK
	if created {
		status = http.StatusCreated
	}
	writeJSON(w, status, toJSON(record))
}

func uploadReader(w http.ResponseWriter, r *http.Request) (*multipart.Reader, error) {
	if r.ContentLength > maxBody {
		return nil, errTooLarge
	}
	mediaType, params, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || mediaType != "multipart/form-data" || params["boundary"] == "" {
		return nil, errBadUpload
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxBody)
	return multipart.NewReader(r.Body, params["boundary"]), nil
}

func validKey(key string) bool {
	if len(key) == 0 || len(key) > maxKeyLength {
		return false
	}
	for _, char := range key {
		if char < '!' || char > '~' {
			return false
		}
	}
	return true
}

func readUpload(reader *multipart.Reader, stage string) (library.Metadata, map[string]library.Asset, error) {
	var meta library.Metadata
	files := make(map[string]library.Asset, len(uploadFiles))
	metadataSeen := false
	for {
		part, err := reader.NextRawPart()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return meta, nil, malformedUpload(err)
		}
		name := part.FormName()
		if name == "metadata" && !metadataSeen {
			metadataSeen = true
			meta, err = readMetadata(part)
		} else if spec, ok := uploadFiles[name]; ok && files[name].Size == 0 {
			files[name], err = stageFile(part, spec, stage)
		} else {
			err = errBadUpload
		}
		if err != nil {
			return meta, nil, err
		}
		_ = part.Close()
	}
	if !metadataSeen || len(files) != len(uploadFiles) {
		return meta, nil, errBadUpload
	}
	return meta, files, nil
}

func malformedUpload(err error) error {
	var limit *http.MaxBytesError
	if errors.As(err, &limit) || errors.Is(err, multipart.ErrMessageTooLarge) {
		return errTooLarge
	}
	return errBadUpload
}

func readMetadata(r io.Reader) (library.Metadata, error) {
	var meta library.Metadata
	data, err := io.ReadAll(io.LimitReader(r, maxMetadata+1))
	if err != nil {
		return meta, malformedUpload(err)
	}
	if len(data) > maxMetadata {
		return meta, errTooLarge
	}
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&meta); err != nil || !errors.Is(decoder.Decode(new(any)), io.EOF) {
		return meta, errBadUpload
	}
	if meta.Width < 1 || meta.Height < 1 || meta.Width > maxTargetEdge || meta.Height > maxTargetEdge ||
		meta.EngineVersion != engineVersion || meta.TargetFormatVersion != targetFormat {
		return meta, errBadTarget
	}
	return meta, nil
}

func stageFile(part io.Reader, spec fileSpec, stage string) (library.Asset, error) {
	file, err := os.OpenFile(filepath.Join(stage, spec.name), os.O_CREATE|os.O_EXCL|os.O_RDWR, 0600)
	if err != nil {
		return library.Asset{}, err
	}
	defer file.Close()
	hash := sha256.New()
	size, err := io.Copy(io.MultiWriter(file, hash), io.LimitReader(part, spec.limit+1))
	if err != nil {
		var failure *os.PathError
		if errors.As(err, &failure) {
			return library.Asset{}, err
		}
		return library.Asset{}, malformedUpload(err)
	}
	if size > spec.limit {
		return library.Asset{}, errTooLarge
	}
	if _, err = file.Seek(0, io.SeekStart); err != nil {
		return library.Asset{}, err
	}
	if size == 0 || !validFile(file, spec, size) {
		return library.Asset{}, &uploadError{422, spec.invalidCode, "素材格式无效，请重新选择。"}
	}
	return library.Asset{Size: size, SHA256: hex.EncodeToString(hash.Sum(nil))}, file.Close()
}

func validFile(file io.Reader, spec fileSpec, size int64) bool {
	switch spec.contentType {
	case "image/jpeg":
		config, err := jpeg.DecodeConfig(file)
		return err == nil && config.Width > 0 && config.Height > 0 && int64(config.Width)*int64(config.Height) <= maxImagePixels
	case "video/mp4":
		return validMP4(file, size)
	default:
		return true
	}
}

func validMP4(r io.Reader, size int64) bool {
	var header [8]byte
	if _, err := io.ReadFull(r, header[:]); err != nil || string(header[4:]) != "ftyp" {
		return false
	}
	length := int64(binary.BigEndian.Uint32(header[:4]))
	if length < 16 || length > maxFtyp || length > size || length%4 != 0 {
		return false
	}
	brands := make([]byte, length-8)
	if _, err := io.ReadFull(r, brands); err != nil {
		return false
	}
	for index := 0; index < len(brands); index += 4 {
		if index == 4 {
			continue
		}
		switch string(brands[index : index+4]) {
		case "isom", "iso2", "mp41", "mp42", "avc1", "M4V ":
			return true
		}
	}
	return false
}

func (s *server) checkTarget(stage string, meta library.Metadata) error {
	data, err := os.ReadFile(filepath.Join(stage, uploadFiles["target"].name))
	if err != nil {
		return err
	}
	if s.validate(data, meta.Width, meta.Height) != nil {
		return errBadTarget
	}
	return nil
}

func writeUploadError(w http.ResponseWriter, err error) {
	var failure *uploadError
	if errors.As(err, &failure) {
		writeError(w, failure.status, failure.code, failure.message)
		return
	}
	writeStoreError(w, err)
}
