BINARY := siti
MAIN := .
GO_FILES := *.go cmd internal skills
VERSION := $(shell sed -n 's/^var version = "\(.*\)"$$/\1/p' version.go)
LDFLAGS := -s -w -X main.version=$(VERSION)

GO ?= go
PKG ?= ./...
RUN ?=

.PHONY: help build run test check fmt fmt-check tidy vet smoke release-check snapshot verify-release clean

help: ## 列出开发与发布命令
	@awk -F ':.*## ' '/^[a-zA-Z_-]+:.*## / {printf "  %-18s %s\n", $$1, $$2}' $(MAKEFILE_LIST)

build: ## 构建本地程序
	CGO_ENABLED=0 $(GO) build -trimpath -ldflags '$(LDFLAGS)' -o $(BINARY) $(MAIN)

run: ## 从源码运行，例如 make run ARGS=version
	$(GO) run $(MAIN) $(ARGS)

test: ## 运行测试，可用 PKG=./... RUN=TestName 缩小范围
	$(GO) test -race -count=1 $(if $(RUN),-run '$(RUN)') $(PKG)

fmt: ## 格式化 Go 源码
	$(GO) fmt ./...

fmt-check:
	@files=$$(gofmt -l $(GO_FILES)) && { test -z "$$files" || { printf '%s\n' "$$files"; exit 1; }; }

tidy: ## 检查模块依赖，不改写工作区
	$(GO) mod tidy -diff
	$(GO) mod verify

vet: ## 静态检查
	$(GO) vet ./...

check: fmt-check tidy vet release-check smoke ## 执行与 CI 一致的完整检查
	$(GO) build ./...
	$(GO) test -race -count=1 ./...

smoke: ## 临时构建并离线验证版本、命令与内嵌说明
	@set -eu; d=$$(mktemp -d); trap 'rm -rf "$$d"' EXIT; \
	CGO_ENABLED=0 $(GO) build -trimpath -ldflags '$(LDFLAGS)' -o "$$d/cli" $(MAIN); \
	export HOME="$$d"; \
	test "$$("$$d/cli" --version)" = "siti version $(VERSION)"; \
	"$$d/cli" schema version >/dev/null; \
	"$$d/cli" skills read siti-shared >/dev/null; \
	"$$d/cli" commands --markdown > "$$d/commands.md"; \
	diff -u skills/siti-shared/references/commands.md "$$d/commands.md"

release-check: ## 离线检查版本、变更记录及发布脚本
	python3 -B .github/test_release.py
	python3 -B .github/release.py verify

snapshot: ## 本地打包四个平台，不上传或改动标签
	SITI_SNAPSHOT_VERSION="$(VERSION)" goreleaser release --snapshot --clean --skip=publish
	@cd dist && if command -v sha256sum >/dev/null 2>&1; then sha256sum -c checksums.txt; else shasum -a 256 -c checksums.txt; fi

verify-release: ## 从 GitHub 下载并核验当前标签的归档与 Homebrew 配方
	python3 -B .github/release.py published $(VERSION) --tap

.PHONY: install lint completions
install: ## 通过 Go 安装本地构建
	$(GO) install -ldflags '$(LDFLAGS)' .

lint: vet

completions: build ## 生成三种 Shell 的补全文件
	mkdir -p completions
	./$(BINARY) completion zsh  > completions/_siti
	./$(BINARY) completion bash > completions/siti.bash
	./$(BINARY) completion fish > completions/siti.fish

clean: ## 清理本地构建产物
	rm -rf $(BINARY) dist/
