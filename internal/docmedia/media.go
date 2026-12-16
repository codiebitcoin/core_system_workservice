// Package docmedia stores document images in cored's media directory.
package docmedia

import (
	"bytes"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"image"
	"image/jpeg"
	"image/png"
	"io"
	"os"
	"path/filepath"
	"regexp"
)

const MaxBytes = 12 << 20

var mediaID = regexp.MustCompile(`^[a-f0-9]{64}$`)

type Media struct {
	ID   string `yaml:"id" json:"id"`
	MIME string `yaml:"mime" json:"mime"`
	Size int64  `yaml:"size" json:"size"`
}

type Store struct {
	root *os.Root
	path string
}

func Open(dir string) (*Store, error) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, err
	}
	info, err := os.Lstat(dir)
	if err != nil || !info.IsDir() || info.Mode().Perm()&0o077 != 0 {
		return nil, errors.New("media root must be a directory accessible only to cored")
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return nil, err
	}
	realPath, err := filepath.EvalSymlinks(dir)
	if err != nil {
		_ = root.Close()
		return nil, err
	}
	realPath, err = filepath.Abs(realPath)
	if err != nil {
		_ = root.Close()
		return nil, err
	}
	return &Store{root: root, path: realPath}, nil
}

func (s *Store) Close() error { return s.root.Close() }

func (s *Store) Put(scope string, raw []byte) (Media, error) {
	if len(raw) == 0 || len(raw) > MaxBytes {
		return Media{}, errors.New("image exceeds the media size limit")
	}
	config, format, err := image.DecodeConfig(bytes.NewReader(raw))
	if err != nil || (format != "png" && format != "jpeg") || config.Width <= 0 || config.Height <= 0 ||
		int64(config.Width)*int64(config.Height) > 16_000_000 {
		return Media{}, errors.New("unsupported PNG or JPEG dimensions or format")
	}
	img, _, err := image.Decode(bytes.NewReader(raw))
	if err != nil {
		return Media{}, errors.New("invalid image data")
	}
	var normalized bytes.Buffer
	switch format {
	case "png":
		err = png.Encode(&normalized, img)
	case "jpeg":
		err = jpeg.Encode(&normalized, img, &jpeg.Options{Quality: 95})
	}
	if err != nil {
		return Media{}, err
	}
	if normalized.Len() > MaxBytes {
		return Media{}, errors.New("normalized image exceeds the media size limit")
	}
	digest := sha256.New()
	_, _ = io.WriteString(digest, scope+"\x00")
	_, _ = digest.Write(normalized.Bytes())
	meta := Media{ID: hex.EncodeToString(digest.Sum(nil)), MIME: "image/" + format, Size: int64(normalized.Len())}
	dirName := scopeDirectory(scope)
	if err := s.root.Mkdir(dirName, 0o700); err != nil && !errors.Is(err, os.ErrExist) {
		return Media{}, err
	}
	info, err := s.root.Lstat(dirName)
	if err != nil || !info.IsDir() {
		return Media{}, errors.New("invalid scoped media directory")
	}
	filename := filepath.Join(dirName, meta.ID)

	if info, err := s.root.Lstat(filename); err == nil {
		if !info.Mode().IsRegular() || info.Size() != meta.Size {
			return Media{}, errors.New("media file does not match its metadata")
		}
		return meta, nil
	} else if !errors.Is(err, os.ErrNotExist) {
		return Media{}, err
	}
	temp := filepath.Join(dirName, ".incoming-"+rand.Text())
	file, err := s.root.OpenFile(temp, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return Media{}, err
	}
	defer s.root.Remove(temp)
	_, writeErr := normalized.WriteTo(file)
	if err := errors.Join(writeErr, file.Sync(), file.Close()); err != nil {
		return Media{}, fmt.Errorf("write media: %w", err)
	}
	if err := s.root.Rename(temp, filename); err != nil {
		return Media{}, err
	}
	dir, err := s.root.Open(dirName)
	if err != nil {
		return Media{}, err
	}
	return meta, errors.Join(dir.Sync(), dir.Close())
}

func scopeDirectory(scope string) string {
	digest := sha256.Sum256([]byte(scope))
	return hex.EncodeToString(digest[:])
}

func (s *Store) Read(scope string, meta Media) (*os.File, error) {
	if !mediaID.MatchString(meta.ID) || (meta.MIME != "image/png" && meta.MIME != "image/jpeg") {
		return nil, os.ErrNotExist
	}
	filename := filepath.Join(scopeDirectory(scope), meta.ID)
	info, err := s.root.Lstat(filename)
	if err != nil || !info.Mode().IsRegular() || info.Size() != meta.Size {
		return nil, os.ErrNotExist
	}
	return s.root.Open(filename)
}

// Contains excludes the media directory and its staging files from legacy asset routes.
func (s *Store) Contains(candidate string) bool {
	resolved, err := filepath.EvalSymlinks(candidate)
	if err != nil {
		return false
	}
	resolved, err = filepath.Abs(resolved)
	if err != nil {
		return false
	}
	relative, err := filepath.Rel(s.path, resolved)
	return err == nil && filepath.IsLocal(relative)
}
