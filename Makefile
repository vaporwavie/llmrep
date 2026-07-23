BIN := llmrep

build:
	go build -o $(BIN) .

test:
	go vet ./...
	go test ./...

install: build
	mkdir -p $(HOME)/.local/bin
	ln -sf $(CURDIR)/$(BIN) $(HOME)/.local/bin/$(BIN)

.PHONY: build test install
