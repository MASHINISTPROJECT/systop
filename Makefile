# Имя устанавливаемого бинарника (make install BIN=systop2).
BIN ?= systop
PREFIX ?= /usr/local

.PHONY: build run test vet fmt clean install

build:
	CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o systop .

run: build
	./systop

test:
	go test ./...

vet:
	go vet ./...

fmt:
	gofmt -l -w .

clean:
	rm -f systop

install: build
	install -d $(PREFIX)/bin
	install -m 0755 systop $(PREFIX)/bin/$(BIN)
	@echo "installed $(PREFIX)/bin/$(BIN)"
