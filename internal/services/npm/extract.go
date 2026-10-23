package npm

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"crypto/sha512"
	"encoding/base64"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"strings"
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

func extractTarGz(data []byte, dest string) error {
	zr, err := gzip.NewReader(bytes.NewReader(data))
	if err != nil {
		return fmt.Errorf("tarball inválido: %w", err)
	}
	defer zr.Close()
	tr := tar.NewReader(zr)
	var total int64
	files := 0
	for {
		h, err := tr.Next()
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return fmt.Errorf("tarball inválido: %w", err)
		}
		name := strings.ReplaceAll(h.Name, "\\", "/")
		if strings.HasPrefix(name, "/") || strings.Contains(name, ":") {
			return fmt.Errorf("caminho suspeito no pacote: %q", h.Name)
		}
		for _, seg := range strings.Split(name, "/") {
			if seg == ".." {
				return fmt.Errorf("caminho suspeito no pacote: %q", h.Name)
			}
		}
		clean := path.Clean(name)
		first, rest, found := strings.Cut(clean, "/")
		_ = first
		if !found || rest == "" || rest == "." {
			continue
		}
		target := filepath.Join(dest, filepath.FromSlash(rest))
		if rel, err := filepath.Rel(dest, target); err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
			return fmt.Errorf("caminho suspeito no pacote: %q", h.Name)
		}
		switch h.Typeflag {
		case tar.TypeDir:
			if err := os.MkdirAll(target, 0o755); err != nil {
				return err
			}
		case tar.TypeReg:
			files++
			total += h.Size
			if h.Size > maxFile || total > maxTotal || files > maxFiles {
				return fmt.Errorf("pacote grande demais (limite: %d arquivos, %d MB)", maxFiles, maxTotal>>20)
			}
			if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
				return err
			}
			f, err := os.OpenFile(target, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
			if err != nil {
				return err
			}
			n, err := io.Copy(f, io.LimitReader(tr, maxFile+1))
			f.Close()
			if err != nil {
				return err
			}
			if n > maxFile {
				return fmt.Errorf("arquivo grande demais no pacote: %q", h.Name)
			}
		case tar.TypeXGlobalHeader, tar.TypeXHeader:
			continue
		default:
			return fmt.Errorf("tipo de arquivo não permitido no pacote (link ou especial): %q", h.Name)
		}
	}
}
