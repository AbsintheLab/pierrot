GOBIN_DIR := $(shell go env GOBIN)
ifeq ($(GOBIN_DIR),)
  GOBIN_DIR := $(shell go env GOPATH)/bin
endif

.PHONY: install
install:
	go build -o $(GOBIN_DIR)/pierrot$(EXE) $(CMD)
	@echo "instalado em $(GOBIN_DIR)/pierrot$(EXE)"

.PHONY: uninstall
uninstall:
	rm -f $(GOBIN_DIR)/pierrot$(EXE)

.PHONY: extension
extension:
	cd extension/vscode && npx --yes @vscode/vsce package --no-dependencies --allow-missing-repository --skip-license

# editor com CLI de extensões: code, codium ou cursor (sobrescreva com EDITOR_CLI=...)
EDITOR_CLI ?= $(firstword $(foreach c,code codium cursor,$(if $(shell command -v $(c) 2>/dev/null),$(c))))
EXT_VERSION = $(shell node -p "require('./extension/vscode/package.json').version")

.PHONY: extension-install
extension-install: extension
	@test -n "$(EDITOR_CLI)" || (echo "nenhum editor encontrado (code/codium/cursor); use EDITOR_CLI=..."; exit 1)
	$(EDITOR_CLI) --install-extension extension/vscode/pierrot-lang-$(EXT_VERSION).vsix --force
