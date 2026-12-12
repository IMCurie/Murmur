package skills

import (
	"archive/zip"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/IMCurie/ai-chatbot/internal/domain"
)

const (
	maxArchiveFiles = 2000
	maxArchiveBytes = 100 * 1024 * 1024
)

type InstallPreview struct {
	Skill      domain.Skill `json:"skill"`
	Files      []string     `json:"files"`
	HasScripts bool         `json:"hasScripts"`
	Warnings   []string     `json:"warnings,omitempty"`
}

func PreviewInstall(srcPath string) (InstallPreview, error) {
	skillDir, cleanup, err := prepareInstallSource(srcPath)
	if err != nil {
		return InstallPreview{}, err
	}
	defer cleanup()

	sk, err := ParseSkillDir(skillDir, domain.SkillSourceInstalled)
	if err != nil {
		return InstallPreview{}, err
	}
	if err := validateInstallDirName(string(sk.Name)); err != nil {
		return InstallPreview{}, err
	}

	files, err := listSkillFiles(skillDir)
	if err != nil {
		return InstallPreview{}, err
	}

	return InstallPreview{
		Skill:      sk,
		Files:      files,
		HasScripts: sk.HasScripts,
		Warnings:   sk.Warnings,
	}, nil
}

func Install(srcPath, installedRoot string) (domain.Skill, error) {
	if installedRoot == "" {
		return domain.Skill{}, fmt.Errorf("%w: empty installed root", ErrInvalidSkill)
	}

	skillDir, cleanup, err := prepareInstallSource(srcPath)
	if err != nil {
		return domain.Skill{}, err
	}
	defer cleanup()

	sk, err := ParseSkillDir(skillDir, domain.SkillSourceInstalled)
	if err != nil {
		return domain.Skill{}, err
	}
	dirName := string(sk.Name)
	if err := validateInstallDirName(dirName); err != nil {
		return domain.Skill{}, err
	}

	absRoot, err := filepath.Abs(installedRoot)
	if err != nil {
		return domain.Skill{}, fmt.Errorf("skills: resolve install root: %w", err)
	}
	if err := os.MkdirAll(absRoot, 0o755); err != nil {
		return domain.Skill{}, fmt.Errorf("skills: create install root: %w", err)
	}

	destDir := filepath.Join(absRoot, dirName)
	if _, err := os.Stat(destDir); err == nil {
		return domain.Skill{}, fmt.Errorf("%w: %s", ErrSkillExists, dirName)
	}

	stagingDir, err := os.MkdirTemp(absRoot, ".install-*")
	if err != nil {
		return domain.Skill{}, fmt.Errorf("skills: create staging dir: %w", err)
	}
	defer os.RemoveAll(stagingDir)

	if err := copySkillTree(skillDir, stagingDir); err != nil {
		return domain.Skill{}, err
	}

	if err := os.Rename(stagingDir, destDir); err != nil {
		return domain.Skill{}, fmt.Errorf("skills: finalize install: %w", err)
	}

	return ParseSkillDir(destDir, domain.SkillSourceInstalled)
}

func prepareInstallSource(srcPath string) (skillDir string, cleanup func(), err error) {
	noop := func() {}
	info, err := os.Stat(srcPath)
	if err != nil {
		return "", noop, fmt.Errorf("%w: stat source: %v", ErrInvalidSkill, err)
	}
	if info.IsDir() {
		if st, err := os.Stat(filepath.Join(srcPath, skillFilename)); err != nil || st.IsDir() {
			return "", noop, fmt.Errorf("%w: directory missing %s", ErrInvalidSkill, skillFilename)
		}
		return srcPath, noop, nil
	}

	ext := strings.ToLower(filepath.Ext(srcPath))
	if ext != ".zip" && ext != ".skill" {
		return "", noop, fmt.Errorf("%w: unsupported archive extension %q", ErrInvalidArchive, ext)
	}

	tmpDir, err := os.MkdirTemp("", "ai-chatbot-skill-extract-*")
	if err != nil {
		return "", noop, fmt.Errorf("skills: create temp dir: %w", err)
	}
	clean := func() { _ = os.RemoveAll(tmpDir) }

	if err := extractZipSafe(srcPath, tmpDir); err != nil {
		clean()
		return "", noop, err
	}

	root, err := locateExtractedSkillRoot(tmpDir)
	if err != nil {
		clean()
		return "", noop, err
	}
	return root, clean, nil
}

