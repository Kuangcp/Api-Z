GO ?= go
export CGO_ENABLED=0

.PHONY: build run test vet fmt gofmt-check ci migrate icon clean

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

clean:
	rm -f api-z
