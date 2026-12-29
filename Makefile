MODULES := $(shell find . -name go.mod -not -path './.git/*' -exec dirname {} \; | sort)

.PHONY: build vet test test-race fmt fmt-check cover

build:
	@for dir in $(MODULES); do \
		echo "==> $$dir: go build ./..."; \
		(cd "$$dir" && go build ./...) || exit 1; \
	done

vet:
	@for dir in $(MODULES); do \
		echo "==> $$dir: go vet ./..."; \
		(cd "$$dir" && go vet ./...) || exit 1; \
	done

test:
	@for dir in $(MODULES); do \
		echo "==> $$dir: go test ./..."; \
		(cd "$$dir" && go test ./...) || exit 1; \
	done

test-race:
	@for dir in $(MODULES); do \
		echo "==> $$dir: go test -race ./..."; \
		(cd "$$dir" && go test -race ./...) || exit 1; \
	done

cover:
	@for dir in $(MODULES); do \
		echo "==> $$dir: go test -cover ./..."; \
		(cd "$$dir" && go test -cover ./...) || exit 1; \
	done

fmt:
	@gofmt -w $$(find . -name '*.go' -not -path './.git/*')

fmt-check:
	@files="$$(gofmt -l $$(find . -name '*.go' -not -path './.git/*'))"; \
	if [ -n "$$files" ]; then \
		echo "Unformatted Go files:"; \
		echo "$$files"; \
		exit 1; \
	fi
