.DEFAULT_GOAL := dev
.PHONY: dev build frontend-build

frontend-build:
	npm --prefix frontend run build

dev: frontend-build
	(cd frontend && exec ./node_modules/.bin/rolldown -c --watch) & \
	script_watcher=$$!; \
	(cd frontend && exec ./node_modules/.bin/tailwindcss -i tailwind.css -o ../web/dist/app.css --minify --watch=always) & \
	style_watcher=$$!; \
	trap 'kill "$$script_watcher" "$$style_watcher" 2>/dev/null || true' EXIT; \
	DEV_MODE=true go run .

build: frontend-build
	CGO_ENABLED=0 go build -o farshore .
