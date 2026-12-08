package npm

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"crypto/sha512"
	"encoding/base64"
	"io"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"github.com/AbsintheLab/pierrot/pkg/errors"
)

const (
	maxFile  = 20 << 20
	maxTotal = 200 << 20
	maxFiles = 20000
)

func Integrity(data []byte) string {
	sum := sha512.Sum512(data)
	return "sha512-" + base64.StdEncoding.EncodeToString(sum[:])
}

// extractTarGz unpacks an npm tarball into dest. npm packs everything under one
// top folder (usually package/), which is dropped. Only regular files and
// folders are accepted: links and special files are an error, and so are
// absolute paths, paths containing ".." or ":" and anything that would land
// outside dest. Each file is capped at 20 MB, the whole package at 200 MB and
// 20000 files, so a broken or hostile tarball cannot fill the disk.
func extractTarGz(data []byte, dest string) error {
	zr, err := gzip.NewReader(bytes.NewReader(data))
	if err != nil {
		return errors.Tarball(err)
	}
	defer func() { _ = zr.Close() }()
	x := &extractor{tr: tar.NewReader(zr), dest: dest}
	for {
		h, err := x.tr.Next()
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return errors.Tarball(err)
		}
		if err := x.entry(h); err != nil {
			return err
		}
	}
}

type extractor struct {
	tr    *tar.Reader
	dest  string
	total int64
	files int
}

func (x *extractor) entry(h *tar.Header) error {
	target, ok, err := entryTarget(x.dest, h.Name)
	if err != nil || !ok {
		return err
	}
	switch h.Typeflag {
	case tar.TypeDir:
		return os.MkdirAll(target, 0o755)
	case tar.TypeReg:
		return x.file(h, target)
	case tar.TypeXGlobalHeader, tar.TypeXHeader:
		return nil
	}
	return errors.TarEntryType(h.Name)
}

func entryTarget(dest, hname string) (target string, ok bool, err error) {
	name := strings.ReplaceAll(hname, "\\", "/")
	if strings.HasPrefix(name, "/") || strings.Contains(name, ":") || slices.Contains(strings.Split(name, "/"), "..") {
		return "", false, errors.TarEntryPath(hname)
	}
	_, rest, found := strings.Cut(path.Clean(name), "/")
	if !found || rest == "" || rest == "." {
		return "", false, nil
	}
	target = filepath.Join(dest, filepath.FromSlash(rest))
	if rel, err := filepath.Rel(dest, target); err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return "", false, errors.TarEntryPath(hname)
	}
	return target, true, nil
}

func (x *extractor) file(h *tar.Header, target string) error {
	x.files++
	x.total += h.Size
	if h.Size > maxFile || x.total > maxTotal || x.files > maxFiles {
		return errors.PackageTooLarge(maxFiles, maxFile, maxTotal)
	}
	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		return err
	}
	f, err := os.OpenFile(target, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
	if err != nil {
		return err
	}
	n, err := io.Copy(f, io.LimitReader(x.tr, maxFile+1))
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return err
	}
	if n > maxFile {
		return errors.PackageFileTooLarge(h.Name, maxFile)
	}
	return nil
}
