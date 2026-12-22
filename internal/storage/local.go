package storage

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"io/fs"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"
)

var (
	ErrTooLarge = errors.New("размер файла превышает допустимый лимит")
	ErrUnsupportedFormat = errors.New("поддерживаются только изображения JPEG и PNG")
	ErrUnsafePath = errors.New("недопустимый путь файла")
)

type LocalStorage struct {
	rootDir       string
	maxUploadSize int64
}

func NewLocalStorage(rootDir string, maxUploadSize int64) (*LocalStorage, error) {
	abs, err := filepath.Abs(rootDir)
	if err != nil {
		return nil, err
	} //0o750 права доступа в восьмиричной записи
	if err := os.MkdirAll(abs, 0o750); err != nil {
		return nil, fmt.Errorf("создание каталога uploads: %w", err)
	}
	return &LocalStorage{rootDir: abs, maxUploadSize: maxUploadSize}, nil
}

func (s *LocalStorage) SaveImage(ctx context.Context, r io.Reader, declaredSize int64) (string, error) {
	if declaredSize > s.maxUploadSize {
		return "", fmt.Errorf("%w: максимум %d МБ", ErrTooLarge, s.maxUploadSize/(1024*1024))
	}

	data, err := io.ReadAll(io.LimitReader(r, s.maxUploadSize+1))
	if err != nil {
		return "", fmt.Errorf("чтение файла: %w", err)
	}
	if int64(len(data)) > s.maxUploadSize {
		return "", fmt.Errorf("%w: максимум %d МБ", ErrTooLarge, s.maxUploadSize/(1024*1024))
	}
	if err := ctx.Err(); err != nil {
		return "", err
	}

	ext, err := detectImageFormat(data)
	if err != nil {
		return "", err
	}
	if _, _, err := image.DecodeConfig(bytes.NewReader(data)); err != nil {
		return "", fmt.Errorf("%w: повреждённое изображение", ErrUnsupportedFormat)
	}

	rnd := make([]byte, 16)
	if _, err := rand.Read(rnd); err != nil {
		return "", fmt.Errorf("генерация имени файла: %w", err)
	}
	now := time.Now()
	relSlash := path.Join("/uploads", now.Format("2006"), now.Format("01"), hex.EncodeToString(rnd)+ext)

	target, err := s.resolve(relSlash)
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(filepath.Dir(target), 0o750); err != nil {
		return "", fmt.Errorf("создание подкаталога загрузки: %w", err)
	}

	//O_EXCL исключает перезапись при маловероятном совпадении случайного имени.
	f, err := os.OpenFile(target, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o640)
	if err != nil {
		return "", fmt.Errorf("запись файла: %w", err)
	}
	defer f.Close()
	if _, err := f.Write(data); err != nil {
		_ = os.Remove(target)
		return "", fmt.Errorf("сохранение файла: %w", err)
	}
	return relSlash, nil
}

func (s *LocalStorage) Delete(_ context.Context, relPath string) error {
	if relPath == "" {
		return nil
	}
	target, err := s.resolve(relPath)
	if err != nil {
		return err
	}
	if err := os.Remove(target); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("удаление файла: %w", err)
	}
	return nil
}

func (s *LocalStorage) resolve(relPath string) (string, error) {
	if !strings.HasPrefix(relPath, "/uploads/") {
		return "", ErrUnsafePath
	}
	cleaned := path.Clean(relPath)
	if !strings.HasPrefix(cleaned, "/uploads/") || strings.Contains(cleaned, "..") {
		return "", ErrUnsafePath
	}
	rel := strings.TrimPrefix(cleaned, "/uploads/")
	if rel == "" || strings.HasPrefix(rel, "/") {
		return "", ErrUnsafePath
	}
	target := filepath.Join(s.rootDir, filepath.FromSlash(rel))
	rootWithSep := s.rootDir + string(filepath.Separator)
	if !strings.HasPrefix(target, rootWithSep) {
		return "", ErrUnsafePath
	}
	return target, nil
}

func detectImageFormat(head []byte) (string, error) {
	if len(head) == 0 {
		return "", ErrUnsupportedFormat
	}
	mime := http.DetectContentType(head)
	switch {
	case strings.HasPrefix(mime, "image/jpeg"):
		return ".jpg", nil
	case strings.HasPrefix(mime, "image/png"):
		return ".png", nil
	default:
		return "", ErrUnsupportedFormat
	}
}