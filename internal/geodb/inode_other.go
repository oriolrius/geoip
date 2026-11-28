//go:build !unix

package geodb

import "os"

// inode is not available here; size and mtime detect the change.
func inode(os.FileInfo) uint64 { return 0 }
