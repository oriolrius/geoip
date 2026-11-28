//go:build unix

package geodb

import (
	"os"
	"syscall"
)

// inode returns the inode number, so a file replaced by rename is seen as
// changed even when its size and mtime are equal.
func inode(fi os.FileInfo) uint64 {
	if st, ok := fi.Sys().(*syscall.Stat_t); ok {
		return uint64(st.Ino) //nolint:unconvert // Ino is not uint64 on every Unix
	}
	return 0
}
