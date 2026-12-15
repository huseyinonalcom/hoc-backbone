.PHONY: build install binaries build-extension test typecheck analyze-dart check-versions clean

ifeq ($(OS),Windows_NT)
EXE=.exe
PREFIX ?= $(LOCALAPPDATA)/Programs/backbone
else
EXE=
PREFIX ?= $(HOME)/.local/backbone
endif

build:
	node scripts/gen-adapter-protocol.mjs
	mkdir -p bin/adapters/go bin/adapters/ts bin/adapters/dart
	go build -o bin/backbone$(EXE) ./cmd/backbone
	(cd adapter-bridge && go build -o ../bin/adapter-bridge$(EXE) ./cmd/adapter-bridge)
	(cd adapters/go && go build -o ../../bin/adapters/go/backbone-adapter-go$(EXE) ./cmd/backbone-adapter-go)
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
	@if command -v dart >/dev/null 2>&1; then (cd bin/adapters/dart && dart pub get); else echo "dart SDK missing: staged Dart adapter needs 'dart pub get' before use"; fi
	@if command -v dart >/dev/null 2>&1; then (cd bin/adapters/dart && dart compile exe bin/backbone_adapter_dart.dart -o backbone-adapter-dart$(EXE)); fi

install: build
	node scripts/install.mjs "$(PREFIX)"

binaries: build
	node scripts/build-binaries.mjs

build-extension:
	npm ci
	(cd editors/vscode && npm ci && npm run package)

test:
	node scripts/check-versions.mjs
	go test ./...
	npm run typecheck
	npm test
	$(MAKE) analyze-dart

check-versions:
	node scripts/check-versions.mjs

analyze-dart:
	@if command -v dart >/dev/null 2>&1; then \
		cd adapters/dart && dart pub get && dart analyze && dart test/smoke.dart; \
	else \
		echo "dart SDK is not installed; skipping dart analyze"; \
	fi

clean:
	rm -rf bin binaries node_modules
	rm -rf adapters/ts/dist runtime/dist npm/backbone/dist
	rm -rf adapters/dart/.dart_tool
