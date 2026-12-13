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
	go test -run='^$$' -fuzz=FuzzBuildData -fuzztime=60s ./internal/cli

vuln:
	go run golang.org/x/vuln/cmd/govulncheck@v1.11.0 ./...

snapshot:
	goreleaser release --snapshot --clean
