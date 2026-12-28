.PHONY: build run vet clean

build:
	go build -trimpath -ldflags "-s -w" -o opencode-telegram ./cmd/opencode-telegram

run: build
	./opencode-telegram

vet:
	go vet ./...

clean:
	rm -f opencode-telegram
