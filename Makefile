.PHONY: web build test run
web:   ## regenera web/index.html a partir do index.html da raiz
	./scripts/sync-web.sh
build: web
	CGO_ENABLED=1 go build -o bin/gfa ./cmd/gfa
test:
	go vet ./... && go test ./...
run: build
	./bin/gfa serve
