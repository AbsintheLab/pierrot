package commands_test_services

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
)

// Os dois endpoints abaixo só existem para o runner. Cada um faz uma coisa
// fixa (não há proxy genérico para o protocolo do navegador) e recusa pedidos
// que não venham do próprio servidor de teste: uma página qualquer aberta no
// navegador do usuário não pode mandar o navegador de teste fazer nada.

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
	Status   string  `json:"status"` // match, created, updated, mismatch, missing
	Message  string  `json:"message,omitempty"`
	Diff     int     `json:"diff,omitempty"`
	Total    int     `json:"total,omitempty"`
	Ratio    float64 `json:"ratio,omitempty"`
	Limit    float64 `json:"limit,omitempty"`
	Baseline string  `json:"baseline,omitempty"`
	Actual   string  `json:"actual,omitempty"`
	DiffFile string  `json:"diffFile,omitempty"`
	Kept     bool    `json:"kept,omitempty"` // a captura e o diff foram guardados (--keep-screenshots)
}

func reply(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(v)
}

func replyErr(w http.ResponseWriter, status int, format string, a ...any) {
	reply(w, status, map[string]string{"error": fmt.Sprintf(format, a...)})
}

// local confere que o pedido é um POST do runner, no endereço do servidor.
func (s *server) local(w http.ResponseWriter, r *http.Request) bool {
	if r.Method != http.MethodPost {
		replyErr(w, http.StatusMethodNotAllowed, "use POST")
		return false
	}
	if s.host != "" && r.Host != s.host {
		replyErr(w, http.StatusForbidden, "host não permitido")
		return false
	}
	if o := r.Header.Get("Origin"); o != "" && s.host != "" && o != "http://"+s.host {
		replyErr(w, http.StatusForbidden, "origem não permitida")
		return false
	}
	return true
}

func (s *server) cdpClient(ctx context.Context) (*cdp, error) {
	s.mu.Lock()
	b := s.br
	s.mu.Unlock()
	if b == nil {
		return nil, fmt.Errorf("o navegador ainda não está pronto")
	}
	return b.cdp(ctx)
}

