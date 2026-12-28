APP=uma

build:
	@CGO_ENABLED=0 go build -o bin/$(APP)

# one file per system, each runs on any distro
release:
	@for t in linux/amd64 linux/arm64 darwin/amd64 darwin/arm64 windows/amd64; do \
		out=bin/$(APP)-$${t%/*}-$${t#*/}; \
		if [ $${t%/*} = windows ]; then out=$$out.exe; fi; \
		CGO_ENABLED=0 GOOS=$${t%/*} GOARCH=$${t#*/} go build -o $$out . || exit 1; \
	done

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