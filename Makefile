# Commands for working on Musica. Run "make" to list them.
# Recipes call programs directly, so they work with or without a Unix shell.

ENGINE_BUILD := engine/build/release
CPP_SOURCES  := $(wildcard engine/src/*.cpp engine/src/*/*.cpp engine/tests/*.cpp)
CPP_FILES    := $(CPP_SOURCES) $(wildcard engine/src/*.h engine/src/*/*.h engine/tests/*.h)

# Each system has its own way to talk to the host of plugins, and cannot check the other one.
OTHER_SYSTEM := engine/src/plugins/link_$(if $(filter Windows_NT,$(OS)),posix,windows).cpp
TIDIED       := $(filter-out $(OTHER_SYSTEM),$(CPP_SOURCES))
TIDY         := $(addprefix tidy/,$(TIDIED))

# Extra settings for the first CMake run, such as -DMUSICA_FFMPEG_ROOT=... on macOS.
CMAKE_FLAGS ?=
ifeq ($(OS),Windows_NT)
CMAKE_FLAGS += -DCMAKE_C_COMPILER=clang -DCMAKE_CXX_COMPILER=clang++
endif

.DEFAULT_GOAL := help
.PHONY: help build build-go build-cpp build-vscode test test-go test-cpp test-vscode test-vscode-app lint lint-go lint-cpp lint-vscode fix fix-go fix-cpp fix-vscode cpp-commands $(TIDY)

help:
	$(info make build   Build the musica command, the audio engine and the VS Code extension)
	$(info make test    Run all tests)
	$(info make lint    Check all code, changing nothing)
	$(info make fix     Fix and format all code, then report what is left)
	$(info )
	$(info Add -go or -cpp for one language, such as: make test-go)
	$(info Add -vscode to build, test, lint or fix only the VS Code extension)
	@:

build: build-go build-cpp build-vscode
test: test-go test-cpp test-vscode
lint: lint-go lint-cpp lint-vscode

# Fixes everything first, so one stubborn problem does not stop the rest.
fix: fix-go fix-cpp fix-vscode
	$(MAKE) --keep-going lint

# Go

build-go:
	go build -o bin/ ./cmd/musica

test-go:
	go test ./...

lint-go:
	golangci-lint run ./...
	go fix -diff ./...

fix-go:
	go fix ./...
	golangci-lint run --fix --issues-exit-code=0 ./...
	golangci-lint fmt ./...

# C++

# The first run downloads and builds the libraries. After that, Ninja runs
# CMake again by itself when a CMake file changes.
$(ENGINE_BUILD)/build.ninja:
	cmake -S engine -B $(ENGINE_BUILD) -G Ninja -DCMAKE_BUILD_TYPE=Release $(CMAKE_FLAGS)

build-cpp: $(ENGINE_BUILD)/build.ninja
	cmake --build $(ENGINE_BUILD)

test-cpp: build-cpp
	ctest --test-dir $(ENGINE_BUILD) --output-on-failure

# clang-tidy reads how each file is compiled from compile_commands.json.
cpp-commands: $(ENGINE_BUILD)/build.ninja
	cmake --build $(ENGINE_BUILD) --target build.ninja

lint-cpp: cpp-commands
	clang-format --dry-run --Werror $(CPP_FILES)
	$(MAKE) --no-print-directory --keep-going --output-sync -j4 $(TIDY)

# One slow check per file, so that they can run at the same time.
$(TIDY): tidy/%:
	clang-tidy --quiet -p $(ENGINE_BUILD) $*

# Not in parallel: two files could change the same header.
fix-cpp: cpp-commands
	clang-tidy --quiet --fix --warnings-as-errors=-* -p $(ENGINE_BUILD) $(TIDIED)
	clang-format -i $(CPP_FILES)

# VS Code extension

VSCODE       := editors/vscode
VSCODE_TOOLS := $(VSCODE)/node_modules/.package-lock.json

$(VSCODE_TOOLS): $(VSCODE)/package-lock.json
	npm --prefix $(VSCODE) ci

# The package includes musica, musica-engine and their licences, so users install nothing else.
build-vscode: $(VSCODE_TOOLS) build-cpp
	go run ./tools/package -folder $(VSCODE)/bin
	npm --prefix $(VSCODE) run package

test-vscode: $(VSCODE_TOOLS)
	npm --prefix $(VSCODE) test

# Opens a real VS Code window, so it is not part of "make test".
test-vscode-app: $(VSCODE_TOOLS)
	npm --prefix $(VSCODE) run build
	npm --prefix $(VSCODE) run test:editor

lint-vscode: $(VSCODE_TOOLS)
	npm --prefix $(VSCODE) run lint
	npm --prefix $(VSCODE) run check

# The dash lets "make fix" go on when some problems need a person.
fix-vscode: $(VSCODE_TOOLS)
	-npm --prefix $(VSCODE) run fix
