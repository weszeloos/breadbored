BINARY ?= breadbored
COMMAND_PATH ?= ./cmd/$(BINARY)
GO111MODULE ?= on
GOARCH ?= amd64
GOOS ?= linux
GOCMD ?= go
GOBUILD ?= $(GOCMD) build -buildvcs=false
GOMOD ?= $(GOCMD) mod
GORUN ?= $(GOCMD) run
GOTEST ?= $(GOCMD) test
OPENSPEC ?= openspec

.PHONY: all bench bench-baseline build commit generate generate-stringer lint mockery openspec openspec-list openspec-validate openspec-view run serve-web test test-coverage tidy update-baseline wasm

bench: ## Runs benchmark suites
	$(GOTEST) -run=^$$ -bench=. -benchmem ./...

bench-baseline: ## Runs baseline regression verification gates
	BENCHMARK_BASELINE=1 $(GOTEST) -v -run=Test.*PerformanceAgainstBaseline ./...

update-baseline: ## Updates performance baseline snapshots
	UPDATE_BASELINE=1 $(GOTEST) -v -run=Test.*PerformanceAgainstBaseline ./...

build: generate
	mkdir -p bin
	$(GOBUILD) -o bin/ ./...

commit: generate mockery tidy test lint build

generate: generate-stringer
	go generate ./...

generate-stringer:
	find . -type f -name 'type-*.go' -exec rm {} +

lint:
	golangci-lint run

mockery:
	mockery

openspec: openspec-validate ## Runs OpenSpec specification validation

openspec-validate: ## Validates all OpenSpec specifications and change proposals
	$(OPENSPEC) validate --all

openspec-list: ## Lists OpenSpec specifications and active changes
	$(OPENSPEC) list

openspec-view: ## Launches interactive OpenSpec dashboard
	$(OPENSPEC) view

run: ## Runs the workbench command
	cd $(COMMAND_PATH) && $(GORUN) -race . $(ARGS)

wasm: ## Builds the WebAssembly PWA bundle for phones and browsers
	GOOS=js GOARCH=wasm $(GOCMD) build -buildvcs=false -o web/breadbored.wasm ./cmd/breadbored

serve-web: wasm ## Serves the Wasm PWA on port 8080 for local phone testing over Wi-Fi
	@echo "Open http://$$(ipconfig getifaddr en0 2>/dev/null || echo localhost):8080 on your phone"
	python3 -m http.server 8080 --directory web

test: ## Runs the go test suite
	mkdir -p docs
	$(GOTEST) -failfast -v -race -covermode=atomic -count=1 -coverprofile=coverage.out -coverpkg=./... ./...
	go tool cover -html=coverage.out -o docs/coverage.html

test-coverage: test ## Evaluates overall coverage percentage excluding .covignore
	grep -v -E -f .covignore coverage.out > coverage.filtered.out
	go tool cover -html=coverage.filtered.html -o docs/coverage.filtered.html 2>/dev/null || go tool cover -html=coverage.filtered.out -o docs/coverage.filtered.html
	{ \
		set -e ;\
		cat coverage.filtered.out | \
		awk \
		'BEGIN \
			{cov=0; stat=0;} $$3!="" { cov+=($$3!=0?$$2:0); stat+=$$2; } \
		 END \
			{printf("Coverage: %.2f%% of statements\n", (cov/stat)*100);}' ;\
	}

tidy:
	$(GOMOD) tidy

help:
	@echo 'Usage:'
	@sed -n 's/^##//p' ${MAKEFILE_LIST} | column -t -s ':' | sed -e 's/^/ /'
