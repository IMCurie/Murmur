package attach

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"github.com/IMCurie/ai-chatbot/internal/domain"
)

const URLPrefix = "attachment://"

var (
	ErrInvalidURL  = errors.New("attach: invalid attachment url")
	ErrInvalidHash = errors.New("attach: invalid sha256 hash")
	ErrNotFound    = errors.New("attach: not found")
)

type Store struct {
	dir string
}

func New(dir string) (*Store, error) {
	if strings.TrimSpace(dir) == "" {
		return nil, errors.New("attach: empty directory")
	}
	absDir, err := filepath.Abs(dir)
	if err != nil {
		return nil, fmt.Errorf("attach: resolve directory: %w", err)
	}
	if err := os.MkdirAll(absDir, 0o755); err != nil {
		return nil, fmt.Errorf("attach: create directory: %w", err)
	}
	return &Store{dir: absDir}, nil
}

func (s *Store) Dir() string {
	return s.dir
}

func ParseURL(raw string) (string, error) {
	hash, ok := strings.CutPrefix(raw, URLPrefix)
	if !ok {
		return "", fmt.Errorf("%w: missing %q prefix", ErrInvalidURL, URLPrefix)
	}
	if err := ValidateHash(hash); err != nil {
		return "", fmt.Errorf("%w: %v", ErrInvalidURL, err)
	}
	return hash, nil
}

func ValidateHash(hash string) error {
	if len(hash) != sha256.Size*2 {
		return fmt.Errorf("%w: expected 64 lowercase hex chars", ErrInvalidHash)
	}
	for i := 0; i < len(hash); i++ {
		c := hash[i]
		if !((c >= '0' && c <= '9') || (c >= 'a' && c <= 'f')) {
			return fmt.Errorf("%w: invalid hex character", ErrInvalidHash)
		}
	}
	return nil
}

func (s *Store) PutFile(ctx context.Context, srcPath, mediaType string) (domain.FilePart, error) {
	if err := ctx.Err(); err != nil {
		return domain.FilePart{}, err
	}
	if strings.TrimSpace(srcPath) == "" {
		return domain.FilePart{}, errors.New("attach: empty source path")
	}

	src, err := os.Open(srcPath)
	if err != nil {
		return domain.FilePart{}, fmt.Errorf("attach: open source file: %w", err)
	}
	defer src.Close()

	info, err := src.Stat()
	if err != nil {
		return domain.FilePart{}, fmt.Errorf("attach: stat source file: %w", err)
	}
	if info.IsDir() {
		return domain.FilePart{}, errors.New("attach: source path is a directory")
	}

	tmp, err := os.CreateTemp(s.dir, ".put-*")
	if err != nil {
		return domain.FilePart{}, fmt.Errorf("attach: create temp file: %w", err)
	}
	tmpPath := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpPath)
		}
	}()

	hasher := sha256.New()
	var sniffBuf [512]byte
	sniffed := 0
	buf := make([]byte, 32*1024)
	for {
		if err := ctx.Err(); err != nil {
			_ = tmp.Close()
			return domain.FilePart{}, err
		}
		n, readErr := src.Read(buf)
		if n > 0 {
			chunk := buf[:n]
			if sniffed < len(sniffBuf) {
				copied := copy(sniffBuf[sniffed:], chunk)
				sniffed += copied
			}
			if _, err := tmp.Write(chunk); err != nil {
				_ = tmp.Close()
				return domain.FilePart{}, fmt.Errorf("attach: write temp file: %w", err)
			}
			_, _ = hasher.Write(chunk)
		}
		if errors.Is(readErr, io.EOF) {
			break
		}
		if readErr != nil {
			_ = tmp.Close()
			return domain.FilePart{}, fmt.Errorf("attach: read source file: %w", readErr)
		}
	}

	if err := tmp.Chmod(0o600); err != nil {
		_ = tmp.Close()
		return domain.FilePart{}, fmt.Errorf("attach: chmod temp file: %w", err)
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		return domain.FilePart{}, fmt.Errorf("attach: sync temp file: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return domain.FilePart{}, fmt.Errorf("attach: close temp file: %w", err)
	}

	hash := hex.EncodeToString(hasher.Sum(nil))
	if err := s.commitTempFile(tmpPath, hash); err != nil {
		return domain.FilePart{}, err
	}
	cleanup = false

	filename := sanitizeFilename(filepath.Base(srcPath))
	resolvedMediaType := detectMediaType(mediaType, filename, sniffBuf[:sniffed])
	return domain.FilePart{
		MediaType: resolvedMediaType,
		Filename:  filename,
		URL:       URLPrefix + hash,
	}, nil
}

