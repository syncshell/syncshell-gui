# Build output stays outside, because this directory may be a synced folder.
BUILD ?= $(or $(XDG_CACHE_HOME),$(HOME)/.cache)/syncshell-desktop
BIN = $(BUILD)/bin
SHELL = bash

# CONFIG=path selects another Syncthing, READ_ONLY=1 refuses every change.
FLAGS = $(if $(CONFIG),-config $(CONFIG)) $(if $(READ_ONLY),-read-only)

EXE = $(if $(filter Windows_NT,$(OS)),.exe)
GO_BUILD = go build -trimpath -ldflags '-s -w'

.PHONY: wails rune frontend build-wails build-rune build-core build-fixture fixture test test-gui
.PHONY: verify verify-long shots test-gui-wails pictures build-standin budget cross cross-wails cross-rune-windows check-rune-macos

wails: build-wails
	$(BIN)/syncshell-wails $(FLAGS)

rune: build-rune
	$(BIN)/syncshell-rune $(FLAGS)

frontend: wails/frontend/node_modules
	cd wails/frontend && npm run --silent build -- --logLevel warn

# GTK's own headers cause many warnings.
build-wails: frontend
	CGO_CFLAGS="$(CGO_CFLAGS) -w" go build -tags production -trimpath \
		-ldflags '-s -w$(if $(EXE), -H windowsgui)' -o $(BIN)/syncshell-wails$(EXE) ./wails

wails/frontend/node_modules: wails/frontend/package.json
	cd wails/frontend && npm install --no-audit --no-fund
	touch $@

build-rune: build-core
	cd rune && cargo build --release --locked --target-dir $(BUILD)/target
	cp $(BUILD)/target/release/syncshell-rune$(EXE) $(BIN)/

build-core:
	$(GO_BUILD) -o $(BIN)/syncshell-desktop-core$(EXE) ./core/cmd/syncshell-desktop-core

build-fixture:
	go build -o $(BIN)/fixture ./core/cmd/fixture

# A laptop, a server and a phone that are safe to break. Prints the config
# to pass as CONFIG.
fixture: build-fixture
	$(BIN)/fixture

test:
	go vet ./core/...
	go test -race -parallel 6 ./core/...

# Everything that is promised, and one table of what holds. verify-long adds
# random use for ten minutes each and the click test. It needs BOMBADIL.
verify:
	tests/verify.sh
verify-long:
	tests/verify.sh --long

# Clicks through both apps on an invisible desktop.
test-gui: build-wails build-rune build-fixture
	python3 -I tests/gui.py $(BIN)/syncshell-wails
	python3 -I tests/gui.py $(BIN)/syncshell-rune

# Only the Wails app.
test-gui-wails: build-wails build-fixture
	python3 -I tests/gui.py $(BIN)/syncshell-wails

# Every page, dialog and form with recorded data, to compare two versions:
# make pictures WORLD=world.json TO=new-directory
pictures: frontend build-fixture
	CGO_CFLAGS="$(CGO_CFLAGS) -w" go build -tags production -o $(BIN)/replay ./tests/replay
	python3 -I tests/pictures.py take $(BIN)/replay $(WORLD) $(TO)

build-standin:
	go build -o $(BIN)/standin ./tests/standin

# What a start costs, compared with another build: make budget BEFORE=directory
budget: build-wails build-core build-standin
	python3 -I tests/budget.py $(BEFORE) $(BIN)

# The pictures of the README.
shots: build-wails build-fixture
	python3 -I tests/shots.py $(BIN)/syncshell-wails assets

# Builds for other systems from Linux. macOS uses the experimental Wails
# backend without cgo; real releases belong on native runners.
DIST = $(BUILD)/dist
cross: cross-wails cross-rune-windows check-rune-macos

cross-wails: frontend
	CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build -tags production -trimpath \
		-ldflags '-s -w -H windowsgui' -o $(DIST)/windows-amd64/syncshell-wails.exe ./wails
	CGO_ENABLED=0 GOOS=darwin GOARCH=arm64 go build -tags production,purego -trimpath \
		-ldflags '-s -w' -o $(DIST)/darwin-arm64/syncshell-wails ./wails
	for os in windows/amd64/.exe darwin/arm64/; do IFS=/ read -r os arch exe <<< "$$os"; \
		CGO_ENABLED=0 GOOS=$$os GOARCH=$$arch $(GO_BUILD) \
			-o $(DIST)/$$os-$$arch/syncshell-desktop-core$$exe ./core/cmd/syncshell-desktop-core || exit 1; \
	done

# Needs: rustup target add x86_64-pc-windows-gnu, cargo install cargo-zigbuild, zig
cross-rune-windows:
	cd rune && cargo zigbuild --release --locked --target x86_64-pc-windows-gnu --target-dir $(BUILD)/target
	mkdir -p $(DIST)/windows-amd64
	cp $(BUILD)/target/x86_64-pc-windows-gnu/release/syncshell-rune.exe $(DIST)/windows-amd64/

# Linking for macOS needs Apple's SDK, so this only type-checks.
check-rune-macos:
	cd rune && cargo check --release --locked --target aarch64-apple-darwin --target-dir $(BUILD)/target
