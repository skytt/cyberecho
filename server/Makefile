# CyberEcho Makefile

PROTO_DIR  := idl
# api.proto is the annotation file, not a service — skip it
PROTOS     := $(filter-out $(PROTO_DIR)/api.proto, $(wildcard $(PROTO_DIR)/*.proto))

.PHONY: gen_api build test vet clean

## gen_api: regenerate Hertz handler stubs, router, and proto models from idl/*.proto
##          Run this after editing any .proto file under idl/.
##          - Generated files: biz/handler/*, biz/model/*, biz/router/*
##          - Handler stubs are NOT overwritten if they already exist (hz update preserves user code).
##          - Router registration files (biz/router/*/xxx.go) ARE overwritten — don't edit those.
##          - Middleware hooks (biz/router/*/middleware.go) are NOT overwritten.
gen_api:
	@echo "==> hz update for $(words $(PROTOS)) proto file(s)..."
	@for f in $(PROTOS); do \
		echo "    $$f"; \
		hz update -idl $$f; \
	done
	@echo "==> fixing imports (hz injects unused proto model imports)..."
	@goimports -w biz/handler/ 2>/dev/null || go fmt ./biz/handler/...
	@echo "==> done. Remember to fill any new handler stubs in biz/handler/."

## build: compile both binaries
build:
	go build -o bin/api ./cmd/api/
	go build -o bin/collector ./cmd/collector/

## test: run all tests
test:
	go test ./...

## vet: static analysis
vet:
	go vet ./...

## clean: remove build artifacts
clean:
	rm -rf bin/

## help: show this help
help:
	@grep -E '^##' $(MAKEFILE_LIST) | sed 's/^## //'
