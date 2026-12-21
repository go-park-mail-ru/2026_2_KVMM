package sticker

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"image/png"
	"kvmm/internal/domain"
	"kvmm/internal/repository"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"
)

var ErrInvalidPack = errors.New("invalid sticker pack")

type packRepository interface {
	CreatePack(context.Context, string, []string, int) (domain.StickerPack, error)
}
type Admin struct {
	repo packRepository
	dir  string
}

func NewAdmin(repo packRepository, dir string) *Admin { return &Admin{repo: repo, dir: dir} }

// Create проверяет изображения и публикует стикерпак после сохранения файлов.
func (a *Admin) Create(ctx context.Context, name string, files [][]byte, cover int) (domain.StickerPack, error) {
	name = strings.TrimSpace(name)
	if name == "" || utf8.RuneCountInString(name) > 100 || len(files) < 3 || len(files) > 30 || cover < 0 || cover >= len(files) {
		return domain.StickerPack{}, ErrInvalidPack
	}
	total := 0
	for _, file := range files {
		total += len(file)
	}
	if total > 16<<20 {
		return domain.StickerPack{}, ErrInvalidPack
	}
	extensions := make([]string, len(files))
	for i, file := range files {
		ext, err := validateImage(file)
		if err != nil {
			return domain.StickerPack{}, err
		}
		extensions[i] = ext
	}
	var random [16]byte
	if _, err := rand.Read(random[:]); err != nil {
		return domain.StickerPack{}, err
	}
	key := hex.EncodeToString(random[:])
	root := filepath.Join(a.dir, "stickers")
	if err := os.MkdirAll(root, 0755); err != nil {
		return domain.StickerPack{}, err
	}
	temp, err := os.MkdirTemp(root, ".upload-")
	if err != nil {
		return domain.StickerPack{}, err
	}
	defer os.RemoveAll(temp)
	paths := make([]string, len(files))
	for i, data := range files {
		name := fmt.Sprintf("%02d%s", i, extensions[i])
		if err = os.WriteFile(filepath.Join(temp, name), data, 0644); err != nil {
			return domain.StickerPack{}, err
		}
		paths[i] = "/api/media/stickers/" + key + "/" + name
	}
	final := filepath.Join(root, key)
	if err = os.Rename(temp, final); err != nil {
		return domain.StickerPack{}, err
	}
	keep := false
	defer func() {
		if !keep {
			_ = os.RemoveAll(final)
		}
	}()
	pack, err := a.repo.CreatePack(ctx, name, paths, cover)
	if err != nil {
		if errors.Is(err, repository.ErrStickerCommitUncertain) {
			keep = true
		}
		return domain.StickerPack{}, err
	}
	keep = true
	return pack, nil
}

// validateImage ограничивает размер и допускает только PNG и WebP без активного содержимого.
func validateImage(data []byte) (string, error) {
	if len(data) == 0 || len(data) > 1<<20 {
		return "", ErrInvalidPack
	}
	if bytes.HasPrefix(data, []byte("\x89PNG\r\n\x1a\n")) {
		cfg, err := png.DecodeConfig(bytes.NewReader(data))
		if err != nil || cfg.Width < 1 || cfg.Height < 1 || cfg.Width > 1024 || cfg.Height > 1024 {
			return "", ErrInvalidPack
		}
		if _, err = png.Decode(bytes.NewReader(data)); err != nil {
			return "", ErrInvalidPack
		}
		return ".png", nil
	}
	if len(data) < 30 || string(data[:4]) != "RIFF" || string(data[8:12]) != "WEBP" || int(binary.LittleEndian.Uint32(data[4:8]))+8 != len(data) {
		return "", ErrInvalidPack
	}
	// Проверяем границы RIFF-блоков и наличие данных изображения.
	hasImage := false
	for pos := 12; pos < len(data); {
		if pos+8 > len(data) {
			return "", ErrInvalidPack
		}
		size := int(binary.LittleEndian.Uint32(data[pos+4 : pos+8]))
		end := pos + 8 + size
		if end > len(data) {
			return "", ErrInvalidPack
		}
		kind := string(data[pos : pos+4])
		if (kind == "VP8 " || kind == "VP8L" || kind == "ANMF") && size > 5 {
			hasImage = true
		}
		pos = end + (size & 1)
		if pos > len(data) {
			return "", ErrInvalidPack
		}
	}
	if !hasImage {
		return "", ErrInvalidPack
	}
	firstChunkSize := binary.LittleEndian.Uint32(data[16:20])
	switch string(data[12:16]) {
	case "VP8X":
		if firstChunkSize != 10 {
			return "", ErrInvalidPack
		}
	case "VP8 ":
		if firstChunkSize < 10 {
			return "", ErrInvalidPack
		}
	case "VP8L":
		if firstChunkSize < 5 {
			return "", ErrInvalidPack
		}
	}
	var w, h uint32
	switch string(data[12:16]) {
	case "VP8X":
		w = 1 + uint32(data[24]) + (uint32(data[25]) << 8) + (uint32(data[26]) << 16)
		h = 1 + uint32(data[27]) + (uint32(data[28]) << 8) + (uint32(data[29]) << 16)
	case "VP8 ":
		if len(data) < 30 || !bytes.Equal(data[23:26], []byte{0x9d, 0x01, 0x2a}) {
			return "", ErrInvalidPack
		}
		w = uint32(binary.LittleEndian.Uint16(data[26:28]) & 0x3fff)
		h = uint32(binary.LittleEndian.Uint16(data[28:30]) & 0x3fff)
	case "VP8L":
		if data[20] != 0x2f {
			return "", ErrInvalidPack
		}
		bits := binary.LittleEndian.Uint32(data[21:25])
		w = 1 + (bits & 0x3fff)
		h = 1 + ((bits >> 14) & 0x3fff)
	default:
		return "", ErrInvalidPack
	}
	if w < 1 || h < 1 || w > 1024 || h > 1024 {
		return "", ErrInvalidPack
	}
	return ".webp", nil
}
