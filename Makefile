.PHONY: web build test run
web:   ## regenera web/index.html a partir do index.html da raiz
	./scripts/sync-web.sh
build: web
	CGO_ENABLED=0 go build -o bin/gfa ./cmd/gfa
test:  
	go vet ./... && go test ./...
run: build
	./bin/gfa serve

.PHONY: desktop-windows
desktop-windows: web ## GFA.exe (Windows, sem cgo) em bin/
	GOOS=windows CGO_ENABLED=0 go build -tags desktop,production -ldflags "-H windowsgui -s -w" -o bin/GFA.exe ./cmd/gfa-desktop
