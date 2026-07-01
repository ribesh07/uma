APP=uma

build:
	@go build -o bin/$(APP)

run:
	@go run .

install:
	@go install

test:
	@go test ./...

fmt:
	@go fmt ./...

clean:
	@rm -rf bin