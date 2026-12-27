GO_BIN:=$(shell pwd)/.bin

GOLANGCI_LINT_VERSION:=v2.16.0

.PHONY: tools tools/lint lint lint/fix test vet coverage

tools: tools/lint

tools/lint:
	@mkdir -p "${GO_BIN}"
	@GOBIN="${GO_BIN}" go install github.com/golangci/golangci-lint/v2/cmd/golangci-lint@${GOLANGCI_LINT_VERSION}

lint: tools/lint
	@"${GO_BIN}/golangci-lint" run ./...

lint/fix: tools/lint
	@"${GO_BIN}/golangci-lint" run --fix ./...

test:
	@go test ./...

vet:
	@go vet ./...

coverage:
	@go test -coverprofile=cover.out .
	@go tool cover -func=cover.out | tail -n 1
