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
