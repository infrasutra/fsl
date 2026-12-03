.PHONY: build test lint install clean

build:
	@echo "Building fsl CLI..."
	@go build -o bin/fsl ./cmd/fsl

lint:
	@echo "Linting..."
	@go vet ./...
	@go tool staticcheck ./...

fmt:
	@echo "formating..."
	@go tool gofumpt -w -extra .
	@echo "format completed"

test:
	@echo "Testing..."
	@go test ./... -v -race

install:
	@echo "Installing fsl CLI..."
	@go install ./cmd/fsl

clean:
	@rm -rf bin/

lsp: build
	@./bin/fsl lsp --stdio

release-build:
	@go build -ldflags "-X github.com/infrasutra/fsl/cmd/fsl/cmd.Version=$(VERSION) -X github.com/infrasutra/fsl/cmd/fsl/cmd.BuildDate=$(shell date -u +%Y-%m-%dT%H:%M:%SZ)" -o bin/fsl ./cmd/fsl
