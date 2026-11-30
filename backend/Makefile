.PHONY: build run

SERVER_BIN := bin/server

build:
	mkdir -p bin
	go build -o $(SERVER_BIN) ./cmd/server

run: build
	./$(SERVER_BIN)
