include hacks/make/os.mk
include hacks/make/client.mk
include hacks/make/dev.mk

.DEFAULT_GOAL := info

.PHONY: info
info:
	@echo "pierrot ($(OS_NAME))"
	@echo
	@grep -hE '^[a-zA-Z_-]+:' $(MAKEFILE_LIST) | cut -d: -f1 | sed 's/^/  make /'
