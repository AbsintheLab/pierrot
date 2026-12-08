# Developer guide

This guide is for people who are going to **work on the Pierrot code** (the CLI and the compiler), not for people who use Pierrot to build a site. To use Pierrot, see the [README.md](../README.md) and the guides in `docs/`.

---

## 1. Prerequisites

| Tool | Version | What for |
| --- | --- | --- |
| Go | `1.27.4` (pinned in `.tool-versions` and `go.mod`) | building, testing, and running the CLI |
| Git | any recent version | cloning the project |
| GNU Make | any recent version | the `Makefile` targets |
| Chromium or Chrome | any recent version | only for running `pierrot test` and the tests that use a browser |

If you do not specify one, Pierrot looks for a browser in this order: `chromium`, `chromium-browser`, `google-chrome`, `google-chrome-stable`, `chrome`, `brave-browser`, `brave`, `microsoft-edge`, `microsoft-edge-stable`, and `msedge`. It also checks the default install paths for each system. To choose another one, use `--browser` or the `PIERROT_BROWSER` variable.

---

## 2. Preparing the machine (`make preflight`)

The `preflight` target sets up the environment. It needs one of two options:

### 2.1. Debian or Ubuntu: `apt=true`

```bash
make preflight apt=true
```

Runs `apt-get update` and installs `git`, `make`, `curl`, `ca-certificates`, and `chromium`. Uses `sudo` when you are not root. If the system has no `apt-get`, the target stops with the message `apt-get not found`.

### 2.2. Any system with asdf: `asdf=true`

```bash
make preflight asdf=true
```

Requires `asdf` to be installed already (otherwise: `asdf not found`). Adds the `golang` plugin if it is not there yet, then runs `asdf install`, which reads `.tool-versions` and installs the exact Go version.

### 2.3. No option

```bash
make preflight
```

Installs nothing. It only prints `usage: make preflight apt=true and/or asdf=true`. You can use both options together if you want (`make preflight apt=true asdf=true`).

### 2.4. Windows

`preflight` was written for Linux and macOS (it uses `apt-get` and `asdf`). On Windows, install manually:

- Go `1.27.4`, from the official installer or whichever package manager you prefer.
- Git.
- Make (for example with Chocolatey, `choco install make`, or through Git Bash, if it includes `make` in your setup).
- Google Chrome or Microsoft Edge, which Pierrot also finds through the standard Windows paths.

The `Makefile` has a Windows branch (`install-bin` uses `copy` and `mkdir` from `cmd`), so it works in `cmd` or PowerShell, as long as `make` is on the PATH.

---

## 3. Cloning and checking the environment

```bash
git clone https://github.com/AbsintheLab/pierrot
cd pierrot
go version          # should show go1.27.4
make test           # runs all the Go tests
```

If `go version` shows a different version, use asdf (`asdf install`) or adjust the system Go before continuing. `go.mod` declares `go 1.27.4`, so other versions may refuse to build the project.

---

## 4. Makefile targets

| Command | What it does |
| --- | --- |
| `make build` | Builds the binary at `bin/pierrot` (on Windows, `bin/pierrot.exe`). |
| `make install-bin` | Builds and installs the binary into a global folder, replacing any existing one. |
| `make install-extension` | Empty target, reserved for extensions. |
| `make exec ARGS="..."` | Runs the CLI from source, without installing it. |
| `make test` | Runs `go test ./...`. |
| `make site` | Builds the website into `www/build`. |
| `make site-dev` | Serves the website. |
| `make preflight apt=true` / `asdf=true` | Prepares the environment (section 2). |

### 4.1. `make install-bin`

By default it installs to:

- Linux and macOS: `/usr/local/bin/pierrot`, with `sudo` when the folder is not writable.
- Windows: `$(ProgramFiles)\pierrot\pierrot.exe`.

To install somewhere else:

```bash
make install-bin BINDIR=/home/you/.local/bin
```

### 4.2. `make exec`

Runs the CLI straight from the code, useful for trying each command while you develop:

```bash
make exec ARGS="--version"
make exec ARGS="init site-test"
make exec ARGS="build"
make exec ARGS="dev --no-open"
```

Each call recompiles the CLI with `go run`, so it is slower than the installed binary.

### 4.3. `make test`

Passes flags to `go test` through the `TESTARGS` variable:

```bash
make test TESTARGS="-run TestName -v"
make test TESTARGS="./pkg/operator/compiler/... -count=1"
```

---

## 5. Project structure