func (s *server) hover(w http.ResponseWriter, r *http.Request) {
	if !s.local(w, r) {
		return
	}
	var req hoverRequest
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<10)).Decode(&req); err != nil {
		replyErr(w, http.StatusBadRequest, "pedido inválido")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
	defer cancel()
	c, err := s.cdpClient(ctx)
	if err != nil {
		replyErr(w, http.StatusServiceUnavailable, "%v", err)
		return
	}
	if err := c.MoveMouse(ctx, req.X, req.Y); err != nil {
		replyErr(w, http.StatusBadGateway, "hover: %v", err)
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
		replyErr(w, http.StatusBadRequest, "pedido inválido")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
	defer cancel()
	c, err := s.cdpClient(ctx)
	if err != nil {
		replyErr(w, http.StatusServiceUnavailable, "%v", err)
		return
	}
	if err := c.Click(ctx, req.X, req.Y); err != nil {
		replyErr(w, http.StatusBadGateway, "clique: %v", err)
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
		replyErr(w, http.StatusBadRequest, "pedido inválido")
		return
	}
	if k.Key == "" || len(k.Key) > 32 || len(k.Code) > 32 || len(k.Text) > 8 || k.VK < 0 || k.VK > 255 || k.Modifiers < 0 || k.Modifiers > 15 {
		replyErr(w, http.StatusBadRequest, "tecla inválida")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
	defer cancel()
	c, err := s.cdpClient(ctx)
	if err != nil {
		replyErr(w, http.StatusServiceUnavailable, "%v", err)
		return
	}
	if err := c.PressKey(ctx, k); err != nil {
		replyErr(w, http.StatusBadGateway, "tecla: %v", err)
		return
	}
	reply(w, http.StatusOK, map[string]bool{"ok": true})
}

// suiteFile confere que o arquivo de teste é um dos que estão rodando e devolve o
// caminho dele relativo ao projeto, como está no manifesto.
func (s *server) suiteFile(rel string) (string, bool) {
	for _, su := range s.manifest.Suites {
		if su.File == rel {
			return rel, true
		}
	}
	return "", false
}

// snapshotPaths: <pasta>/<arquivo de teste sem .pierrot>/<nome>.png. O baseline fica no cache do
// pierrot e a captura/diff das falhas em outra pasta, nunca dentro do projeto.
func snapshotPaths(baselineDir, failDir, testRel, name string) (baseline, actual, diff string, err error) {
	stem := filepath.FromSlash(strings.TrimSuffix(testRel, filepath.Ext(testRel)))
	stem = strings.TrimLeft(stem, `/\`)
	if v := filepath.VolumeName(stem); v != "" {
		stem = strings.TrimPrefix(stem, v)
	}
	under := func(root string) (string, error) {
		p := filepath.Join(root, stem)
		if rel, err := filepath.Rel(root, p); err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
			return "", fmt.Errorf("caminho de teste inválido: %s", testRel)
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

// human troca a pasta do usuário por ~ nas mensagens.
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
		replyErr(w, http.StatusBadRequest, "pedido inválido")
		return
	}
	testFile, ok := s.suiteFile(req.Suite)
	if !ok {
		replyErr(w, http.StatusBadRequest, "arquivo de teste desconhecido")
		return
	}
	if !snapshotName.MatchString(req.Name) {
		replyErr(w, http.StatusBadRequest, "nome de screenshot inválido: use letras, números, ponto, hífen e _ (até 80 caracteres)")
		return
	}
	if req.Width < 1 || req.Height < 1 || req.Width > 10000 || req.Height > 10000 {
		replyErr(w, http.StatusBadRequest, "região de captura inválida (%gx%g)", req.Width, req.Height)
		return
	}
	limit := defaultMaxDiffRatio
	if req.MaxDiffRatio != nil {
		limit = *req.MaxDiffRatio
		if limit < 0 || limit > 1 {
			replyErr(w, http.StatusBadRequest, "maxDiffRatio tem que estar entre 0 e 1")
			return
		}
	}

	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()
	c, err := s.cdpClient(ctx)
	if err != nil {
		replyErr(w, http.StatusServiceUnavailable, "%v", err)
		return
	}
	var vp *[2]int
	if req.Resize {
		if req.ViewportW < 1 || req.ViewportH < 1 || req.ViewportW > 10000 || req.ViewportH > 10000 {
			replyErr(w, http.StatusBadRequest, "tamanho de janela inválido")
			return
		}
		vp = &[2]int{req.ViewportW, req.ViewportH}
	}
	got, err := c.Screenshot(ctx, clipRect{req.X, req.Y, req.Width, req.Height}, vp)
	if err != nil {
		replyErr(w, http.StatusBadGateway, "screenshot: %v", err)
		return
	}

	res, err := s.compareSnapshot(testFile, req.Name, got, limit)
	if err != nil {
		replyErr(w, http.StatusInternalServerError, "%v", err)
		return
	}
	reply(w, http.StatusOK, res)
}

func (s *server) compareSnapshot(testRel, name string, got []byte, limit float64) (*snapshotResponse, error) {
	if s.shotErr != nil || s.shotDir == "" {
		return nil, fmt.Errorf("não consegui achar a pasta de cache dos screenshots: %v", s.shotErr)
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

	// Captura e diff só são gravados com --keep-screenshots: sem a flag nada sobra depois dos testes.
	keep := func(data []byte, d *image.NRGBA) error {
		if actual == "" {
			return nil
		}
		if err := writePNG(actual, data); err != nil {
			return err
		}
		res.Actual, res.Kept = human(actual), true
		if d == nil {
			return nil
		}
		var buf bytes.Buffer
		if err := png.Encode(&buf, d); err != nil {
			return err
		}
		if err := writePNG(diff, buf.Bytes()); err != nil {
			return err
		}
		res.DiffFile = human(diff)
		return nil
	}

	wantBytes, err := os.ReadFile(baseline)
	switch {
	case os.IsNotExist(err):
		if s.update {
			res.Status = "created"
			return res, writePNG(baseline, got)
		}
		if os.Getenv("CI") != "" {
			res.Status = "missing"
			res.Message = "a variável CI está definida e este projeto ainda não tem baseline no cache. Restaure a pasta " + human(s.shotDir) + " do cache do pipeline ou gere os baselines com `pierrot test -u`"
			return res, keep(got, nil)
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
		return nil, fmt.Errorf("o baseline %s não é um PNG válido (apague-o ou rode `pierrot test -u`): %w", human(baseline), err)
	}
	cur, err := png.Decode(bytes.NewReader(got))
	if err != nil {
		return nil, fmt.Errorf("a captura não é um PNG válido: %w", err)
	}
	d := compareImages(want, cur)
	res.Diff, res.Total = d.Diff, d.Total
	switch {
	case d.SizeMismatch:
		res.Status = "mismatch"
		res.Message = fmt.Sprintf("tamanho diferente: baseline %s, atual %s", dims(want), dims(cur))
	case d.ratio() <= limit:
		res.Status = "match"
		return res, nil
	default:
		res.Ratio = d.ratio()
		res.Status = "mismatch"
	}
	return res, keep(got, d.Image)
}

func dims(img image.Image) string {
	b := img.Bounds()
	return fmt.Sprintf("%dx%d", b.Dx(), b.Dy())
}
