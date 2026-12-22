GO ?= go
COVER_MIN ?= 95
COUNT ?= 10
FUZZTIME ?= 5s
FUZZ := FuzzParse FuzzParseRate FuzzDecode FuzzScale FuzzConvert FuzzAllocate
ISO_LIST := https://www.six-group.com/dam/download/financial-information/data-center/iso-currrency/lists/list-one.xml
MODULES := .
export GOWORK := off

.DEFAULT_GOAL := help
.PHONY: help fmt fmt-check tidy vet fix test cover fuzz check vuln bench iso

help: ## List targets
	@awk 'BEGIN { FS = ":.*## " } /^[a-z-]+:.*## / { printf "  %-12s %s\n", $$1, $$2 }' $(MAKEFILE_LIST)

define in_modules
	@set -e; for module in $(MODULES); do (cd "$$module" && $(1)); done
endef

fmt: ## Format Go files
	gofmt -w .

fmt-check: ## Check formatting
	@test -z "$$(gofmt -l .)"

TIDY = GOWORK=off $(GO) mod tidy -diff

tidy: ## Verify module metadata against the selected dependencies
	$(call in_modules,$(TIDY))

vet: ## Run static analysis in every module
	$(call in_modules,$(GO) vet ./...)

fix: ## Fail if go fix would change a file in any module (the CI gate)
	@status=0; for mod in $$(find . -name go.mod -not -path './.git/*' | sort); do \
		dir=$$(dirname "$$mod"); out=$$(cd "$$dir" && $(GO) fix -diff ./...); \
		if [ -n "$$out" ]; then printf '%s\n' "$$out"; status=1; fi; \
	done; exit $$status

test: ## Run tests
	$(call in_modules,$(GO) test -count=1 ./...)

cover: ## Verify coverage with randomized race tests in each module
	@set -eu; tmp=$$(mktemp -d); trap 'rm -r "$$tmp"' EXIT; \
	for module in $(MODULES); do (cd "$$module" && \
		pkg=. && if [ "$$module" = "." ]; then pkg=./...; fi && \
		$(GO) test -race -shuffle=on -count=1 -coverpkg="$$pkg" -coverprofile="$$tmp/cover" ./... && \
		$(GO) tool cover -func="$$tmp/cover" | awk -v min="$(COVER_MIN)" '/^total:/ { print; exit ($$NF+0 < min) }'); done

fuzz: ## Fuzz parsing, decoding, arithmetic and allocation for FUZZTIME each
	@set -e; for target in $(FUZZ); do \
		$(GO) test -run='^$$' -fuzz="^$$target\$$" -fuzztime=$(FUZZTIME) .; done

iso: ## Compare the currency table with the ISO 4217 list published now
	@set -eu; tmp=$$(mktemp -d); trap 'rm -r "$$tmp"' EXIT; \
	curl -fsSL --max-time 60 -o "$$tmp/list-one.xml" "$(ISO_LIST)"; \
	COIN_ISO_LIST="$$tmp/list-one.xml" $(GO) test -count=1 -v -run='^TestPublishedList$$' .

vuln: ## Scan for reachable vulnerabilities
	$(call in_modules,govulncheck ./...)

check: fmt-check tidy vet fix cover fuzz ## Run the repository checks

bench: ## Run the benchmarks
	$(GO) test -run='^$$' -bench=. -benchmem -count=$(COUNT) .
