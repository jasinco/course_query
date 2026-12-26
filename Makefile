# make          build the page and the program
# make run      build, then open the planner in its window; options go in ARGS, such as make run ARGS="-semester 1151"
# make dev      work on the page: it updates in the browser with every saved change
# make plugin   pack the Firefox plugin into course-query.xpi
# make package  pack everything that a release has into dist: the program for each platform, the plugin and checksums
#               make package VERSION=v1.2.0 PLATFORMS="linux/amd64 windows/amd64" for another version or fewer platforms
#               The installers for Windows need NSIS (makensis). INSTALLER=1 fails without it instead of leaving them out.

PORT ?= 8765
ARGS ?=
VERSION ?= $(shell git describe --tags --always --dirty)
# Packages want a version that starts with a number. A copy without tags only knows its commit.
NUMBER := $(if $(filter v%,$(VERSION)),$(VERSION:v%=%),0.0.0-$(VERSION))
INSTALLER ?=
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

# The release workflow runs this too. mygo builds for Windows and Linux, as mygo.config.ts says, and leaves each platform's
# files in build. What people download goes to dist. The last step starts the program for this computer, if it was built.
package: $(PAGE) $(PLUGIN)
	rm -rf dist build
	mkdir -p dist build/locales
	echo '{}' > build/locales/zh-Hant.json
	$(MAKE) --no-print-directory build/THIRD-PARTY.txt
	go run ./tools/winres -version "$(NUMBER)"
	@set -e; for target in $(PLATFORMS); do \
		os=$${target%/*} arch=$${target#*/}; out=build/$$os-$$arch; name="course-query-$(NUMBER)-$$os-$$arch"; \
		case $$os in \
		linux) \
			TARGET=$$target MYGO_LDFLAGS="-X main.version=$(VERSION)" go tool mygo build -platform $$target -version "$(NUMBER)"; \
			go run ./tools/deb $$out/*.deb; \
			cp $$out/*.tar.gz $$out/*.deb $$out/*.rpm $$out/install.sh dist/;; \
		windows) \
			TARGET=$$target MYGO_LDFLAGS="-X main.version=$(VERSION) -H=windows" go tool mygo build -platform $$target -version "$(NUMBER)"; \
			if ls $$out/*-setup-*.exe >/dev/null 2>&1; then mv $$out/*-setup-*.exe dist/; \
			elif [ -n "$(INSTALLER)" ]; then echo "There is no installer for $$target"; exit 1; fi; \
			mv $$out "build/$$name"; (cd build && zip -qr "../dist/$$name.zip" "$$name"); mv "build/$$name" $$out;; \
		darwin) \
			name=$$(echo "$$name" | sed s/darwin/macos/); mkdir "build/$$name"; \
			CGO_ENABLED=0 GOOS=$$os GOARCH=$$arch go build -trimpath -ldflags "-s -w -X main.version=$(VERSION) -X github.com/egoist/mygo.production=1" -o "build/$$name/course-query" .; \
			cp -r README.md API.md LICENSE assets build/THIRD-PARTY.txt "build/$$name/"; \
			(cd build && zip -qr "../dist/$$name.zip" "$$name"); mv "build/$$name" $$out;; \
		*) echo "$$target is not a platform of this program"; exit 1;; \
		esac; \
		if [ $$target = "$$(go env GOHOSTOS)/$$(go env GOHOSTARCH)" ]; then $$out/course-query -version; fi; \
	done
	cp $(PLUGIN) dist/course-query-firefox.xpi
	@cd dist && sum=$$(command -v sha256sum || echo shasum -a 256) && $$sum -- * > checksums.txt && cat checksums.txt

# The licences of the libraries inside the program have to come with it. All platforms get the same list.
build/THIRD-PARTY.txt: go.mod go.sum
	mkdir -p build
	@set -e; for os in linux windows darwin; do \
		GOOS=$$os go list -deps -f '{{with .Module}}{{if not .Main}}{{.Path}} {{.Dir}}{{end}}{{end}}' .; \
	done | sort -u | while read -r module dir; do printf '\n==== %s\n\n' "$$module"; cat "$$dir"/LICENSE*; done > $@
	@grep -q egoist/mygo $@

$(PAGE): $(MODULES) $(shell find frontend/src -type f) $(addprefix frontend/,index.html package.json tsconfig.json vite.config.ts)
	pnpm --dir frontend build

$(MODULES): frontend/package.json frontend/pnpm-lock.yaml
	pnpm --dir frontend install --frozen-lockfile
	@touch $@
