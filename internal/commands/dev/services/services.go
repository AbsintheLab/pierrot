package commands_dev_services

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"time"

	"github.com/ViitoJooj/pierrot/internal/entities"
)

type DevService struct {
	logf func(format string, a ...any)
}

func NewDevService() *DevService {
	return &DevService{logf: func(f string, a ...any) {
		fmt.Printf(time.Now().Format("15:04:05")+" "+f+"\n", a...)
	}}
}

func listen(host, port string, strict bool) (net.Listener, error) {
	if host == "" {
		host = "localhost"
	}
	if port == "" {
		port = "3000"
	}
	var n int
	if _, err := fmt.Sscanf(port, "%d", &n); err != nil || n < 0 || n > 65535 {
		return nil, fmt.Errorf("porta inválida: %q", port)
	}
	tries := 21
	if strict || n == 0 {
		tries = 1
	}
	var lastErr error
	for i := 0; i < tries; i++ {
		ln, err := net.Listen("tcp", net.JoinHostPort(host, fmt.Sprint(n+i)))
		if err == nil {
			return ln, nil
		}
		lastErr = err
	}
	if strict {
		return nil, fmt.Errorf("a porta %s está ocupada (dev.strictPort ligado): %w", port, lastErr)
	}
	return nil, lastErr
}

func (s *DevService) Serve(ctx context.Context, root string, settings *entities.Settings) error {
	dev := settings.GetDev()
	ln, err := listen(dev.GetHost(), dev.GetPort(), dev.GetStrictPort())
	if err != nil {
		return err
	}
	return s.serveOn(ctx, ln, root, settings)
}

func (s *DevService) serveOn(ctx context.Context, ln net.Listener, root string, settings *entities.Settings) error {
	d := newDevServer(root, settings, s.logf)
	// o primeiro build pode demorar (fontes, libs, rede): Ctrl+C tem que
	// funcionar mesmo assim
	built := make(chan struct{})
	go func() { d.rebuild(); close(built) }()
	select {
	case <-built:
	case <-ctx.Done():
		ln.Close()
		return nil
	}

	srv := &http.Server{Handler: d.handler(), ReadHeaderTimeout: 10 * time.Second}
	url := "http://" + ln.Addr().String()
	if h := settings.GetDev().GetHost(); h == "" {
		url = "http://localhost:" + fmt.Sprint(ln.Addr().(*net.TCPAddr).Port)
	}
	s.logf("Pierrot dev em %s", url)
	if settings.GetDev().GetOpen() {
		if err := openBrowser(url); err != nil {
			s.logf("aviso: não consegui abrir o navegador: %v", err)
		}
	}

	errc := make(chan error, 1)
	go func() { errc <- srv.Serve(ln) }()
	watchErr := make(chan error, 1)
	wctx, stop := context.WithCancel(ctx)
	defer stop()
	go func() { watchErr <- watch(wctx, d) }()

	select {
	case err := <-errc:
		return err
	case err := <-watchErr:
		if err != nil {
			shutdown(srv, d)
			return err
		}
	case <-ctx.Done():
	}
	shutdown(srv, d)
	if err := <-errc; err != nil && !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}

func shutdown(srv *http.Server, d *devServer) {
	d.hub.close()
	c, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	srv.Shutdown(c)
}
