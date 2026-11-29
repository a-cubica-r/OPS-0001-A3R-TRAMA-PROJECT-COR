//go:build !windows

package guard

import "os"

func isReparse(info os.FileInfo) bool {
	return info.Mode()&os.ModeSymlink != 0
}

func isExecutable(info os.FileInfo) bool {
	return !info.IsDir() && info.Mode()&0o111 != 0
}
