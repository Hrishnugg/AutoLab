package workspace

import (
	"bytes"
	"context"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"unicode/utf8"
)

type SnapshotOptions struct {
	MaxTreeEntries int
	MaxFiles       int
	MaxFileBytes   int64
	MaxTotalBytes  int64
}

type Snapshot struct {
	Root           string         `json:"root"`
	Tree           []string       `json:"tree"`
	Files          []SnapshotFile `json:"files"`
	TreeTruncated  bool           `json:"tree_truncated"`
	FilesTruncated bool           `json:"files_truncated"`
	BytesIncluded  int64          `json:"bytes_included"`
	ByteCap        int64          `json:"byte_cap"`
}

type SnapshotFile struct {
	Path          string `json:"path"`
	Excerpt       string `json:"excerpt"`
	BytesTotal    int64  `json:"bytes_total"`
	BytesIncluded int64  `json:"bytes_included"`
	Truncated     bool   `json:"truncated"`
}

func ExportSnapshot(ctx context.Context, researchRoot, workspacePath string, opts SnapshotOptions) (Snapshot, error) {
	researchRoot = strings.TrimSpace(researchRoot)
	workspacePath = strings.TrimSpace(workspacePath)
	if researchRoot == "" {
		return Snapshot{}, fmt.Errorf("research root is required")
	}
	if workspacePath == "" {
		return Snapshot{}, fmt.Errorf("workspace path is required")
	}
	if !filepath.IsAbs(researchRoot) {
		return Snapshot{}, fmt.Errorf("research root must be absolute")
	}
	if !filepath.IsAbs(workspacePath) {
		return Snapshot{}, fmt.Errorf("workspace path must be absolute")
	}

	resolvedRoot, err := filepath.EvalSymlinks(filepath.Clean(researchRoot))
	if err != nil {
		return Snapshot{}, fmt.Errorf("resolve research root: %w", err)
	}
	resolvedWorkspace, err := filepath.EvalSymlinks(filepath.Clean(workspacePath))
	if err != nil {
		return Snapshot{}, fmt.Errorf("resolve workspace path: %w", err)
	}
	rel, err := filepath.Rel(resolvedRoot, resolvedWorkspace)
	if err != nil {
		return Snapshot{}, fmt.Errorf("relativize workspace path: %w", err)
	}
	if rel == ".." || strings.HasPrefix(rel, ".."+string(os.PathSeparator)) {
		return Snapshot{}, fmt.Errorf("workspace path escapes research root")
	}

	opts = normalizeSnapshotOptions(opts)
	treeEntries := make([]string, 0)
	textCandidates := make([]string, 0)

	err = filepath.WalkDir(resolvedWorkspace, func(path string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		if path == resolvedWorkspace {
			return nil
		}

		relPath, err := filepath.Rel(resolvedWorkspace, path)
		if err != nil {
			return err
		}
		relPath = filepath.ToSlash(relPath)

		if d.Type()&os.ModeSymlink != 0 {
			return nil
		}
		if d.IsDir() {
			base := filepath.Base(relPath)
			if base == ".git" || base == ".venv" {
				return fs.SkipDir
			}
			return nil
		}

		treeEntries = append(treeEntries, relPath)
		if looksLikeTextPath(relPath) {
			textCandidates = append(textCandidates, relPath)
		}
		return nil
	})
	if err != nil {
		return Snapshot{}, fmt.Errorf("walk workspace snapshot: %w", err)
	}

	sort.Strings(treeEntries)
	snapshot := Snapshot{
		Root:           resolvedWorkspace,
		ByteCap:        opts.MaxTotalBytes,
		Tree:           treeEntries,
		TreeTruncated:  len(treeEntries) > opts.MaxTreeEntries,
		Files:          make([]SnapshotFile, 0, opts.MaxFiles),
		FilesTruncated: false,
	}
	if len(snapshot.Tree) > opts.MaxTreeEntries {
		snapshot.Tree = snapshot.Tree[:opts.MaxTreeEntries]
	}

	sort.SliceStable(textCandidates, func(i, j int) bool {
		ri, rj := snapshotPriority(textCandidates[i]), snapshotPriority(textCandidates[j])
		if ri != rj {
			return ri < rj
		}
		return textCandidates[i] < textCandidates[j]
	})

	var includedBytes int64
	for _, relPath := range textCandidates {
		if err := ctx.Err(); err != nil {
			return Snapshot{}, err
		}
		if len(snapshot.Files) >= opts.MaxFiles {
			snapshot.FilesTruncated = true
			break
		}
		remaining := opts.MaxTotalBytes - includedBytes
		if remaining <= 0 {
			snapshot.FilesTruncated = true
			break
		}

		absPath := filepath.Join(resolvedWorkspace, filepath.FromSlash(relPath))
		body, err := os.ReadFile(absPath)
		if err != nil {
			continue
		}
		if isBinary(body) {
			continue
		}

		fileCap := opts.MaxFileBytes
		if remaining < fileCap {
			fileCap = remaining
		}
		excerpt := truncateUTF8(body, fileCap)
		included := int64(len(excerpt))
		snapshot.Files = append(snapshot.Files, SnapshotFile{
			Path:          relPath,
			Excerpt:       string(excerpt),
			BytesTotal:    int64(len(body)),
			BytesIncluded: included,
			Truncated:     int64(len(body)) > included,
		})
		includedBytes += included
	}

	snapshot.BytesIncluded = includedBytes
	return snapshot, nil
}

func normalizeSnapshotOptions(opts SnapshotOptions) SnapshotOptions {
	if opts.MaxTreeEntries <= 0 {
		opts.MaxTreeEntries = 500
	}
	if opts.MaxFiles <= 0 {
		opts.MaxFiles = 20
	}
	if opts.MaxFileBytes <= 0 {
		opts.MaxFileBytes = 16 * 1024
	}
	if opts.MaxTotalBytes <= 0 {
		opts.MaxTotalBytes = 128 * 1024
	}
	return opts
}

func snapshotPriority(path string) int {
	switch {
	case path == "AGENTS.md":
		return 0
	case path == "scratchpad.md":
		return 1
	case strings.HasPrefix(path, "outputs/"):
		return 2
	case path == "context/context_manifest.json":
		return 3
	default:
		return 4
	}
}

func looksLikeTextPath(path string) bool {
	base := strings.ToLower(filepath.Base(path))
	switch base {
	case "agents.md", "scratchpad.md", "readme", "readme.md", "makefile", "dockerfile":
		return true
	}

	ext := strings.ToLower(filepath.Ext(path))
	switch ext {
	case ".md", ".txt", ".json", ".yaml", ".yml", ".toml", ".cfg", ".conf", ".ini", ".py", ".go", ".js", ".ts", ".tsx", ".jsx", ".sh", ".sql", ".csv", ".tsv", ".html", ".css", ".xml", ".rst":
		return true
	default:
		return false
	}
}

func isBinary(body []byte) bool {
	sample := body
	if len(sample) > 8192 {
		sample = sample[:8192]
	}
	if bytes.IndexByte(sample, 0) >= 0 {
		return true
	}
	return !utf8.Valid(sample)
}

func truncateUTF8(body []byte, limit int64) []byte {
	if limit <= 0 {
		return nil
	}
	if int64(len(body)) <= limit {
		return body
	}
	cut := int(limit)
	for cut > 0 && !utf8.Valid(body[:cut]) {
		cut--
	}
	if cut <= 0 {
		return nil
	}
	return body[:cut]
}
