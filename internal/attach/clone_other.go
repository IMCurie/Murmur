//go:build !darwin

package attach

func cloneOrCopyFile(srcPath, dstPath string) error {
	return copyFile(srcPath, dstPath)
}
