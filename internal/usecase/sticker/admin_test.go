package sticker

import (
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"image"
	"image/color"
	"image/png"
	"os"
	"testing"

	"kvmm/internal/domain"
	"kvmm/internal/storage"
)

type fakeRepo struct {
	fail  bool
	paths []string
	cover int
}

func (r *fakeRepo) CreatePack(_ context.Context, name string, paths []string, cover int) (domain.StickerPack, error) {
	r.paths = paths
	r.cover = cover
	if r.fail {
		return domain.StickerPack{}, errors.New("database failure")
	}
	return domain.StickerPack{Name: name}, nil
}
func testPNG(t *testing.T) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 2, 2))
	img.Set(0, 0, color.RGBA{255, 0, 0, 255})
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}
func TestCreatePackValidatesAndCleansUp(t *testing.T) {
	dir := t.TempDir()
	repo := &fakeRepo{}
	admin := NewAdmin(repo, storage.StickerDirectory(dir))
	data := testPNG(t)
	if _, err := admin.Create(context.Background(), "пак", [][]byte{data}, 0); !errors.Is(err, ErrInvalidPack) {
		t.Fatalf("invalid count: %v", err)
	}
	if _, err := admin.Create(context.Background(), "пак", [][]byte{data, []byte("<svg/>"), data}, 0); !errors.Is(err, ErrInvalidPack) {
		t.Fatalf("invalid format: %v", err)
	}
	repo.fail = true
	if _, err := admin.Create(context.Background(), "пак", [][]byte{data, data, data}, 1); err == nil {
		t.Fatal("database failure ignored")
	}
	entries, err := os.ReadDir(dir + "/stickers")
	if err != nil || len(entries) != 0 {
		t.Fatalf("files left after failure: %v %v", entries, err)
	}
	repo.fail = false
	pack, err := admin.Create(context.Background(), "  пак  ", [][]byte{data, data, data}, 1)
	if err != nil {
		t.Fatal(err)
	}
	if pack.Name != "пак" || len(repo.paths) != 3 || repo.cover != 1 {
		t.Fatalf("pack=%+v paths=%v cover=%d", pack, repo.paths, repo.cover)
	}
	entries, err = os.ReadDir(dir + "/stickers")
	if err != nil || len(entries) != 1 {
		t.Fatalf("saved files: %v %v", entries, err)
	}
}

func TestValidateWebP(t *testing.T) {
	for _, fixture := range []string{
		"UklGRjwAAABXRUJQVlA4IDAAAAAQAgCdASoDAAMAAUAmJaACdLoB+AH4AAPIAP7vUS/+0shCuv+g1/9NFGFMfbQAAAA=",
		"UklGRh4AAABXRUJQVlA4TBEAAAAvAoAAAAdQt1KUu/+BiOh/AAA=",
		"UklGRmAAAABXRUJQVlA4WAoAAAAQAAAAAgAAAgAAQUxQSAoAAAABB1CyiAhERP8DVlA4IDAAAAAQAgCdASoDAAMAAUAmJaACdLoB+AH4AAPIAP7vUS/+0shCuv+g1/9NFGFMfbQAAAA=",
	} {
		data, err := base64.StdEncoding.DecodeString(fixture)
		if err != nil {
			t.Fatal(err)
		}
		if ext, err := validateImage(data); err != nil || ext != ".webp" {
			t.Fatalf("valid WebP rejected: %q %v", ext, err)
		}
		if _, err := validateImage(data[:len(data)-1]); !errors.Is(err, ErrInvalidPack) {
			t.Fatalf("truncated WebP accepted: %v", err)
		}
	}
}
