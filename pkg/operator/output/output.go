// Package output deals with what the compiler produced. A production build is
// written with Dir and Write, optionally with .gz/.br copies from Compress, and
// Write keeps a manifest so the next build can remove files that are no longer
// generated. A dev build is never written: the dev server and the test runner
// serve it from memory through Site. WriteSourceSitemap is the one place where
// output touches the source tree, for the sitemap that `pierrot dev` keeps up
// to date in src/.
package output

import (
	"bytes"
	"compress/gzip"
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/AbsintheLab/pierrot/pkg/errors"
	"github.com/AbsintheLab/pierrot/pkg/operator/entities"
	"github.com/andybalholm/brotli"
)

var compressible = map[string]bool{".html": true, ".js": true, ".css": true, ".txt": true, ".svg": true, ".json": true, ".xml": true}

// Compress returns .gz and .br copies of the text outputs (html, js, css, txt,
// svg, json, xml) larger than 256 bytes, both at the highest compression
// level. Each copy keeps the Path of its original and appends the extension
// (index.html.gz, index.html.br), and it is only kept when it really is
// smaller. Hosts configured to serve precompressed files (nginx gzip_static
// and brotli_static, for example) can then skip compressing on every request.
func Compress(outputs []entities.CodeOutput) []entities.CodeOutput {
	var extra []entities.CodeOutput
	for _, o := range outputs {
		if len(o.Document) <= 256 || !compressible[strings.ToLower(filepath.Ext(o.Name))] {
			continue
		}
		if gz := gzipBytes(o.Document); len(gz) < len(o.Document) {
			extra = append(extra, entities.CodeOutput{Name: o.Name + ".gz", Path: o.Path, Document: gz})
		}
		if br := brotliBytes(o.Document); len(br) < len(o.Document) {
			extra = append(extra, entities.CodeOutput{Name: o.Name + ".br", Path: o.Path, Document: br})
		}
	}
	return extra
}

func GzipSize(data []byte) int {
	return min(len(gzipBytes(data)), len(data))
}

func gzipBytes(data []byte) []byte {
	var buf bytes.Buffer
	// A bytes.Buffer never fails to write and the level is a valid constant, so
	// there is no error worth handling here or in brotliBytes.
	zw, _ := gzip.NewWriterLevel(&buf, gzip.BestCompression)
	_, _ = zw.Write(data)
	_ = zw.Close()
	return buf.Bytes()
}

func brotliBytes(data []byte) []byte {
	var buf bytes.Buffer
	bw := brotli.NewWriterLevel(&buf, brotli.BestCompression)
	_, _ = bw.Write(data)
	_ = bw.Close()
	return buf.Bytes()
}

// Dir resolves prd.build, ./build by default, against the project root and
// returns the absolute build folder. It refuses a folder outside the project
// and the project root itself. Write deletes the files the previous build
// created there, and keeping that folder apart from the sources limits what a
// mistyped setting can damage. Relative values are relative to the root, not to
// the working directory of the process.
func Dir(root string, settings *entities.Settings) (string, error) {
	outDir := settings.GetPrd().GetBuild()
	if outDir == "" {
		outDir = "./build"
	}
	root, err := filepath.Abs(root)
	if err != nil {
		return "", err
	}
	if !filepath.IsAbs(outDir) {
		outDir = filepath.Join(root, outDir)
	}
	outDir, err = filepath.Abs(outDir)
	if err != nil {
		return "", err
	}
	if rel, err := filepath.Rel(root, outDir); err != nil || rel == "." || strings.HasPrefix(rel, "..") {
		return "", errors.BuildDir(outDir)
	}
	return outDir, nil
}

const manifestName = ".pierrot-manifest"

func readManifest(outDir string) ([]string, bool) {
	data, err := os.ReadFile(filepath.Join(outDir, manifestName))
	if err != nil {
		return nil, false
	}
	var files []string
	if json.Unmarshal(data, &files) != nil {
		return nil, false
	}
	return files, true
}

func inside(rel string) bool {
	return rel != "" && !filepath.IsAbs(rel) && filepath.ToSlash(filepath.Clean(rel)) == rel && !strings.HasPrefix(rel, "../") && rel != ".."
}

// Write writes the outputs to outDir and removes what the previous build
// wrote that this one did not. It tells its own files apart through the
// .pierrot-manifest file it leaves in outDir, so anything placed there by hand
// (a CNAME, files copied by a deploy script) is never deleted, and a manifest
// entry that points outside outDir is ignored. Without a manifest, meaning the
// folder was never written by this version, only the _pierrot folder of
// bundles is cleared. Folders that end up empty are removed as well.
func Write(outDir string, outputs []entities.CodeOutput) error {
	prev, hasManifest := readManifest(outDir)
	if !hasManifest {
		if err := os.RemoveAll(filepath.Join(outDir, "_pierrot")); err != nil {
			return err
		}
	}
	written, err := writeOutputs(outDir, outputs)
	if err != nil {
		return err
	}
	if err := removeStale(outDir, prev, written); err != nil {
		return err
	}
	sort.Strings(written)
	data, _ := json.Marshal(written)
	return os.WriteFile(filepath.Join(outDir, manifestName), data, 0o644)
}

func writeOutputs(outDir string, outputs []entities.CodeOutput) ([]string, error) {
	written := make([]string, 0, len(outputs))
	for _, o := range outputs {
		dest := filepath.Join(outDir, filepath.FromSlash(o.Path), o.Name)
		rel, err := filepath.Rel(outDir, dest)
		if err != nil || strings.HasPrefix(rel, "..") {
			return nil, errors.OutsideBuildDir(o.Path, o.Name)
		}
		if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
			return nil, err
		}
		if err := os.WriteFile(dest, o.Document, 0o644); err != nil {
			return nil, err
		}
		written = append(written, filepath.ToSlash(rel))
	}
	return written, nil
}

func removeStale(outDir string, prev, written []string) error {
	keep := map[string]bool{}
	for _, rel := range written {
		keep[rel] = true
	}
	for _, rel := range prev {
		if keep[rel] || !inside(rel) {
			continue
		}
		path := filepath.Join(outDir, filepath.FromSlash(rel))
		if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
			return err
		}
		removeEmptyDirs(outDir, filepath.Dir(path))
	}
	return nil
}

func removeEmptyDirs(outDir, dir string) {
	for ; dir != outDir && strings.HasPrefix(dir, outDir); dir = filepath.Dir(dir) {
		if os.Remove(dir) != nil {
			return
		}
	}
}

// WriteSourceSitemap writes the generated sitemap to the source file that
// set.Sitemap points to, as `pierrot dev` does after each build, so the author
// sees the result without a production build. It only writes when the content
// changed and reports whether it did, which lets the dev server ignore the
// file event it caused itself. A sitemap written by the author is never
// replaced: the builder only fills Compilation.SourceSitemap for a file it
// generated before.
func WriteSourceSitemap(out *entities.CodeOutput) (bool, error) {
	if out == nil || out.Path == "" {
		return false, nil
	}
	if cur, err := os.ReadFile(out.Path); err == nil && bytes.Equal(cur, out.Document) {
		return false, nil
	}
	if err := os.MkdirAll(filepath.Dir(out.Path), 0o755); err != nil {
		return false, err
	}
	if err := os.WriteFile(out.Path, out.Document, 0o644); err != nil {
		return false, err
	}
	return true, nil
}
