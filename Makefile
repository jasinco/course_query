# make          build the page and the program
# make run      build, then open the planner in its window; options go in ARGS, such as make run ARGS="-semester 1151"
# make dev      work on the page: it updates in the browser with every saved change

PORT ?= 8765
ARGS ?=

MODULES := frontend/node_modules/.modules.yaml
PAGE    := frontend/dist/index.html

.PHONY: build run dev

# Go keeps track of its own changes, so this always asks it.
build: $(PAGE)
	go build -o course-query .

run: build
	./course-query -port $(PORT) $(ARGS)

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

$(PAGE): $(MODULES) $(shell find frontend/src -type f) $(addprefix frontend/,index.html package.json tsconfig.json vite.config.ts)
	pnpm --dir frontend build

$(MODULES): frontend/package.json frontend/pnpm-lock.yaml
	pnpm --dir frontend install --frozen-lockfile
	@touch $@
