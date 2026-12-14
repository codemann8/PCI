# make            build for this OS (Windows: runs build.ps1)
# make test       go vet + go test
# make winres     regenerate cmd/pci/rsrc_windows_*.syso from the icon
VERSION ?= $(shell cat VERSION 2>/dev/null || echo 1.0.0.0)

ifeq ($(OS),Windows_NT)
build:
	powershell -NoProfile -ExecutionPolicy Bypass -File build.ps1 -Version $(VERSION)
else
build:
	VERSION=$(VERSION) ./build.sh
endif

test:
	go vet ./...
	go test ./...

winres:
	cd winres && go run github.com/tc-hib/go-winres@latest make --in winres.json --arch amd64,arm64 --out ../cmd/pci/rsrc

.PHONY: build test winres
