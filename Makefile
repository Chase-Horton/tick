GO ?= go
PERF_DIR ?= bin/perf-data

.PHONY: build test windows smoke perf

build:
	$(GO) build -o bin/tk ./cmd/tk

test:
	$(GO) vet ./...
	$(GO) test ./...

windows:
	GOOS=windows GOARCH=amd64 $(GO) build -o bin/tk.exe ./cmd/tk

smoke:
	scripts/smoke.sh

# 2,000 tasks across 50 projects. Gates: tk ls, the board layouts (also in colour) and tk next mean 20 ms; one
# start or stop, including the tk.jsonl rewrite, mean 30 ms; tk ui launch to first frame mean 50 ms.
perf: build
	rm -rf $(PERF_DIR) && $(GO) run ./scripts/gen -dir $(PERF_DIR)
	TK_DIR=$(PERF_DIR) hyperfine -N --warmup 5 --runs 100 --export-json $(PERF_DIR)/ls.json 'bin/tk ls' 'bin/tk' 'bin/tk agenda' 'env CLICOLOR_FORCE=1 bin/tk tree' 'bin/tk next'
	# --prepare puts the timer in the opposite state, so every timed run writes.
	TK_DIR=$(PERF_DIR) hyperfine -N --warmup 5 --runs 100 --prepare 'bin/tk stop' --export-json $(PERF_DIR)/start.json 'bin/tk start t001' 'bin/tk start "number 7 in project 7"'
	TK_DIR=$(PERF_DIR) hyperfine -N --warmup 5 --runs 100 --prepare 'bin/tk start t001' --export-json $(PERF_DIR)/stop.json 'bin/tk stop'
	jq -e 'all(.results[]; .summary.time_wall_clock.mean < 0.020)' $(PERF_DIR)/ls.json >/dev/null || { echo "a board mean above 20 ms"; exit 1; }
	jq -e -s 'all(.[].results[]; .summary.time_wall_clock.mean < 0.030)' $(PERF_DIR)/start.json $(PERF_DIR)/stop.json >/dev/null || { echo "a write mean above 30 ms"; exit 1; }
	TK_DIR=$(PERF_DIR) python3 -I scripts/ui-launch.py -n 40 --gate 50 -- bin/tk ui || { echo "tk ui first frame mean above 50 ms"; exit 1; }
