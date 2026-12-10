.DEFAULT_GOAL := dev
.PHONY: dev build frontend-build

frontend-build:
	npm --prefix frontend run build

dev: frontend-build
	(cd frontend && exec ./node_modules/.bin/rolldown -c --watch) & \
	watcher=$$!; \
	trap 'kill "$$watcher" 2>/dev/null || true' EXIT; \
	DEV_MODE=true go run .

build: frontend-build
	CGO_ENABLED=0 go build -o farshore .
