.PHONY: build test lint e2e snapshot vuln fuzz cover

build:
	CGO_ENABLED=0 go build -trimpath -o obs-cli ./cmd/obs-cli

test:
	go test -race -count=1 -shuffle=on -covermode=atomic -coverpkg=./... -coverprofile=coverage.out ./...
	go tool cover -func=coverage.out | tail -1

cover: test
	go tool cover -html=coverage.out

lint:
	go mod tidy -diff
	golangci-lint run ./...
	shellcheck install.sh scripts/*.sh

e2e:
	scripts/test-install.sh
	scripts/test-publish-manifest.sh

fuzz:
	go test -run='^$$' -fuzz='^FuzzBuildData$$' -fuzztime=30s ./internal/cli
	for f in FuzzNaming FuzzParse FuzzCoerce; do go test -run='^$$' -fuzz="^$$f\$$" -fuzztime=30s ./internal/domain/protocol || exit 1; done
	for f in FuzzManifestRoundTrip FuzzNewer; do go test -run='^$$' -fuzz="^$$f\$$" -fuzztime=30s ./internal/domain/release || exit 1; done
	go test -run='^$$' -fuzz='^FuzzLoad$$' -fuzztime=30s ./internal/domain/updatecheck
	go test -run='^$$' -fuzz='^FuzzResolve$$' -fuzztime=30s ./internal/domain/connection

vuln:
	go run golang.org/x/vuln/cmd/govulncheck@v1.11.0 ./...

snapshot:
	goreleaser release --snapshot --clean
