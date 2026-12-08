package npm

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

type tf struct {
	name, body string
	typ        byte
	link       string
}

func makeTgz(t *testing.T, files []tf) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := gzip.NewWriter(&buf)
	tw := tar.NewWriter(zw)
	for _, f := range files {
		typ := f.typ
		if typ == 0 {
			typ = tar.TypeReg
		}
		h := &tar.Header{Name: f.name, Typeflag: typ, Mode: 0o644, Size: int64(len(f.body)), Linkname: f.link}
		if typ != tar.TypeReg {
			h.Size = 0
		}
		if err := tw.WriteHeader(h); err != nil {
			t.Fatal(err)
		}
		if typ == tar.TypeReg {
			tw.Write([]byte(f.body))
		}
	}
	tw.Close()
	zw.Close()
	return buf.Bytes()
}

func TestExtractOK(t *testing.T) {
	dest := t.TempDir()
	err := extractTarGz(makeTgz(t, []tf{
		{name: "package/", typ: tar.TypeDir},
		{name: "package/package.json", body: `{"name":"x"}`},
		{name: "package/dist/a.js", body: "export default 1"},
	}), dest)
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range []string{"package.json", "dist/a.js"} {
		if _, err := os.Stat(filepath.Join(dest, filepath.FromSlash(f))); err != nil {
			t.Errorf("missing %s", f)
		}
	}
}

func TestExtractRejects(t *testing.T) {
	cases := map[string][]tf{
		"traversal":            {{name: "package/../../evil.js", body: "x"}},
		"traversal at the end": {{name: "package/a/../../../evil.js", body: "x"}},
		"absolute":             {{name: "/etc/passwd", body: "x"}},
		"symlink":              {{name: "package/l", typ: tar.TypeSymlink, link: "/etc/passwd"}},
		"hardlink":             {{name: "package/l", typ: tar.TypeLink, link: "package/a"}},
		"drive":                {{name: "C:/x.js", body: "x"}},
		"backslash":            {{name: "package\\..\\..\\x.js", body: "x"}},
	}
	for name, files := range cases {
		dest := filepath.Join(t.TempDir(), "d")
		os.MkdirAll(dest, 0o755)
		if err := extractTarGz(makeTgz(t, files), dest); err == nil {
			t.Errorf("%s: should fail", name)
		}

		if _, err := os.Stat(filepath.Join(filepath.Dir(dest), "evil.js")); err == nil {
			t.Errorf("%s: escaped the destination", name)
		}
	}
	if err := extractTarGz([]byte("not gzip"), t.TempDir()); err == nil || !strings.Contains(err.Error(), "not a valid") {
		t.Errorf("garbage: %v", err)
	}
}

func TestIntegrity(t *testing.T) {
	a, b := Integrity([]byte("a")), Integrity([]byte("b"))
	if a == b || !strings.HasPrefix(a, "sha512-") {
		t.Errorf("integrity: %s %s", a, b)
	}
}
