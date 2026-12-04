# transpane: make [build] | run | cli | test | vet
#
# On Linux, Wails must be built with -tags gtk3 (WebKitGTK 4.1): its GTK4
# default cannot make the window interior transparent. Every target here
# passes the tag, so it cannot be forgotten.

GO ?= go

ifeq ($(OS),Windows_NT)
  TAGS :=
  EXE := .exe
  GUI_LDFLAGS := -H windowsgui
else
  TAGS := gtk3
  EXE :=
  GUI_LDFLAGS :=
endif

BIN := bin

.DEFAULT_GOAL := build
.PHONY: build run cli test vet

# The GUI, release build (Wails "production": no web inspector).
build:
	$(GO) build -tags "$(TAGS) production" -trimpath -ldflags "-s -w $(GUI_LDFLAGS)" -o $(BIN)/transpane$(EXE) .

# The GUI, development build (web inspector enabled).
run:
	$(GO) run -tags "$(TAGS)" .

# The command-line dev tool (OCR + translation of an image file).
cli:
	$(GO) build -trimpath -o $(BIN)/transpane-cli$(EXE) ./cmd/transpane-cli

test:
	$(GO) test -tags "$(TAGS)" ./...

# On Linux, also vet the Windows code (Windows itself is built on Windows).
vet:
	$(GO) vet -tags "$(TAGS)" ./...
ifneq ($(OS),Windows_NT)
	GOOS=windows $(GO) vet ./...
endif
