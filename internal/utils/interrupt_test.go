package utils

import (
	"syscall"
	"testing"
	"time"
)

func TestInterruptContextCancelsAndForcesExit(t *testing.T) {
	code := make(chan int, 1)
	oldExit, oldGrace := exit, InterruptGrace
	exit, InterruptGrace = func(c int) { code <- c }, 50*time.Millisecond
	defer func() { exit, InterruptGrace = oldExit, oldGrace }()

	ctx, stop := InterruptContext()
	defer stop()
	select {
	case <-ctx.Done():
		t.Fatal("o contexto não devia estar cancelado antes do sinal")
	default:
	}

	// o sinal vai para este mesmo processo; InterruptContext o intercepta
	if err := syscall.Kill(syscall.Getpid(), syscall.SIGINT); err != nil {
		t.Fatal(err)
	}
	select {
	case <-ctx.Done():
	case <-time.After(2 * time.Second):
		t.Fatal("Ctrl+C não cancelou o contexto")
	}
	select {
	case c := <-code:
		if c != 130 {
			t.Errorf("código de saída %d, esperava 130", c)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("sem o programa sair, o limite de graça devia forçar a saída")
	}
}

func TestInterruptContextStopWithoutSignal(t *testing.T) {
	code := make(chan int, 1)
	oldExit, oldGrace := exit, InterruptGrace
	exit, InterruptGrace = func(c int) { code <- c }, 20*time.Millisecond
	defer func() { exit, InterruptGrace = oldExit, oldGrace }()

	ctx, stop := InterruptContext()
	stop()
	<-ctx.Done()
	select {
	case <-code:
		t.Fatal("encerrar normalmente não pode forçar a saída")
	case <-time.After(150 * time.Millisecond):
	}
}
