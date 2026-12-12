//go:build darwin

package attach

import (
	"os"

	"golang.org/x/sys/unix"
)

func cloneOrCopyFile(srcPath, dstPath string) error {
	if err := unix.Clonefile(srcPath, dstPath, 0); err == nil {
		return nil
	}
	_ = os.Remove(dstPath)
	return copyFile(srcPath, dstPath)
}
