.PHONY: build
build:
	go build -o $(BIN) $(CMD)

.PHONY: test
test:
	go test ./...

.PHONY: race
race:
	go test -race ./...

.PHONY: vet
vet:
	go vet ./...

.PHONY: fmt
fmt:
	gofmt -w cmd internal pkg

.PHONY: check
check:
	@test -z "$$(gofmt -l cmd internal pkg)" || (echo "arquivos sem gofmt:"; gofmt -l cmd internal pkg; exit 1)
	$(MAKE) vet
	$(MAKE) test

.PHONY: clean
clean:
	rm -rf $(BIN_DIR)
