# make          build the page and the program
# make run      build, then open the planner; options go in ARGS, such as make run ARGS="-semester 1151"
# make dev      work on the page: it updates in the browser with every saved change
# make plugin   pack the Firefox plugin into course-query.xpi
# make package  pack everything that a release has into dist: the program for each platform, the plugin and checksums
#               make package VERSION=v1.2.0 PLATFORMS="linux/amd64 windows/amd64" for another version or fewer platforms

PORT ?= 8765
ARGS ?=
VERSION ?= $(shell git describe --tags --always --dirty)
PLATFORMS ?= linux/amd64 linux/arm64 darwin/amd64 darwin/arm64 windows/amd64 windows/arm64

MODULES := frontend/node_modules/.modules.yaml
PAGE    := frontend/dist/index.html
PLUGIN  := course-query.xpi

.PHONY: build run dev plugin package

# Go keeps track of its own changes, so this always asks it.
build: $(PAGE)
	go build -o course-query .

# Without a PORT of your own, the program can fall back on another one.
run: build
	./course-query $(if $(filter-out file,$(origin PORT)),-port $(PORT)) $(ARGS)

# The page takes its data from a planner. One that is already running is used and left alone; otherwise one runs until
# this stops.
dev: $(MODULES)
	@if curl -fs -o /dev/null http://127.0.0.1:$(PORT)/api/status; then \
		echo "Using the planner on port $(PORT)"; \
	else \
		$(MAKE) build || exit 1; \
		./course-query -open=false -port $(PORT) & planner=$$!; \
		trap 'kill $$planner 2>/dev/null' EXIT; trap 'exit 130' INT TERM; \
	fi; \
	PLANNER=http://127.0.0.1:$(PORT) pnpm --dir frontend dev

plugin: $(PLUGIN)

# zip adds to a file that is there, so the old one has to go. The folder itself changes when a file is taken away.
$(PLUGIN): plugins/firefox $(wildcard plugins/firefox/*)
	rm -f $@
	cd plugins/firefox && zip -qrX "$(CURDIR)/$@" . -x '.*'

# The release workflow runs this too. The last step starts the package for this computer, if there is one.
package: $(PAGE) $(PLUGIN)
	rm -rf dist
	mkdir -p dist/tmp
	@set -e; for target in $(PLATFORMS); do \
		os=$${target%/*} arch=$${target#*/} label=$${target%/*} exe=; \
		case $$os in darwin) label=macos;; windows) exe=.exe;; esac; \
		name="course-query_$(VERSION)_$${label}_$$arch"; \
		echo "$$name"; \
		mkdir "dist/tmp/$$name"; \
		CGO_ENABLED=0 GOOS=$$os GOARCH=$$arch go build -trimpath -ldflags "-s -w -X main.version=$(VERSION)" -o "dist/tmp/$$name/course-query$$exe" .; \
		cp -r README.md API.md LICENSE assets "dist/tmp/$$name/"; \
		if [ $$os = linux ]; then tar -C dist/tmp -czf "dist/$$name.tar.gz" "$$name"; \
		else (cd dist/tmp && zip -qr "../$$name.zip" "$$name"); fi; \
		if [ $$target = "$$(go env GOHOSTOS)/$$(go env GOHOSTARCH)" ]; then "dist/tmp/$$name/course-query$$exe" -version; fi; \
	done
	rm -r dist/tmp
	cp $(PLUGIN) dist/course-query-firefox.xpi
	@cd dist && sum=$$(command -v sha256sum || echo shasum -a 256) && $$sum -- * > checksums.txt && cat checksums.txt

$(PAGE): $(MODULES) $(shell find frontend/src -type f) $(addprefix frontend/,index.html package.json tsconfig.json vite.config.ts)
	pnpm --dir frontend build

$(MODULES): frontend/package.json frontend/pnpm-lock.yaml
	pnpm --dir frontend install --frozen-lockfile
	@touch $@
