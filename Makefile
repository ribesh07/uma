APP=uma
# the one place to change it is cmd/version.go
VERSION := $(shell sed -n 's/.*Version = "\(.*\)".*/\1/p' cmd/version.go)

# bin/uma-<version>, and bin/uma always points to the last build
build:
	@CGO_ENABLED=0 go build -o bin/$(APP)-$(VERSION)
	@ln -sf $(APP)-$(VERSION) bin/$(APP)
	@echo "built bin/$(APP)-$(VERSION)"

TARGETS := linux/amd64 linux/arm64 darwin/amd64 darwin/arm64 windows/amd64

# one file per system, each runs on any distro
# upload THIRD_PARTY_LICENSES with them, the libraries ask for it
release: licenses
	@mkdir -p bin && cp THIRD_PARTY_LICENSES bin/
	@for t in $(TARGETS); do \
		out=bin/$(APP)-$(VERSION)-$${t%/*}-$${t#*/}; \
		if [ $${t%/*} = windows ]; then out=$$out.exe; fi; \
		CGO_ENABLED=0 GOOS=$${t%/*} GOARCH=$${t#*/} go build -o $$out . || exit 1; \
		echo "built $$out"; \
	done

# through a temp file, so a failure does not leave half a file
licenses:
	@go mod download
	@scripts/licenses.sh $(TARGETS) > THIRD_PARTY_LICENSES.tmp || { rm -f THIRD_PARTY_LICENSES.tmp; exit 1; }
	@mv THIRD_PARTY_LICENSES.tmp THIRD_PARTY_LICENSES

run:
	@go run .

# builds uma, installs it for everyone, then asks to add what it needs
SUDO := $(shell [ "$$(id -u)" = 0 ] || echo sudo)
install: build
	@$(SUDO) install -m 755 bin/$(APP) /usr/local/bin/$(APP)
	@/usr/local/bin/$(APP) install

test:
	@go test ./...

fmt:
	@go fmt ./...

clean:
	@rm -rf bin