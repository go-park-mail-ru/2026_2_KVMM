package storage

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
)

type StickerDirectory string

// SavePack publishes the directory atomically and supplies a rollback for failed metadata writes.
func (dir StickerDirectory) SavePack(files [][]byte, extensions []string) ([]string, func(), error) {
	if len(files) != len(extensions) {
		return nil, nil, fmt.Errorf("missing sticker extensions")
	}
	for _, ext := range extensions {
		if ext != ".png" && ext != ".webp" {
			return nil, nil, fmt.Errorf("invalid sticker extension")
		}
	}
	var random [16]byte
	if _, err := rand.Read(random[:]); err != nil {
		return nil, nil, err
	}
	key := hex.EncodeToString(random[:])
	root := filepath.Join(string(dir), "stickers")
	if err := os.MkdirAll(root, 0755); err != nil {
		return nil, nil, err
	}
	temp, err := os.MkdirTemp(root, ".upload-")
	if err != nil {
		return nil, nil, err
	}
	defer os.RemoveAll(temp)
	paths := make([]string, len(files))
	for i, data := range files {
		name := fmt.Sprintf("%02d%s", i, extensions[i])
		if err = os.WriteFile(filepath.Join(temp, name), data, 0644); err != nil {
			return nil, nil, err
		}
		paths[i] = "/api/media/stickers/" + key + "/" + name
	}
	final := filepath.Join(root, key)
	if err = os.Rename(temp, final); err != nil {
		return nil, nil, err
	}
	return paths, func() { _ = os.RemoveAll(final) }, nil
}
