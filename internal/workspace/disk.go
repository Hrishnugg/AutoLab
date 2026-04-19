package workspace

import (
	"context"
	"fmt"
	"io/fs"
	"path/filepath"
)

type DiskUsage struct {
	TotalBytes     int64
	FileCount      int
	DirectoryCount int
	SymlinkCount   int
}

func ComputeDiskUsage(ctx context.Context, root string) (DiskUsage, error) {
	var usage DiskUsage
	err := filepath.WalkDir(root, func(_ string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if ctxErr := ctx.Err(); ctxErr != nil {
			return ctxErr
		}
		if entry.IsDir() {
			usage.DirectoryCount++
			return nil
		}

		info, err := entry.Info()
		if err != nil {
			return err
		}
		if info.Mode()&fs.ModeSymlink != 0 {
			usage.SymlinkCount++
			return nil
		}
		usage.FileCount++
		usage.TotalBytes += info.Size()
		return nil
	})
	if err != nil {
		return DiskUsage{}, fmt.Errorf("compute disk usage: %w", err)
	}
	return usage, nil
}