func (s *Store) PutBytes(ctx context.Context, filename, mediaType string, data []byte) (domain.FilePart, error) {
	if err := ctx.Err(); err != nil {
		return domain.FilePart{}, err
	}

	sum := sha256.Sum256(data)
	hash := hex.EncodeToString(sum[:])
	dst := filepath.Join(s.dir, hash)

	if _, err := os.Stat(dst); errors.Is(err, os.ErrNotExist) {
		tmp, err := os.CreateTemp(s.dir, ".put-*")
		if err != nil {
			return domain.FilePart{}, fmt.Errorf("attach: create temp file: %w", err)
		}
		tmpPath := tmp.Name()
		cleanup := true
		defer func() {
			if cleanup {
				_ = os.Remove(tmpPath)
			}
		}()

		if _, err := tmp.Write(data); err != nil {
			_ = tmp.Close()
			return domain.FilePart{}, fmt.Errorf("attach: write temp file: %w", err)
		}
		if err := tmp.Chmod(0o600); err != nil {
			_ = tmp.Close()
			return domain.FilePart{}, fmt.Errorf("attach: chmod temp file: %w", err)
		}
		if err := tmp.Sync(); err != nil {
			_ = tmp.Close()
			return domain.FilePart{}, fmt.Errorf("attach: sync temp file: %w", err)
		}
		if err := tmp.Close(); err != nil {
			return domain.FilePart{}, fmt.Errorf("attach: close temp file: %w", err)
		}
		if err := s.commitTempFile(tmpPath, hash); err != nil {
			return domain.FilePart{}, err
		}
		cleanup = false
	} else if err != nil {
		return domain.FilePart{}, fmt.Errorf("attach: stat destination: %w", err)
	}

	cleanName := sanitizeFilename(filename)
	resolvedMediaType := detectMediaType(mediaType, cleanName, data)
	return domain.FilePart{
		MediaType: resolvedMediaType,
		Filename:  cleanName,
		URL:       URLPrefix + hash,
	}, nil
}

func (s *Store) Path(sha256Hex string) (string, error) {
	if err := ValidateHash(sha256Hex); err != nil {
		return "", err
	}
	return filepath.Join(s.dir, sha256Hex), nil
}

func (s *Store) Read(sha256Hex string) ([]byte, error) {
	path, err := s.Path(sha256Hex)
	if err != nil {
		return nil, err
	}
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, fmt.Errorf("%w: %s", ErrNotFound, sha256Hex)
	}
	if err != nil {
		return nil, fmt.Errorf("attach: read %s: %w", sha256Hex, err)
	}
	return data, nil
}

func (s *Store) CloneInto(sha256Hex, destPath string) error {
	srcPath, err := s.Path(sha256Hex)
	if err != nil {
		return err
	}
	if strings.TrimSpace(destPath) == "" {
		return errors.New("attach: empty destination path")
	}

	if _, err := os.Stat(srcPath); errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("%w: %s", ErrNotFound, sha256Hex)
	} else if err != nil {
		return fmt.Errorf("attach: stat source %s: %w", sha256Hex, err)
	}

	destDir := filepath.Dir(destPath)
	if err := os.MkdirAll(destDir, 0o755); err != nil {
		return fmt.Errorf("attach: create destination directory: %w", err)
	}

	tmpPath, err := uniqueTempPath(destDir, ".clone-")
	if err != nil {
		return fmt.Errorf("attach: generate temp clone path: %w", err)
	}
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpPath)
		}
	}()

	if err := cloneOrCopyFile(srcPath, tmpPath); err != nil {
		return fmt.Errorf("attach: clone attachment: %w", err)
	}
	if err := os.Rename(tmpPath, destPath); err != nil {
		return fmt.Errorf("attach: rename cloned attachment: %w", err)
	}
	cleanup = false
	return nil
}

func (s *Store) commitTempFile(tmpPath, hash string) error {
	dst := filepath.Join(s.dir, hash)
	if _, err := os.Stat(dst); err == nil {
		_ = os.Remove(tmpPath)
		return nil
	} else if !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("attach: stat destination: %w", err)
	}
	if err := os.Rename(tmpPath, dst); err != nil {
		return fmt.Errorf("attach: move attachment into store: %w", err)
	}
	return nil
}

func copyFile(srcPath, dstPath string) error {
	src, err := os.Open(srcPath)
	if err != nil {
		return err
	}
	defer src.Close()

	dst, err := os.OpenFile(dstPath, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	if _, err := io.Copy(dst, src); err != nil {
		_ = dst.Close()
		return err
	}
	if err := dst.Sync(); err != nil {
		_ = dst.Close()
		return err
	}
	return dst.Close()
}

func uniqueTempPath(dir, prefix string) (string, error) {
	var raw [12]byte
	if _, err := io.ReadFull(rand.Reader, raw[:]); err != nil {
		return "", err
	}
	return filepath.Join(dir, prefix+hex.EncodeToString(raw[:])), nil
}

func sanitizeFilename(name string) string {
	trimmed := strings.TrimSpace(name)
	if trimmed == "" {
		return ""
	}
	base := filepath.Base(trimmed)
	if base == "." || base == "/" || base == string(filepath.Separator) {
		return ""
	}
	return base
}

func detectMediaType(explicit, filename string, sample []byte) string {
	if trimmed := strings.TrimSpace(explicit); trimmed != "" {
		return trimmed
	}
	if ext := filepath.Ext(filename); ext != "" {
		if byExt := mime.TypeByExtension(ext); byExt != "" {
			if media, _, err := mime.ParseMediaType(byExt); err == nil && media != "" {
				return media
			}
			return byExt
		}
	}
	if len(sample) > 0 {
		detected := http.DetectContentType(sample)
		if media, _, err := mime.ParseMediaType(detected); err == nil && media != "" {
			return media
		}
		return detected
	}
	return "application/octet-stream"
}
