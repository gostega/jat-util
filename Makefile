BINARY_NAME := jat
BUILD_DIR := ./bin
# ~/.local/bin is the XDG user-binary directory and is on PATH by default on
# Debian and macOS shells; ~/bin only joins PATH if it existed at login, which
# is exactly the trap a fresh install falls into.
INSTALL_DIR ?= $(HOME)/.local/bin
VERSION := $(shell git describe --tags --match 'v*' --always --dirty 2>/dev/null | sed 's/^v//' || echo "dev")
COMMIT := $(shell git rev-parse --short HEAD 2>/dev/null || echo "unknown")
LDFLAGS := -X github.com/gostega/jat-util/cli.Version=$(VERSION) -X github.com/gostega/jat-util/cli.Commit=$(COMMIT)

.PHONY: build test vet docs install clean changelog

build:
	go build -ldflags "$(LDFLAGS)" -o $(BUILD_DIR)/$(BINARY_NAME) .

# The black-box tests in test/ drive a binary their TestMain builds with
# `go build`, which Go's test cache cannot see, so after a change under cli/
# a cached run would report their last pass. -count=1 always runs them.
test:
	go test . ./cli/...
	go test -count=1 ./test/...
	cd docs-site && go test -count=1 ./...

vet:
	go vet ./...
	cd docs-site && go vet ./...

# The docs site, recorded from this checkout. See docs-site/README.md.
docs:
	cd docs-site && go run . -out _site
	@echo "open docs-site/_site/index.html"

# Staged into the destination directory and renamed into place, never written
# over: a write-in-place keeps the destination's inode, and doing that to a
# binary another process still has mapped as running code can wedge that inode.
# A rename swaps the directory entry instead, so a running jat is untouched.
install: build
	@mkdir -p $(INSTALL_DIR)
	@staged=$(INSTALL_DIR)/$(BINARY_NAME).new-$$$$; \
	cp $(BUILD_DIR)/$(BINARY_NAME) $$staged && chmod 0755 $$staged && mv $$staged $(INSTALL_DIR)/$(BINARY_NAME)
	@echo "installed $(INSTALL_DIR)/$(BINARY_NAME) ($(VERSION))"
	@case ":$$PATH:" in *":$(INSTALL_DIR):"*) ;; *) \
	  echo ""; \
	  echo "$(INSTALL_DIR) is not on your PATH. Add it and reload:"; \
	  echo "  echo 'export PATH=\"$(INSTALL_DIR):\$$PATH\"' >> ~/.$${SHELL##*/}rc && exec $${SHELL##*/}"; \
	  echo "or install somewhere already on it:  make install INSTALL_DIR=/usr/local/bin";; esac
	@if [ -x "$(HOME)/bin/$(BINARY_NAME)" ] && [ "$(INSTALL_DIR)" != "$(HOME)/bin" ]; then \
	  echo "note: an older copy is at $(HOME)/bin/$(BINARY_NAME); remove it so the shell cannot pick it first"; fi

clean:
	rm -f $(BINARY_NAME)

# The next release's CHANGELOG.md section, assembled from commit trailers
# since the last release (non-rc) tag. Warns about trailers git did not parse.
# Prints only: `jat release` is what writes it.
changelog:
	@go run . changelog
