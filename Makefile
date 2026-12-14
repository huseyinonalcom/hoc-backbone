.PHONY: build test typecheck analyze-dart clean

build:
	mkdir -p bin
	go build -o bin/backbone ./cmd/backbone
	go build -o bin/backbone-adapter-go ./adapters/backbone-adapter-go
	npm ci
	npm run build

test:
	go test ./...
	npm run typecheck
	npm test

analyze-dart:
	@if command -v dart >/dev/null 2>&1; then \
		cd adapters/backbone-adapter-dart && dart pub get && dart analyze; \
	else \
		echo "dart SDK is not installed; skipping dart analyze"; \
	fi

clean:
	rm -rf bin node_modules
	rm -rf adapters/backbone-adapter-ts/dist runtime/dist npm/backbone/dist
	rm -rf adapters/backbone-adapter-dart/.dart_tool
