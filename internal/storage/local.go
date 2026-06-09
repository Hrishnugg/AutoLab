package storage

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// Sentinel errors for artifact URI resolution. HTTP handlers classify failures
// with errors.Is instead of matching error text.
var (
	ErrUnsupportedScheme   = errors.New("unsupported artifact scheme")
	ErrArtifactPathMissing = errors.New("artifact path missing")
	ErrArtifactEscapesRoot = errors.New("artifact path escapes configured root")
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

	return FileURIFromPath(targetPath), nil
}

func (s *LocalStore) Root() (string, error) {
	return filepath.Abs(s.root)
}

func (s *LocalStore) ReadURI(ctx context.Context, storageURI string) ([]byte, string, error) {
	if err := ctx.Err(); err != nil {
		return nil, "", err
	}

	resolvedPath, err := s.resolveURI(storageURI)
	if err != nil {
		return nil, "", err
	}

	data, err := os.ReadFile(resolvedPath)
	if err != nil {
		return nil, "", fmt.Errorf("read artifact: %w", err)
	}

	return data, resolvedPath, nil
}

func (s *LocalStore) resolveURI(storageURI string) (string, error) {
	root, err := s.Root()
	if err != nil {
		return "", fmt.Errorf("resolve artifacts root: %w", err)
	}
	resolvedRoot, err := filepath.EvalSymlinks(root)
	if err == nil {
		root = resolvedRoot
	} else if !os.IsNotExist(err) {
		return "", fmt.Errorf("resolve artifacts root symlinks: %w", err)
	}

	targetPath, err := PathFromFileURI(storageURI)
	if err != nil {
		return "", err
	}

	targetPath = filepath.Clean(targetPath)
	if targetPath == "." || targetPath == "" {
		return "", ErrArtifactPathMissing
	}

	resolvedTarget, err := filepath.EvalSymlinks(targetPath)
	if err != nil {
		if !os.IsNotExist(err) {
			return "", fmt.Errorf("resolve artifact path: %w", err)
		}
		resolvedTarget = targetPath
	}

	rel, err := filepath.Rel(root, resolvedTarget)
	if err != nil {
		// A path that cannot even be expressed relative to the root (e.g. a
		// different drive or rootless path on Windows) is by definition
		// outside the configured root.
		return "", fmt.Errorf("%w: %v", ErrArtifactEscapesRoot, err)
	}
	if rel == ".." || strings.HasPrefix(rel, ".."+string(os.PathSeparator)) {
		return "", ErrArtifactEscapesRoot
	}

	return resolvedTarget, nil
}
