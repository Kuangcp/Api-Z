GO ?= go
export CGO_ENABLED=0

.PHONY: build run test vet fmt gofmt-check ci migrate icon installLinux clean

build:
	$(GO) build -trimpath -o api-z .

run:
	$(GO) run .

test:
	$(GO) test -p 1 ./...

vet:
	$(GO) vet ./...
	$(GO) tool mygo vet .

gofmt-check:
	@unformatted="$$(gofmt -l .)"; \
	if [ -n "$$unformatted" ]; then \
		echo "gofmt found unformatted files:"; echo "$$unformatted"; exit 1; \
	fi

ci: gofmt-check vet test

fmt:
	gofmt -w .

migrate:
	$(GO) run . -migrate

icon:
	./tools/genicon.sh

# Build the Linux release archive and install it for the current user:
# ~/.local/api-z.app, ~/.local/bin/api-z, and
# ~/.local/share/applications/api-z.desktop, as the generated install.sh does.
installLinux:
	@test "$$(uname -s)" = Linux || { echo "installLinux: Linux only"; exit 1; }
	$(GO) tool mygo build -platform linux/amd64
	sh dist/linux-amd64/install.sh

clean:
	rm -f api-z
