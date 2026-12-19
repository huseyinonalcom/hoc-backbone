.PHONY: build build-client build-kernel build-adapters build-extension vsix install binaries test typecheck analyze-dart check-versions clean

ifeq ($(OS),Windows_NT)
EXE=.exe
PREFIX ?= $(LOCALAPPDATA)/Programs/backbone
# Recipes use POSIX shell commands (mkdir -p, cp -r, printf,
# command -v). Make's default Windows shell is cmd.exe, which
# cannot run them, so prefer a POSIX sh when one is reachable:
# `sh` on PATH first, then Git Bash's bundled sh. .ONESHELL with
# -ec also stops make's direct-exec fast path (which bypasses
# the shell for plain commands like `mkdir`) and halts a recipe
# at its first failing line, matching per-line invocation.
ifneq ($(findstring sh.exe,$(shell where sh 2>&1)),)
POSIX_SH := sh
else ifneq ($(shell if exist "C:\Program Files\Git\bin\sh.exe" echo yes),)
POSIX_SH := C:/Program Files/Git/bin/sh.exe
else ifneq ($(shell if exist "%LOCALAPPDATA%\Programs\Git\bin\sh.exe" echo yes),)
POSIX_SH := $(shell echo %LOCALAPPDATA%)/Programs/Git/bin/sh.exe
endif
ifneq ($(POSIX_SH),)
SHELL := $(POSIX_SH)
.ONESHELL:
.SHELLFLAGS := -ec
else ifeq ($(filter command line environment,$(origin SHELL)),)
$(error No POSIX sh found on this Windows machine, but backbone recipes need one (mkdir -p, cp -r, printf, command -v) and make's default shell cmd.exe cannot run them. Install Git for Windows (provides C:/Program Files/Git/bin/sh.exe) or MSYS2 (provides C:/msys64/usr/bin/sh.exe), add its bin directory to PATH, run make from Git Bash, or pass SHELL=<path-to-sh> explicitly)
endif
else
EXE=
PREFIX ?= $(HOME)/.local/backbone
endif

# Newest Dart on this machine (PATH, FVM, Flutter and standalone
# installs; scripts/find-dart.mjs). Empty when none is found.
# Override with `make DART=/path/to/dart`.
DART ?= $(shell node scripts/find-dart.mjs)

build:
	$(MAKE) build-client
	$(MAKE) build-adapters

build-client:
	$(MAKE) build-kernel
	$(MAKE) build-extension

build-kernel:
	node scripts/gen-adapter-protocol.mjs
	mkdir -p bin
	go build -buildvcs=false -o bin/backbone$(EXE) ./cmd/backbone
	(cd adapter-bridge && go build -buildvcs=false -o ../bin/adapter-bridge$(EXE) ./cmd/adapter-bridge)

build-adapters:
	node scripts/gen-adapter-protocol.mjs
	mkdir -p bin/adapters/go bin/adapters/ts bin/adapters/dart
	(cd adapters/go && go build -buildvcs=false -o ../../bin/adapters/go/backbone-adapter-go$(EXE) ./cmd/backbone-adapter-go)
	npm ci
	npm run build
	cp -r adapters/ts/dist bin/adapters/ts/dist
	cp -r adapters/ts/node_modules bin/adapters/ts/node_modules
	@if [ -d node_modules/@typescript ]; then mkdir -p bin/adapters/ts/node_modules/@typescript && cp -r node_modules/@typescript/. bin/adapters/ts/node_modules/@typescript/; fi
	cp adapters/ts/package.json bin/adapters/ts/package.json
	cp -r adapters/dart/bin adapters/dart/lib bin/adapters/dart/
	cp adapters/dart/pubspec.yaml bin/adapters/dart/
	@if [ -f adapters/dart/pubspec.lock ]; then cp adapters/dart/pubspec.lock bin/adapters/dart/; fi
	@printf '%s\n' '# Generated staged copy: excluded from editor analysis.' 'analyzer:' '  exclude:' '    - "bin/**"' '    - "lib/**"' '    - "test/**"' > bin/adapters/dart/analysis_options.yaml
	@if [ -n "$(DART)" ]; then (cd bin/adapters/dart && "$(DART)" pub get); else echo "dart SDK missing: staged Dart adapter needs 'dart pub get' before use (searched PATH, FVM, Flutter and standalone installs; set DART=<path>)"; fi
	@if [ -n "$(DART)" ]; then (cd bin/adapters/dart && "$(DART)" compile exe bin/backbone_adapter_dart.dart -o backbone-adapter-dart$(EXE)); fi

install: build
	node scripts/install.mjs "$(PREFIX)"

binaries: build
	node scripts/build-binaries.mjs

build-extension:
	node scripts/build-vsix.mjs

# VSIX for this machine under dist/vsix/; `make vsix TARGET=linux-x64`
# cross-packages, `make vsix INSTALL=cursor` also installs it.
vsix:
	node scripts/build-vsix.mjs $(TARGET) $(if $(INSTALL),--install $(INSTALL))

test:
	node scripts/check-versions.mjs
	go test ./...
	npm run typecheck
	npm test
	$(MAKE) analyze-dart

check-versions:
	node scripts/check-versions.mjs

analyze-dart:
	@if [ -n "$(DART)" ]; then \
		cd adapters/dart && "$(DART)" pub get && "$(DART)" analyze && "$(DART)" test/smoke.dart; \
	else \
		echo "dart SDK is not installed (searched PATH, FVM, Flutter and standalone installs; set DART=<path>); skipping dart analyze"; \
	fi

clean:
	rm -rf bin binaries dist/vsix node_modules
	rm -rf adapters/ts/dist runtime/dist npm/backbone/dist
	rm -rf adapters/dart/.dart_tool
