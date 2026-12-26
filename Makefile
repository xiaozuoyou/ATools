VERSION := $(shell tr -d ' \t\r\n' < VERSION)
SHORT_VERSION := $(patsubst v%,%,$(VERSION))
LDFLAGS := -X atools/internal/version.Current=$(VERSION) -X github.com/egoist/mygo.packageVersion=$(SHORT_VERSION)

.PHONY: version check-version bump-version vet test build build-app build-dmg

version:
	@echo $(VERSION)

check-version:
	CGO_ENABLED=0 go run ./cmd/bumpversion -check

bump-version:
	CGO_ENABLED=0 go run ./cmd/bumpversion

vet: check-version
	CGO_ENABLED=0 go vet ./...
	CGO_ENABLED=0 go tool mygo vet .

test:
	CGO_ENABLED=0 go test -count=1 ./...
	go test -race -count=1 ./...

build: check-version
	CGO_ENABLED=0 go build -ldflags "$(LDFLAGS)" -o build/atools .

build-app: check-version
	CGO_ENABLED=0 go tool mygo build -skip-dmg -version $(VERSION)

build-dmg: check-version
	CGO_ENABLED=0 go tool mygo build -version $(VERSION)
