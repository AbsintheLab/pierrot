package test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"image"
	"image/png"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/AbsintheLab/pierrot/pkg/errors"
)

const defaultMaxDiffRatio = 0.001

var snapshotName = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,79}$`)

type hoverRequest struct {
	X float64 `json:"x"`
	Y float64 `json:"y"`
}

type snapshotRequest struct {
	Suite        string   `json:"suite"`
	Name         string   `json:"name"`
	X            float64  `json:"x"`
	Y            float64  `json:"y"`
	Width        float64  `json:"width"`
	Height       float64  `json:"height"`
	ViewportW    int      `json:"viewportWidth"`
	ViewportH    int      `json:"viewportHeight"`
	Resize       bool     `json:"resize"`
	MaxDiffRatio *float64 `json:"maxDiffRatio"`
}

type snapshotResponse struct {
	// match, created, updated, mismatch or missing
	Status   string  `json:"status"`
	Message  string  `json:"message,omitempty"`
	Diff     int     `json:"diff,omitempty"`
	Total    int     `json:"total,omitempty"`
	Ratio    float64 `json:"ratio,omitempty"`
	Limit    float64 `json:"limit,omitempty"`
	Baseline string  `json:"baseline,omitempty"`
	Actual   string  `json:"actual,omitempty"`
	DiffFile string  `json:"diffFile,omitempty"`
	// the capture and the diff were kept (--keep-screenshots)
	Kept bool `json:"kept,omitempty"`
}

func reply(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(v)
}

func replyErr(w http.ResponseWriter, status int, err error) {
	reply(w, status, map[string]string{"error": err.Error()})
}

// local guards the endpoints the runner uses to drive the browser: hover,
// click, key and snapshot. Each of them does one fixed thing, since there is no
// generic proxy to the DevTools protocol, and they only accept a POST sent to
// the server's own host:port, from its own origin when the browser sends one.
// Without this check, any page open in the user's browser could post to
// 127.0.0.1 and make the test browser click, type or write screenshots.
func (s *server) local(w http.ResponseWriter, r *http.Request) bool {
	if r.Method != http.MethodPost {
		replyErr(w, http.StatusMethodNotAllowed, errors.MethodNotAllowed(r.Method, "POST"))
		return false
	}
	if s.host != "" && r.Host != s.host {
		replyErr(w, http.StatusForbidden, errors.HostNotAllowed(r.Host))
		return false
	}
	if o := r.Header.Get("Origin"); o != "" && s.host != "" && o != "http://"+s.host {
		replyErr(w, http.StatusForbidden, errors.OriginNotAllowed(o))
		return false
	}
	return true
}

func (s *server) cdpClient(ctx context.Context) (*cdp, error) {
	s.mu.Lock()
	b := s.br
	s.mu.Unlock()
	if b == nil {
		return nil, errors.BrowserNotReady()
	}
	return b.cdp(ctx)
}

func (s *server) hover(w http.ResponseWriter, r *http.Request) {
	if !s.local(w, r) {
		return
	}
	var req hoverRequest
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<10)).Decode(&req); err != nil {
		replyErr(w, http.StatusBadRequest, errors.BadRequest())
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
	defer cancel()
	c, err := s.cdpClient(ctx)
	if err != nil {
		replyErr(w, http.StatusServiceUnavailable, err)
		return
	}
	if err := c.MoveMouse(ctx, req.X, req.Y); err != nil {
		replyErr(w, http.StatusBadGateway, errors.HoverFailed(err))
		return
	}
	reply(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *server) click(w http.ResponseWriter, r *http.Request) {
	if !s.local(w, r) {
		return
	}
	var req hoverRequest
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<10)).Decode(&req); err != nil {
		replyErr(w, http.StatusBadRequest, errors.BadRequest())
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
	defer cancel()
	c, err := s.cdpClient(ctx)
	if err != nil {
		replyErr(w, http.StatusServiceUnavailable, err)
		return
	}
	if err := c.Click(ctx, req.X, req.Y); err != nil {
		replyErr(w, http.StatusBadGateway, errors.ClickFailed(err))
		return
	}
	reply(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *server) key(w http.ResponseWriter, r *http.Request) {
	if !s.local(w, r) {
		return
	}
	var k keySpec
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<10)).Decode(&k); err != nil {
		replyErr(w, http.StatusBadRequest, errors.BadRequest())
		return
	}
	if k.Key == "" || len(k.Key) > 32 || len(k.Code) > 32 || len(k.Text) > 8 || k.VK < 0 || k.VK > 255 || k.Modifiers < 0 || k.Modifiers > 15 {
		replyErr(w, http.StatusBadRequest, errors.InvalidKey())
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
	defer cancel()
	c, err := s.cdpClient(ctx)
	if err != nil {
		replyErr(w, http.StatusServiceUnavailable, err)
		return
	}
	if err := c.PressKey(ctx, k); err != nil {
		replyErr(w, http.StatusBadGateway, errors.KeyPressFailed(err))
		return
	}
	reply(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *server) suiteFile(rel string) (string, bool) {
	for _, su := range s.manifest.Suites {
		if su.File == rel {
			return rel, true
		}
	}
	return "", false
}

// snapshotPaths places a screenshot at <dir>/<test file without .pierrot>/<name>.png.
// Baselines go to baselineDir, in the Pierrot cache, and the capture and diff
// of a failure (<name>.actual.png, <name>.diff.png) to failDir, which is empty
// unless --keep-screenshots asked for them; nothing is ever written inside the
// project. The test path comes from the runner, so leading slashes and drive
// letters are dropped and a path that climbs out with ".." is rejected.
func snapshotPaths(baselineDir, failDir, testRel, name string) (baseline, actual, diff string, err error) {
	stem := filepath.FromSlash(strings.TrimSuffix(testRel, filepath.Ext(testRel)))
	stem = strings.TrimLeft(stem, `/\`)
	if v := filepath.VolumeName(stem); v != "" {
		stem = strings.TrimPrefix(stem, v)
	}
	under := func(root string) (string, error) {
		p := filepath.Join(root, stem)
		if rel, err := filepath.Rel(root, p); err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
			return "", errors.SnapshotPath(testRel)
		}
		return p, nil
	}
	bd, err := under(baselineDir)
	if err != nil {
		return "", "", "", err
	}
	baseline = filepath.Join(bd, name+".png")
	if failDir != "" {
		fd, err := under(failDir)
		if err != nil {
			return "", "", "", err
		}
		actual, diff = filepath.Join(fd, name+".actual.png"), filepath.Join(fd, name+".diff.png")
	}
	return baseline, actual, diff, nil
}

func human(path string) string {
	if home, err := os.UserHomeDir(); err == nil && home != "" {
		if rel, err := filepath.Rel(home, path); err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
			return "~/" + filepath.ToSlash(rel)
		}
	}
	return path
}

func writePNG(path string, data []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return os.WriteFile(path, data, 0o644)
}

func (s *server) snapshot(w http.ResponseWriter, r *http.Request) {
	if !s.local(w, r) {
		return
	}
	var req snapshotRequest
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<12)).Decode(&req); err != nil {
		replyErr(w, http.StatusBadRequest, errors.BadRequest())
		return
	}
	testFile, ok := s.suiteFile(req.Suite)
	if !ok {
		replyErr(w, http.StatusBadRequest, errors.UnknownTestFile())
		return
	}
	if !snapshotName.MatchString(req.Name) {
		replyErr(w, http.StatusBadRequest, errors.ScreenshotName())
		return
	}
	if req.Width < 1 || req.Height < 1 || req.Width > 10000 || req.Height > 10000 {
		replyErr(w, http.StatusBadRequest, errors.CaptureRegion(req.Width, req.Height))
		return
	}
	limit := defaultMaxDiffRatio
	if req.MaxDiffRatio != nil {
		limit = *req.MaxDiffRatio
		if limit < 0 || limit > 1 {
			replyErr(w, http.StatusBadRequest, errors.MaxDiffRatio(limit))
			return
		}
	}

	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()
	c, err := s.cdpClient(ctx)
	if err != nil {
		replyErr(w, http.StatusServiceUnavailable, err)
		return
	}
	var vp *[2]int
	if req.Resize {
		if req.ViewportW < 1 || req.ViewportH < 1 || req.ViewportW > 10000 || req.ViewportH > 10000 {
			replyErr(w, http.StatusBadRequest, errors.WindowSize())
			return
		}
		vp = &[2]int{req.ViewportW, req.ViewportH}
	}
	got, err := c.Screenshot(ctx, clipRect{req.X, req.Y, req.Width, req.Height}, vp)
	if err != nil {
		replyErr(w, http.StatusBadGateway, errors.ScreenshotFailed(err))
		return
	}

	res, err := s.compareSnapshot(testFile, req.Name, got, limit)
	if err != nil {
		replyErr(w, http.StatusInternalServerError, err)
		return
	}
	reply(w, http.StatusOK, res)
}

func (s *server) compareSnapshot(testRel, name string, got []byte, limit float64) (*snapshotResponse, error) {
	if s.shotErr != nil || s.shotDir == "" {
		return nil, errors.ScreenshotCache(s.shotErr)
	}
	failDir := ""
	if s.keepFail {
		failDir = s.failDir
	}
	baseline, actual, diff, err := snapshotPaths(s.shotDir, failDir, testRel, name)
	if err != nil {
		return nil, err
	}
	res := &snapshotResponse{Baseline: human(baseline), Limit: limit}
	fail := failure{actual: actual, diff: diff}

	wantBytes, err := os.ReadFile(baseline)
	switch {
	case os.IsNotExist(err):
		if s.update {
			res.Status = "created"
			return res, writePNG(baseline, got)
		}
		if os.Getenv("CI") != "" {
			res.Status = "missing"
			res.Message = errors.BaselineMissingInCI(human(s.shotDir)).Error()
			return res, fail.keep(res, got, nil)
		}
		res.Status = "created"
		return res, writePNG(baseline, got)
	case err != nil:
		return nil, err
	}

	if s.update {
		if bytes.Equal(wantBytes, got) {
			res.Status = "match"
			return res, nil
		}
		res.Status = "updated"
		return res, writePNG(baseline, got)
	}

	want, err := png.Decode(bytes.NewReader(wantBytes))
	if err != nil {
		return nil, errors.BaselineNotPNG(human(baseline), err)
	}
	cur, err := png.Decode(bytes.NewReader(got))
	if err != nil {
		return nil, errors.ScreenshotNotPNG(err)
	}
	d := compareImages(want, cur)
	res.Diff, res.Total = d.Diff, d.Total
	switch {
	case d.SizeMismatch:
		res.Status = "mismatch"
		res.Message = errors.SnapshotSize(dims(want), dims(cur)).Error()
	case d.ratio() <= limit:
		res.Status = "match"
		return res, nil
	default:
		res.Ratio = d.ratio()
		res.Status = "mismatch"
	}
	return res, fail.keep(res, got, d.Image)
}

type failure struct{ actual, diff string }

func (f failure) keep(res *snapshotResponse, data []byte, d *image.NRGBA) error {
	if f.actual == "" {
		return nil
	}
	if err := writePNG(f.actual, data); err != nil {
		return err
	}
	res.Actual, res.Kept = human(f.actual), true
	if d == nil {
		return nil
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, d); err != nil {
		return err
	}
	if err := writePNG(f.diff, buf.Bytes()); err != nil {
		return err
	}
	res.DiffFile = human(f.diff)
	return nil
}

func dims(img image.Image) string {
	b := img.Bounds()
	return fmt.Sprintf("%dx%d", b.Dx(), b.Dy())
}
