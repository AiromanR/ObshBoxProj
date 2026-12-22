package storage

import (
	"bytes"
	"context"
	"errors"
	"image"
	"image/color"
	"image/jpeg"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLocalStorageSaveValidateAndDelete(t *testing.T) {
	dir := t.TempDir()
	st, err := NewLocalStorage(dir, 2<<20)
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()

	img := image.NewRGBA(image.Rect(0, 0, 32, 32))
	for y := 0; y < 32; y++ {
		for x := 0; x < 32; x++ {
			img.Set(x, y, color.RGBA{30, 90, 200, 255})
		}
	}
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, img, nil); err != nil {
		t.Fatal(err)
	}

	original := append([]byte(nil), buf.Bytes()...)
	rel, err := st.SaveImage(ctx, &buf, int64(buf.Len()))
	if err != nil {
		t.Fatalf("SaveImage: %v", err)
	}
	if !strings.HasPrefix(rel, "/uploads/") || !strings.HasSuffix(rel, ".jpg") {
		t.Fatalf("unexpected relative path: %s", rel)
	}
	saved, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(strings.TrimPrefix(rel, "/uploads/"))))
	if err != nil {
		t.Fatalf("saved file missing on disk: %v", err)
	}
	if !bytes.Equal(saved, original) {
		t.Fatalf("saved file bytes differ from original: got %d bytes, want %d", len(saved), len(original))
	}
	if _, _, err := image.DecodeConfig(bytes.NewReader(saved)); err != nil {
		t.Fatalf("saved image is not decodable: %v", err)
	}

	if err := st.Delete(ctx, rel); err != nil {
		t.Fatalf("Delete: %v", err)
	}
	if err := st.Delete(ctx, rel); err != nil {
		t.Fatalf("Delete must be idempotent for missing files: %v", err)
	}
}

func TestLocalStorageRejectsDisguisedFileAndTraversal(t *testing.T) {
	st, _ := NewLocalStorage(t.TempDir(), 1024)
	ctx := context.Background()

	if _, err := st.SaveImage(ctx, strings.NewReader("<html>not an image</html>"), 25); !errors.Is(err, ErrUnsupportedFormat) {
		t.Fatalf("expected ErrUnsupportedFormat, got %v", err)
	}
	if _, err := st.SaveImage(ctx, strings.NewReader("GIF89a"), 2000); !errors.Is(err, ErrTooLarge) {
		t.Fatalf("expected ErrTooLarge, got %v", err)
	}
	if err := st.Delete(ctx, "/uploads/../../go.mod"); !errors.Is(err, ErrUnsafePath) {
		t.Fatalf("expected ErrUnsafePath, got %v", err)
	}
}