.PHONY: install build test clean

install:
	go install ./cmd/kit
	kit setup --non-interactive

build:
	go build -o kit ./cmd/kit

test:
	go test ./...

clean:
	rm -f kit
