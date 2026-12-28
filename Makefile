VERSION := $(shell tr -d ' \t\r\n' < VERSION)
SHORT_VERSION := $(patsubst v%,%,$(VERSION))
LDFLAGS := -X atools/internal/version.Current=$(VERSION) -X github.com/egoist/mygo.packageVersion=$(SHORT_VERSION)
HOST_ARCH := $(shell go env GOARCH)
APP_BUNDLE := build/darwin-$(HOST_ARCH)/ATools.app

.PHONY: version check-version bump-version vet test test-linux build build-app build-dmg verify-app-sign

version:
	@echo $(VERSION)

check-version:
	CGO_ENABLED=0 go run ./cmd/bumpversion -check

bump-version:
	CGO_ENABLED=0 go run ./cmd/bumpversion

vet: check-version
	CGO_ENABLED=0 go vet ./...
	CGO_ENABLED=0 go tool mygo vet .

test: test-update-feed
	CGO_ENABLED=0 go test -count=1 ./...
	go test -race -count=1 ./...

test-linux:
	@bash scripts/test-linux.sh

.PHONY: test-update-feed
test-update-feed:
	@set -e; fixture=$$(mktemp -d); trap 'rm -rf "$$fixture"' EXIT; \
	bin="$$fixture/ATools.app/Contents/MacOS/ATools"; mkdir -p "$$(dirname "$$bin")"; \
	CGO_ENABLED=0 go test -c -o "$$bin" -ldflags "-X github.com/egoist/mygo.production=1 -X github.com/egoist/mygo.packageUpdateKey=fixture -X github.com/egoist/mygo.packageUpdateFeed=https://github.com/xiaozuoyou/ATools/releases/latest/download/update-darwin-arm64.json" ./internal/updates; \
	ATOOLS_TEST_FEED=1 "$$bin" -test.run '^TestReleaseFeed$$'

build: check-version
	CGO_ENABLED=0 go build -ldflags "$(LDFLAGS)" -o build/atools .

verify-app-sign:
	@if [ "$$(uname -s)" != "Darwin" ]; then \
		echo "跳过 codesign 校验（非 macOS 环境）"; \
		exit 0; \
	fi; \
	if [ ! -d "$(APP_BUNDLE)" ]; then \
		echo "签名校验失败：未找到应用包 $(APP_BUNDLE)" >&2; \
		exit 1; \
	fi; \
	codesign --verify --deep --strict --verbose=2 "$(APP_BUNDLE)" || { \
		echo "签名校验失败：$(APP_BUNDLE) 未通过 codesign 严格校验，请检查打包过程" >&2; \
		exit 1; \
	}; \
	sign_info=$$(codesign -dv "$(APP_BUNDLE)" 2>&1) || { \
		echo "签名校验失败：无法读取 $(APP_BUNDLE) 签名信息（可能未签名）" >&2; \
		exit 1; \
	}; \
	echo "$$sign_info" | grep -q "Signature=" || { \
		echo "签名校验失败：$(APP_BUNDLE) 缺少有效签名字段（Signature=）" >&2; \
		exit 1; \
	}; \
	echo "$$sign_info" | grep -E "^(Identifier|Format|Signature)="

build-app: check-version
	CGO_ENABLED=0 go tool mygo build -skip-dmg -version $(VERSION)
	@$(MAKE) --no-print-directory verify-app-sign

build-dmg: check-version
	CGO_ENABLED=0 go tool mygo build -version $(VERSION)
	@$(MAKE) --no-print-directory verify-app-sign

.PHONY: release
release:
	@bash scripts/release-local.sh
