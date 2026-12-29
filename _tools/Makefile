ROOT := $(abspath $(dir $(lastword $(MAKEFILE_LIST)))..)

.PHONY: build vet test test-race fmt fmt-check cover

build vet test test-race fmt fmt-check cover:
	$(MAKE) -C $(ROOT) $@
