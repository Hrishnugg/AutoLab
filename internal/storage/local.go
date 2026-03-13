package storage

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
)

type LocalStore struct {
	root string
}

func NewLocalStore(root string) *LocalStore {
	return &LocalStore{root: root}
}

func (s *LocalStore) Save(ctx context.Context, relativePath string, data []byte) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}

	absoluteRoot, err := filepath.Abs(s.root)
	if err != nil {
		return "", fmt.Errorf("resolve artifacts root: %w", err)
	}

	targetPath := filepath.Join(absoluteRoot, relativePath)
	if err := os.MkdirAll(filepath.Dir(targetPath), 0o755); err != nil {
		return "", fmt.Errorf("create artifact directory: %w", err)
	}

	tmpPath := targetPath + ".tmp"
	if err := os.WriteFile(tmpPath, data, 0o644); err != nil {
		return "", fmt.Errorf("write temp artifact: %w", err)
	}
	if err := os.Rename(tmpPath, targetPath); err != nil {
		return "", fmt.Errorf("move artifact into place: %w", err)
	}

	return "file://" + targetPath, nil
}
