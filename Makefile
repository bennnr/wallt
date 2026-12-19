SHELL := /bin/sh
COMPOSE := docker compose
GO := docker run --rm -v "$(CURDIR)/server:/src" -w /src -e GOFLAGS=-mod=mod golang:1.26
GOBOT := docker run --rm -v "$(CURDIR)/bot:/src" -w /src -e GOFLAGS=-mod=mod golang:1.26
NODE := docker run --rm -v "$(CURDIR)/web:/src" -w /src node:22-alpine

.PHONY: help test test-api test-bot build build-web up down logs ps smoke scan backup restore seed seed-from-excel demo

help:
	@echo "wallt targets: demo test build up down logs ps smoke scan backup restore seed"

test: test-api test-bot

test-api:
	$(GO) sh -c "go mod tidy && go vet ./... && go test ./..."

test-bot:
	$(GOBOT) sh -c "go mod tidy && go vet ./... && go test ./..."

build:
	$(COMPOSE) build

build-web:
	$(NODE) sh -c "npm ci && npm run build"

up:
	$(COMPOSE) up -d --build

down:
	$(COMPOSE) down

logs:
	$(COMPOSE) logs -f --tail=200

ps:
	$(COMPOSE) ps

smoke:
	powershell -NoProfile -ExecutionPolicy Bypass -File scripts/smoke.ps1

scan:
	powershell -NoProfile -ExecutionPolicy Bypass -File scripts/scan.ps1

backup:
	powershell -NoProfile -ExecutionPolicy Bypass -File scripts/backup.ps1

demo:
	cp -n .env.demo .env || true
	$(COMPOSE) up -d --build api web

seed:
	python3 tools/make_demo_seed.py
	python3 tools/verify_seed.py

seed-from-excel:
	python3 tools/extract_excel.py --input $(XLSX) --output seed/ledger.json
	cp seed/ledger.json server/internal/seed/ledger.json
