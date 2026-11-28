package usecase

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"

	buildsvc "github.com/ViitoJooj/pierrot/internal/commands/build/services"
	devsvc "github.com/ViitoJooj/pierrot/internal/commands/dev/services"
	initsvc "github.com/ViitoJooj/pierrot/internal/commands/init/services"
	contracts "github.com/ViitoJooj/pierrot/internal/commands/tauri/contracts"
	services "github.com/ViitoJooj/pierrot/internal/commands/tauri/services"
	"github.com/ViitoJooj/pierrot/internal/entities"
	services2 "github.com/ViitoJooj/pierrot/internal/services"
	"github.com/ViitoJooj/pierrot/internal/utils"
	"github.com/spf13/cobra"
)

func newService() contracts.TauriContract { return services.NewTauriService() }

func ExecInit(cmd *cobra.Command, args []string) {
	if _, err := loadOrScaffold(); err != nil {
		log.Fatal(err)
	}
	if err := newService().Init("."); err != nil {
		log.Fatal(err)
	}
	fmt.Println("src-tauri/src/main.rs criado. O tauri.conf.json e o Cargo.toml são gerados no cache a partir do settings.json (seção \"tauri\").")
	fmt.Println("Rode `pierrot tauri dev`.")
}

// ExecDev serve o site no próprio processo e abre a janela do Tauri apontando para ele.
func ExecDev(cmd *cobra.Command, args []string) {
	settings, err := utils.LoadSettings()
	if err != nil {
		log.Fatal(err)
	}
	settings.GetDev().SetOpen(false)
	settings.GetDev().SetStrictPort(true) // o devUrl do Tauri é fixo
	svc := newService()
	dir, err := svc.Generate(".", settings)
	if err != nil {
		log.Fatal(err)
	}

	ctx, stop := context.WithCancel(context.Background())
	defer stop()
	serveErr := make(chan error, 1)
	go func() { serveErr <- devsvc.NewDevService().Serve(ctx, ".", settings) }()

	// se o servidor cair (porta ocupada, erro), o tauri-cli ficaria esperando o devUrl para sempre
	runCtx, cancelRun := context.WithCancel(ctx)
	var serveFailed atomic.Bool
	go func() {
		if err := <-serveErr; err != nil {
			log.Println(err)
			serveFailed.Store(true)
			cancelRun()
		}
	}()
	err = svc.Run(runCtx, dir, "dev", args, runOpts(cmd, "."))
	stop()
	if serveFailed.Load() {
		os.Exit(1) // o erro do servidor já foi impresso
	}
	if err != nil {
		log.Fatal(err)
	}
}

// ExecBuild compila o site para o Tauri (build --tauri) e roda o cargo tauri build.
func ExecBuild(cmd *cobra.Command, args []string) {
	settings, err := utils.LoadSettings()
	if err != nil {
		log.Fatal(err)
	}
	settings.GetPrd().Tauri = true
	root, err := os.Getwd()
	if err != nil {
		log.Fatal(err)
	}
	b := buildsvc.NewBuildService()
	outputs, warnings, err := b.Compile(root, settings)
	if err != nil {
		log.Fatal(err)
	}
	outDir, err := b.OutputDir(root, settings)
	if err != nil {
		log.Fatal(err)
	}
	if err := b.Write(outDir, outputs); err != nil {
		log.Fatal(err)
	}
	for _, w := range warnings {
		fmt.Println("aviso:", w)
	}
	svc := newService()
	dir, err := svc.Generate(root, settings)
	if err != nil {
		log.Fatal(err)
	}
	if err := svc.Run(context.Background(), dir, "build", args, runOpts(cmd, root)); err != nil {
		log.Fatal(err)
	}
}

// loadOrScaffold: numa pasta vazia, cria o projeto Pierrot junto com o src-tauri.
// Numa pasta com arquivos e sem settings, não mexe em nada (não é um projeto).
func loadOrScaffold() (*entities.Settings, error) {
	settings, err := utils.LoadSettings()
	if !errors.Is(err, utils.ErrNoSettings) || !dirEmpty(".") {
		return settings, err
	}
	if err := initsvc.NewProjectService().CreateDesktop("."); err != nil {
		return nil, err
	}
	fmt.Println("Pasta vazia: criei também o projeto Pierrot (settings.json e src/).")
	return utils.LoadSettings()
}

func dirEmpty(dir string) bool {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return false
	}
	for _, e := range entries {
		if !strings.HasPrefix(e.Name(), ".") {
			return false
		}
	}
	return true
}

// runOpts: o --verbose mostra a saída do cargo tauri como ela vem.
func runOpts(cmd *cobra.Command, root string) contracts.RunOpts {
	verbose, _ := cmd.Flags().GetBool("verbose")
	if abs, err := filepath.Abs(root); err == nil {
		root = abs
	}
	return contracts.RunOpts{Root: root, Verbose: verbose}
}

// ExecTypes escreve em JSON as declarações TypeScript dos comandos e tipos Rust do
// projeto (a extensão do VS Code usa isto para o autocompletar e os tipos).
func ExecTypes(cmd *cobra.Command, args []string) {
	b, err := json.Marshal(services2.BuildRustTS(services2.LoadRustIndex(".")))
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println(string(b))
}
