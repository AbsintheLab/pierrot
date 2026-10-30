ifeq ($(OS),Windows_NT)
  OS_NAME := windows
  EXE     := .exe
else
  OS_NAME := $(shell uname -s | tr '[:upper:]' '[:lower:]')
  EXE     :=
endif

BIN_DIR := bin
BIN     := $(BIN_DIR)/pierrot$(EXE)
CMD     := ./cmd/cli
