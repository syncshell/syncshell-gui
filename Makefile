# Build output stays outside, because this directory may be a synced folder.
BUILD ?= $(or $(XDG_CACHE_HOME),$(HOME)/.cache)/syncshell-desktop
BIN = $(BUILD)/bin
SHELL = bash

# CONFIG=path selects another Syncthing, READ_ONLY=1 refuses every change.
FLAGS = $(if $(CONFIG),-config $(CONFIG)) $(if $(READ_ONLY),-read-only)

EXE = $(if $(filter Windows_NT,$(OS)),.exe)

.PHONY: wails frontend build-wails build-core build-fixture fixture test test-gui
.PHONY: verify verify-long shots pictures build-standin budget

wails: build-wails
	$(BIN)/syncshell-wails $(FLAGS)

frontend: wails/frontend/node_modules
	cd wails/frontend && npm run --silent build -- --logLevel warn

# GTK's own headers cause many warnings.
build-wails: frontend
	CGO_CFLAGS="$(CGO_CFLAGS) -w" go build -tags production -trimpath \
		-ldflags '-s -w$(if $(EXE), -H windowsgui)' -o $(BIN)/syncshell-wails$(EXE) ./wails

wails/frontend/node_modules: wails/frontend/package.json
	cd wails/frontend && npm install --no-audit --no-fund
	touch $@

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

# Clicks through the app on an invisible desktop.
test-gui: build-wails build-fixture
	python3 -I tests/gui.py $(BIN)/syncshell-wails

# Every page, dialog and form with recorded data, to compare two versions:
# make pictures WORLD=world.json TO=new-directory
pictures: frontend build-fixture
	CGO_CFLAGS="$(CGO_CFLAGS) -w" go build -tags production -o $(BIN)/replay ./tests/replay
	python3 -I tests/pictures.py take $(BIN)/replay $(WORLD) $(TO)

build-standin:
	go build -o $(BIN)/standin ./tests/standin

# The core without a window.
build-core:
	go build -trimpath -ldflags '-s -w' -o $(BIN)/syncshell-desktop-core ./tests/core

# What a start costs, compared with another build: make budget BEFORE=directory
budget: build-wails build-core build-standin
	python3 -I tests/budget.py $(BEFORE) $(BIN)

# The pictures of the README.
shots: build-wails build-fixture
	python3 -I tests/shots.py $(BIN)/syncshell-wails assets