func extractZipSafe(zipPath, destDir string) error {
	zr, err := zip.OpenReader(zipPath)
	if err != nil {
		return fmt.Errorf("%w: open zip: %v", ErrInvalidArchive, err)
	}
	defer zr.Close()

	if len(zr.File) > maxArchiveFiles {
		return fmt.Errorf("%w: archive exceeds maximum file count (%d)", ErrInvalidArchive, maxArchiveFiles)
	}

	absDest, err := filepath.Abs(destDir)
	if err != nil {
		return err
	}

	var totalBytes int64
	for _, f := range zr.File {
		name := f.Name
		if name == "" || strings.ContainsRune(name, 0) || strings.ContainsRune(name, '\\') {
			return fmt.Errorf("%w: unsafe entry path %q", ErrPathEscape, name)
		}
		if strings.HasPrefix(name, "/") || filepath.IsAbs(name) {
			return fmt.Errorf("%w: absolute entry path %q", ErrPathEscape, name)
		}
		if f.Mode()&os.ModeSymlink != 0 {
			return fmt.Errorf("%w: symlinks are not allowed in skill archives (%q)", ErrPathEscape, name)
		}

		clean := filepath.Clean(name)
		if clean == "." {
			continue
		}
		if clean == ".." || strings.HasPrefix(clean, ".."+string(filepath.Separator)) {
			return fmt.Errorf("%w: traversal entry path %q", ErrPathEscape, name)
		}

		target := filepath.Join(absDest, clean)
		if !isWithinDir(absDest, target) {
			return fmt.Errorf("%w: entry %q escapes destination", ErrPathEscape, name)
		}

		if f.FileInfo().IsDir() {
			if err := os.MkdirAll(target, 0o755); err != nil {
				return err
			}
			continue
		}

		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			return err
		}

		rc, err := f.Open()
		if err != nil {
			return fmt.Errorf("%w: read entry %q: %v", ErrInvalidArchive, name, err)
		}

		mode := f.Mode().Perm()
		if mode == 0 {
			mode = 0o644
		}
		out, err := os.OpenFile(target, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, mode)
		if err != nil {
			rc.Close()
			return err
		}

		remaining := maxArchiveBytes - totalBytes
		n, copyErr := io.Copy(out, io.LimitReader(rc, remaining+1))
		closeErr := out.Close()
		rc.Close()
		if copyErr != nil {
			return copyErr
		}
		if closeErr != nil {
			return closeErr
		}
		totalBytes += n
		if totalBytes > maxArchiveBytes {
			return fmt.Errorf("%w: archive exceeds size limit", ErrInvalidArchive)
		}
	}
	return nil
}

func locateExtractedSkillRoot(dir string) (string, error) {
	if st, err := os.Stat(filepath.Join(dir, skillFilename)); err == nil && !st.IsDir() {
		return dir, nil
	}

	entries, err := os.ReadDir(dir)
	if err != nil {
		return "", err
	}

	var candidateDirs []string
	for _, e := range entries {
		name := e.Name()
		if name == "__MACOSX" || name == ".DS_Store" {
			continue
		}
		if e.IsDir() {
			candidateDirs = append(candidateDirs, filepath.Join(dir, name))
		}
	}

	if len(candidateDirs) == 1 {
		if st, err := os.Stat(filepath.Join(candidateDirs[0], skillFilename)); err == nil && !st.IsDir() {
			return candidateDirs[0], nil
		}
	}

	return "", fmt.Errorf("%w: archive missing %s", ErrInvalidSkill, skillFilename)
}

func copySkillTree(srcDir, dstDir string) error {
	rootReal, err := filepath.EvalSymlinks(srcDir)
	if err != nil {
		return fmt.Errorf("skills: resolve source dir: %w", err)
	}

	return filepath.WalkDir(rootReal, func(path string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if path == rootReal {
			return nil
		}
		if d.IsDir() {
			if shouldSkipDir(d.Name()) {
				return filepath.SkipDir
			}
			rel, err := filepath.Rel(rootReal, path)
			if err != nil {
				return err
			}
			return os.MkdirAll(filepath.Join(dstDir, rel), 0o755)
		}
		if d.Name() == ".DS_Store" {
			return nil
		}

		srcFile := path
		if d.Type()&os.ModeSymlink != 0 {
			realTarget, err := filepath.EvalSymlinks(path)
			if err != nil || !isWithinDir(rootReal, realTarget) {
				return fmt.Errorf("%w: symlink %q escapes skill directory", ErrPathEscape, path)
			}
			st, err := os.Stat(realTarget)
			if err != nil {
				return err
			}
			if st.IsDir() {
				return nil
			}
			srcFile = realTarget
		}

		rel, err := filepath.Rel(rootReal, path)
		if err != nil {
			return err
		}
		dstFile := filepath.Join(dstDir, rel)
		if err := os.MkdirAll(filepath.Dir(dstFile), 0o755); err != nil {
			return err
		}

		info, err := os.Stat(srcFile)
		if err != nil {
			return err
		}
		in, err := os.Open(srcFile)
		if err != nil {
			return err
		}
		defer in.Close()

		out, err := os.OpenFile(dstFile, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, info.Mode().Perm())
		if err != nil {
			return err
		}
		if _, err := io.Copy(out, in); err != nil {
			out.Close()
			return err
		}
		return out.Close()
	})
}

func validateInstallDirName(name string) error {
	if name == "" || name == "." || name == ".." || strings.ContainsAny(name, `/\`) || strings.ContainsRune(name, 0) {
		return fmt.Errorf("%w: unsafe skill name %q for directory", ErrInvalidSkill, name)
	}
	return nil
}