```txt
cmd/cli/             entry point (main); imports the commands from internal/tui
internal/tui/        CLI commands, one package per command
pkg/operator/        the compiler and everything it uses
pkg/errors/          error and warning messages, one function per message
pkg/bubbletea/       loading bar used by the commands
pkg/templates/       embedded files that `pierrot init` writes
docs/                guides for people who use Pierrot
www/                 the website, built with Pierrot
```

### 5.1. A command in `internal/tui`

Each command (`build`, `dev`, `init`, `download`, `test`, `cache`) follows the same file split:

| File | Role |
| --- | --- |
| `root.go` | Defines the cobra command: name, description, arguments, and flags. |
| `usecases.go` | The `exec` function, which cobra calls. Orchestrates the work. |
| `services.go` | The command's logic, without depending on the interface. |
| `view.go` | The visual part (bubbletea), when the command has an interface. |

When you create a new command, register it with `tui.AddCommand` in the `init()` of `root.go`, and import the package in `cmd/cli/main.go`.

### 5.2. The compiler in `pkg/operator`

| Package | Role |
| --- | --- |
| `facade.go` | The only public entry point: `FileCompiler` and `TreeCompiler`. |
| `compiler/` | Parser, tokenizer, type checking, assembly of the pages and of the output CSS, JS, and HTML. |
| `entities/` | Shared data types (`Settings`, `Project`, `Node`, `Diag`...). |
| `settings/` | Reading and writing `settings.*` (JSON, YAML, XML). |
| `home/` | The Pierrot folder (`PIERROT_HOME`). |
| `npm/` | Resolution, download, and extraction of npm packages for the lib. |
| `output/` | Writing the generated files (to disk or to memory). |

Compilation errors are `entities.Diag` values, with a position (file, line, column). The messages come from `pkg/errors`, so the text lives in one place.

### 5.3. Test files

Each package has its own `*_test.go` files, next to the code. The compilation tests write `.pierrot` files inside a temporary folder (`t.TempDir()`), and do not depend on an example project.

---

## 6. Isolated environment for testing

The commands write to `~/pierrot` (libraries and cache). To keep this apart from your everyday environment, point to another folder:

```bash
export PIERROT_HOME=/tmp/pierrot-dev    # Linux and macOS
set PIERROT_HOME=%TEMP%\pierrot-dev     # Windows (cmd)
$env:PIERROT_HOME = "$env:TEMP\pierrot-dev"   # Windows (PowerShell)
```

To clear the cache without deleting the libraries, use `pierrot cache clean`.

---

## 7. Code conventions

These are the rules the project follows. Check them before opening a pull request.

- **Cognitive complexity up to 15 per function** (SonarQube default). Break large functions into helpers.
- **Literals repeated three times or more become constants.**
- **At most 7 parameters per function.** Unused parameters and receivers must be removed.
- **Errors are not silently ignored.** When ignoring one is intentional, use `_ =` with a comment explaining why.
- **No files that only contain a package comment** (no empty `doc.go`). The package comment goes in the main file.
- **The facade only exposes what is public.** `pkg/operator/facade.go` has only `FileCompiler`, `TreeCompiler`, and `Result`. The logic lives in the subpackages.
- **Compiler refactors must keep the output identical.** Before and after the change, compile the same project and compare the files byte by byte.

Useful tools for checking these rules: `golangci-lint` with `gocognit`, `goconst`, `revive`, `staticcheck`, `errcheck`, and `unused`. The `Makefile` does not run the linter, so run it manually.

---

## 8. Before opening a pull request

1. `make test` passes.
2. If you changed the compiler: the output for an example project has not changed (or the change is intended and explained).
3. If you changed a command: run `make exec ARGS="<command>"` and check both the success and the error output.
4. New error messages go into `pkg/errors`, as a named function.
5. If the change alters the syntax or the settings, update the matching guide in `docs/` and the `README.md`.

---

## 9. Common problems

| Symptom | Likely cause | How to fix it |
| --- | --- | --- |
| `go version` shows a different version | System Go is not `1.27.4` | `asdf install`, or install the right version |
| `pierrot test` cannot find the browser | Chromium not installed or not on the PATH | Install it, or pass `--browser <path>` |
| `make preflight` says `apt-get not found` | The system is not Debian or Ubuntu | Use `asdf=true` or install the tools by hand |
| `make install-bin` fails with a permission error | `/usr/local/bin` is not writable | Use `BINDIR` pointing to a folder you own |
| `make` is not recognized on Windows | Make is not installed | Install Make (section 2.4) |
