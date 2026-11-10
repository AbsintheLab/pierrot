package utils

import (
	"context"
	"os"
	"os/signal"
	"syscall"
	"time"
)

// InterruptGrace é quanto tempo o programa tem para encerrar sozinho depois do
// primeiro Ctrl+C antes de ser derrubado à força.
var InterruptGrace = 3 * time.Second

// exit existe para os testes não matarem o processo de teste.
var exit = os.Exit

// InterruptContext devolve um contexto cancelado no primeiro Ctrl+C (ou
// SIGTERM), para o comando encerrar com calma. Diferente de
// signal.NotifyContext, não deixa o programa preso se o encerramento
// travar (um build lento, uma rede que não responde):
//   - um segundo Ctrl+C mata o processo na hora (o comportamento padrão volta);
//   - passado InterruptGrace sem o programa sair, ele sai com código 130.
//
// Quem chama deve chamar a função devolvida ao terminar.
func InterruptContext() (context.Context, context.CancelFunc) {
	ctx, cancel := context.WithCancel(context.Background())
	ch := make(chan os.Signal, 1)
	signal.Notify(ch, os.Interrupt, syscall.SIGTERM)
	go func() {
		select {
		case <-ch:
			signal.Reset(os.Interrupt, syscall.SIGTERM)
			cancel()
			time.AfterFunc(InterruptGrace, func() { exit(130) })
		case <-ctx.Done():
		}
	}()
	return ctx, func() {
		signal.Stop(ch)
		cancel()
	}
}
