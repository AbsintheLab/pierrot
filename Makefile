# Binary name, package to build and local build output.
BIN        := pierrot
PKG        := ./cmd/cli
BUILD_DIR  := bin

# Detect the host OS. Windows sets OS=Windows_NT; everything else is
# reported by uname -s (Linux, Darwin, FreeBSD).
ifeq ($(OS),Windows_NT)
    HOST_OS := windows
else
    UNAME_S := $(shell uname -s 2>/dev/null)
    ifeq ($(UNAME_S),Linux)
        HOST_OS := linux
    else ifeq ($(UNAME_S),Darwin)
        HOST_OS := darwin
    else ifeq ($(UNAME_S),FreeBSD)
        HOST_OS := freebsd
    else
        $(error unsupported operating system: $(UNAME_S))
    endif
endif

# Global install directory per OS. Override with: make install-bin BINDIR=...
ifeq ($(HOST_OS),windows)
    EXE    := .exe
    BINDIR ?= $(ProgramFiles)\pierrot
else
    EXE    :=
    BINDIR ?= /usr/local/bin
endif

BIN_PATH := $(BUILD_DIR)/$(BIN)$(EXE)

.PHONY: build install-bin install-extension preflight exec test site site-dev

build:
	go build -o $(BIN_PATH) $(PKG)

# Builds the binary and installs it globally, replacing any existing one.
install-bin: build
ifeq ($(HOST_OS),windows)
	@if not exist "$(BINDIR)" mkdir "$(BINDIR)"
	@copy /Y "$(subst /,\,$(BIN_PATH))" "$(BINDIR)\$(BIN).exe"
else
	@set -e; \
	SUDO=""; \
	if [ ! -w "$(BINDIR)" ]; then SUDO="sudo"; fi; \
	$$SUDO mkdir -p "$(BINDIR)"; \
	$$SUDO install -m 0755 "$(BIN_PATH)" "$(BINDIR)/$(BIN)"; \
	echo "installed $(BINDIR)/$(BIN)"
endif

install-extension:

# Sets up this machine to work on the project.
#   make preflight apt=true    installs system packages (Debian/Ubuntu)
#   make preflight asdf=true   installs the toolchain pinned in .tool-versions
asdf ?= false
apt  ?= false

preflight:
ifeq ($(apt),true)
	@command -v apt-get >/dev/null 2>&1 || { echo "apt-get not found: apt=true needs a Debian or Ubuntu system"; exit 1; }
	@set -e; \
	SUDO=""; \
	if [ "$$(id -u)" -ne 0 ]; then SUDO="sudo"; fi; \
	$$SUDO apt-get update; \
	$$SUDO apt-get install -y git make curl ca-certificates chromium
endif
ifeq ($(asdf),true)
	@command -v asdf >/dev/null 2>&1 || { echo "asdf not found: install it first, see https://asdf-vm.com"; exit 1; }
	@asdf plugin list | grep -qx golang || asdf plugin add golang
	asdf install
endif
ifeq ($(filter true,$(asdf) $(apt)),)
	@echo "usage: make preflight apt=true and/or asdf=true"
endif

# Runs the CLI from source without installing it. Pass the arguments in ARGS:
#   make exec ARGS="build"
#   make exec ARGS="build pages/index.pierrot"
ARGS ?=

exec:
	go run $(PKG) $(ARGS)

# Runs every Go test in the project. Extra go test flags go in TESTARGS:
#   make test TESTARGS="-run TestNome -v"
TESTARGS ?=

test:
	go test ./... $(TESTARGS)

# The website in www/.
#   make site        builds it into www/build
#   make site-dev    starts the dev server
site:
	cd www && go run ../cmd/cli build

site-dev:
	cd www && go run ../cmd/cli dev
