package entities

// TestTarget é o arquivo que um `<nome>_test.pierrot` exercita: o que tem o
// mesmo nome, ao lado dele.
type TestTarget struct {
	Path string // caminho absoluto
	Kind string // pierrot, html, css, script ou file
}

// TestCase é uma função de topo do arquivo de teste. WithTarget diz que ela
// recebe o target (tem um parâmetro) e testa a página; sem parâmetro, testa só
// funções.
type TestCase struct {
	Name       string
	WithTarget bool
	Line       int
}

// TestSuite é um arquivo `_test.pierrot` compilado.
type TestSuite struct {
	File  string
	Tests []TestCase
	// Target é nil quando nenhum teste recebe o target.
	Target *TestTarget
	// Bundle é um módulo ES com `export const __tests`.
	Bundle []byte
	// Origins são as origens (http://host:porta) de valores lidos por get.Env
	// que são URLs: no teste, apontam para o servidor local.
	Origins []string
}

type TestOptions struct {
	Paths   []string
	Wait    int // ms que ações e expect esperam o elemento/estado
	Timeout int // ms por teste
	Browser string
	Headed  bool
	Filter  string
	Seed    int64

	UpdateSnapshots bool // regrava os baselines de toMatchScreenshot
	KeepScreenshots bool // guarda a captura e o diff das falhas de toMatchScreenshot
}

type TestSummary struct {
	Files   int
	Passed  int
	Failed  int
	Seed    int64
	Aborted string
}

func (s *TestSummary) Ok() bool { return s.Failed == 0 && s.Aborted == "" }
