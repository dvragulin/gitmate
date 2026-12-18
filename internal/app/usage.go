package app

import (
	"context"
	"io/fs"
	"path/filepath"
	"syscall"

	"gitmate/internal/domain"
)

// GroupUsage counts allocated bytes in verified checkout directories, including
// .git. WalkDir does not follow symlinks. Count hard-linked files only once.
func (a *App) GroupUsage(ctx context.Context, keys []domain.Key) (bytes int64, partial bool) {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	stop := context.AfterFunc(a.ctx, cancel)
	defer stop()
	seen := make(map[[2]uint64]bool)
	for _, k := range keys {
		if ctx.Err() != nil {
			return bytes, true
		}
		root, _, err := a.local(ctx, k)
		if err != nil {
			partial = true
			continue
		}
		err = filepath.WalkDir(root, func(_ string, d fs.DirEntry, err error) error {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			if err != nil {
				partial = true
				return nil
			}
			info, err := d.Info()
			if err != nil {
				partial = true
				return nil
			}
			st, ok := info.Sys().(*syscall.Stat_t)
			if !ok {
				partial = true
				return nil
			}
			if !d.IsDir() && st.Nlink > 1 {
				id := [2]uint64{uint64(st.Dev), uint64(st.Ino)}
				if seen[id] {
					return nil
				}
				seen[id] = true
			}
			bytes += int64(st.Blocks) * 512
			return nil
		})
		if err != nil {
			return bytes, true
		}
	}
	return bytes, partial
}
