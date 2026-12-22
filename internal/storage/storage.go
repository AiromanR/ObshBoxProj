package storage

import (
	"context"
	"io"
)

type FileStorage interface {
	SaveImage(ctx context.Context, r io.Reader, declaredSize int64) (relPath string, err error)
	Delete(ctx context.Context, relPath string) error
}