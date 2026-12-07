#!/usr/bin/make -f

BRANCH := $(shell git rev-parse --abbrev-ref HEAD)
COMMIT := $(shell git log -1 --format='%H')
BINDIR ?= $(GOPATH)/bin
APP = ./app

# don't override user values
ifeq (,$(VERSION))
  VERSION := $(shell git describe --tags)
  # if VERSION is empty, then populate it with branch's name and raw commit hash
  ifeq (,$(VERSION))
    VERSION := $(BRANCH)-$(COMMIT)
  endif
endif

PACKAGES_SIMTEST=$(shell go list ./... | grep '/simulation')
LEDGER_ENABLED ?= true
SDK_PACK := $(shell go list -m github.com/cosmos/cosmos-sdk | sed  's/ /\@/g')
BFT_VERSION := $(shell go list -m github.com/cometbft/cometbft | sed 's:.* ::') # grab everything after the space in "github.com/cometbft/cometbft v0.34.7"
DOCKER := $(shell which docker)
DOCKER_BUF := $(DOCKER) run --rm -v $(CURDIR):/workspace --workdir /workspace bufbuild/buf:1.0.0-rc8
BUILDDIR ?= $(CURDIR)/build
export GO111MODULE = on
GO_TOOLCHAIN := go$(shell awk '/^go /{print $$2}' go.mod)
export GOTOOLCHAIN := $(GO_TOOLCHAIN)
ROCKSDB_VERSION = "9.8.4"


# process build tags

build_tags = netgo
ifeq ($(LEDGER_ENABLED),true)
  ifeq ($(OS),Windows_NT)
    GCCEXE = $(shell where gcc.exe 2> NUL)
    ifeq ($(GCCEXE),)
      $(error gcc.exe not installed for ledger support, please install or set LEDGER_ENABLED=false)
    else
      build_tags += ledger
    endif
  else
    UNAME_S = $(shell uname -s)
    ifeq ($(UNAME_S),OpenBSD)
      $(warning OpenBSD detected, disabling ledger support (https://github.com/cosmos/cosmos-sdk/issues/1988))
    else
      GCC = $(shell command -v gcc 2> /dev/null)
      ifeq ($(GCC),)
        $(error gcc not installed for ledger support, please install or set LEDGER_ENABLED=false)
      else
        build_tags += ledger
      endif
    endif
  endif
endif

ifeq (cleveldb,$(findstring cleveldb,$(COSMOS_BUILD_OPTIONS)))
  build_tags += gcc cleveldb
endif
build_tags += $(BUILD_TAGS)
build_tags := $(strip $(build_tags))

whitespace :=
whitespace += $(whitespace)
comma := ,
build_tags_comma_sep := $(subst $(whitespace),$(comma),$(build_tags))

# process linker flags

ldflags = -X github.com/cosmos/cosmos-sdk/version.Name=exrp \
		  -X github.com/cosmos/cosmos-sdk/version.AppName=exrpd \
		  -X github.com/cosmos/cosmos-sdk/version.Version=$(VERSION) \
		  -X github.com/cosmos/cosmos-sdk/version.Commit=$(COMMIT) \
		  -X "github.com/cosmos/cosmos-sdk/version.BuildTags=$(build_tags_comma_sep)" \
			-X github.com/cometbft/cometbft/version.TMCoreSemVer=$(BFT_VERSION)

ifeq (cleveldb,$(findstring cleveldb,$(COSMOS_BUILD_OPTIONS)))
  ldflags += -X github.com/cosmos/cosmos-sdk/types.DBBackend=cleveldb
endif
ifeq (rocksdb,$(findstring rocksdb,$(COSMOS_BUILD_OPTIONS)))
  CGO_ENABLED=1
  build_tags += rocksdb grocksdb_no_link
  VERSION := $(VERSION)-rocksdb
  ldflags += -X github.com/cosmos/cosmos-sdk/types.DBBackend=rocksdb
endif
ifeq ($(LINK_STATICALLY),true)
  ldflags += -linkmode=external -extldflags "-Wl,-z,muldefs -static"
endif
ifeq (,$(findstring nostrip,$(COSMOS_BUILD_OPTIONS)))
  ldflags += -w -s
endif
ldflags += $(LDFLAGS)
ldflags := $(strip $(ldflags))

BUILD_FLAGS := -tags "$(build_tags)" -ldflags '$(ldflags)'
# check for nostrip option
ifeq (,$(findstring nostrip,$(COSMOS_BUILD_OPTIONS)))
  BUILD_FLAGS += -trimpath
endif
 
#$(info $$BUILD_FLAGS is [$(BUILD_FLAGS)])

all: install lint

check-go-version:
	@test "$(GO_TOOLCHAIN)" != "go" || (echo "go directive missing in go.mod" >&2 && exit 1)
	@got=$$(go env GOVERSION); \
	if [ "$$got" != "$(GO_TOOLCHAIN)" ]; then \
		echo "Go version mismatch: expected $(GO_TOOLCHAIN), got $$got" >&2; \
		exit 1; \
	fi

install: check-go-version go.sum
	go install -mod=readonly $(BUILD_FLAGS) ./cmd/exrpd

build: check-go-version
	go build $(BUILD_FLAGS) -o ./bin/exrpd ./cmd/exrpd

build-rocksdb:
	# Make sure to run this command with root permission
	CGO_ENABLED=1 CGO_CFLAGS="-I/usr/include" \
	CGO_LDFLAGS="-L/usr/lib -lrocksdb -lstdc++ -lm -lz -lbz2 -lsnappy -llz4 -lzstd -ldl" \
	COSMOS_BUILD_OPTIONS=rocksdb $(MAKE) build

# Bump the Go module major version, e.g. `make bump-module MAJOR=12`
bump-module: export MAJOR := $(MAJOR)
bump-module:
	@test -n "$$MAJOR" || (echo "usage: make bump-module MAJOR=<n>" && exit 1)
	@printf '%s\n' "$$MAJOR" | grep -qE '^([2-9]|[1-9][0-9]+)$$' || (echo "MAJOR must be an integer >= 2, got '$$MAJOR'" && exit 1)
	@set -e; \
	OLD=$$(awk '/^module/{print $$2}' go.mod); NEW="github.com/xrplevm/node/v$$MAJOR"; \
	CUR=$$(printf '%s\n' "$$OLD" | sed -n 's#.*/v\([0-9][0-9]*\)$$#\1#p'); CUR=$${CUR:-1}; \
	if [ "$$MAJOR" -le "$$CUR" ]; then echo "MAJOR=$$MAJOR must be greater than the current major v$$CUR ($$OLD)"; exit 1; fi; \
	echo "--> $$OLD -> $$NEW"; \
	FILES=$$(git grep --untracked -lF "$$OLD" -- '*.go' '*.proto') || [ $$? -eq 1 ]; \
	if [ -n "$$FILES" ]; then echo "$$FILES" | xargs perl -Mwarnings=FATAL,inplace -pi -e "s#\Q$$OLD\E(?![0-9])#$$NEW#g"; fi; \
	go mod edit -module $$NEW; \
	$(MAKE) proto-gen || { echo "proto-gen failed: the .pb.go file descriptors still embed $$OLD. Fix the failure, then run 'make proto-gen && go vet ./...'"; exit 1; }; \
	go vet ./...


###############################################################################
###                                Linting                                  ###
###############################################################################
golangci_lint_cmd=$(or $(shell go env GOBIN),$(shell go env GOPATH)/bin)/golangci-lint
golangci_version=$(shell cat .golangci-lint-version)

lint:
	@echo "--> Running linter"
	@go install github.com/golangci/golangci-lint/v2/cmd/golangci-lint@$(golangci_version)
	@"$(golangci_lint_cmd)" run --timeout=10m

lint-fix:
	@echo "--> Running linter"
	@go install github.com/golangci/golangci-lint/v2/cmd/golangci-lint@$(golangci_version)
	@"$(golangci_lint_cmd)" run --fix --output.tab.path=stdout --issues-exit-code=0

###############################################################################
###                                Testing                                  ###
###############################################################################
EXCLUDED_POA_PACKAGES=$(shell go list ./x/poa/... | grep -v /x/poa/testutil | grep -v /x/poa/client | grep -v /x/poa/simulation | grep -v /x/poa/types)
EXCLUDED_UNIT_PACKAGES=$(shell go list ./... | grep -v tests | grep -v testutil | grep -v tools | grep -v app | grep -v docs | grep -v cmd | grep -v /x/poa/testutil | grep -v /x/poa/client | grep -v /x/poa/simulation | grep -v /x/poa/types)

mocks:
	@echo "--> Installing mockgen"
	go install go.uber.org/mock/mockgen@v0.6.0
	@echo "--> Generating mocks"
	@./scripts/mockgen.sh

test: test-poa test-fastupgrade test-app test-integration test-sim-benchmark-simulation test-sim-full-app-fast

test-integration:
	@echo "--> Running integration testsuite"
	@go test -mod=readonly -tags=test -v ./tests/integration

test-app:
	@echo "--> Running app tests"
	@go test -mod=readonly ./app/...

test-poa:
	@echo "--> Running POA tests"
	@go test $(EXCLUDED_POA_PACKAGES) 

test-fastupgrade:
	@echo "--> Running fastupgrade tests"
	@go test -mod=readonly -tags=test ./x/fastupgrade/...

# Fixed so a simulation failure is reproducible. The SDK defaults -GenesisTime to the current time,
# so the seed alone does not reproduce a run. Seed 1 keeps a validator set for all blocks
# (some seeds, e.g. the SDK default 42, empty it and the simulation skips).
# Override with SIM_SEED=<n> SIM_GENESIS_TIME=<unix>.
SIM_SEED ?= 1
SIM_GENESIS_TIME ?= 1735689600

test-sim-benchmark-simulation:
	@echo "Running simulation benchmarks..."
	cd ${CURDIR}/app && go test -mod=readonly -benchmem -bench=BenchmarkSimulation -run='^$$' \
	-Enabled=true -NumBlocks=100 -BlockSize=200 -Params=${CURDIR}/tests/sim/params.json \
	-Commit=true -Seed=$(SIM_SEED) -GenesisTime=$(SIM_GENESIS_TIME) -v -timeout 24h

test-sim-full-app-fast:
	@echo "Running custom genesis simulation..."
	@cd ${CURDIR}/app && go test -mod=readonly -run TestFullAppSimulation \
		-Enabled=true -NumBlocks=100 -BlockSize=200 -Commit=true -Seed=$(SIM_SEED) -GenesisTime=$(SIM_GENESIS_TIME) -Params=${CURDIR}/tests/sim/params.json -v -timeout 24h

###############################################################################
###                                Coverage                                 ###
###############################################################################

coverage-unit:
	@echo "--> Running unit coverage"
	@go test -tags=test $(EXCLUDED_UNIT_PACKAGES) -coverprofile=coverage_unit.out > /dev/null
	@go tool cover -func=coverage_unit.out

coverage-poa:
	@echo "--> Running POA coverage"
	@go test $(EXCLUDED_POA_PACKAGES) -coverprofile=coverage_poa.out > /dev/null
	@go tool cover -func=coverage_poa.out

coverage-integration:
	@echo "--> Running integration coverage"
	@go test ./tests/integration -mod=readonly -coverprofile=coverage_integration.out > /dev/null
	@go tool cover -func=coverage_integration.out

###############################################################################
###                                Protobuf                                 ###
###############################################################################

protoVer=0.13.1
protoImageName=ghcr.io/cosmos/proto-builder:$(protoVer)
HTTPS_GIT=https://github.com/xrplevm/node.git
# Rootless Docker maps container root to the host user. On rootful Docker, run as the host user, because the image's
# default user cannot write the mounted repo. buf needs a writable HOME for its cache, and that uid has no home.
protoUser=$(if $(findstring rootless,$(shell $(DOCKER) info --format '{{.SecurityOptions}}' 2>/dev/null)),--user 0,--user $(shell id -u):$(shell id -g) -e HOME=/tmp)
protoImage=$(DOCKER) run --rm $(protoUser) -v $(CURDIR):/workspace --workdir /workspace $(protoImageName)

proto-all: proto-format proto-lint proto-gen

proto-gen:
	@echo "Generating Protobuf files"
	@$(protoImage) sh ./proto/scripts/protocgen.sh

# Proto roots of the dependencies, resolved from go.mod so the docs match the
# pinned versions and never a local go.work checkout.
swaggerModRoot=$(shell GOWORK=off go mod download $(1) && GOWORK=off go list -m -f '{{.Dir}}' $(1))/proto

# Set BUF_CACHE_DIR to a host directory to keep the buf module cache between runs.
bufCache=$(if $(BUF_CACHE_DIR),-v $(BUF_CACHE_DIR):/buf-cache -e BUF_CACHE_DIR=/buf-cache)

proto-swagger-gen:
	@echo "Generating Protobuf Swagger"
	@$(if $(BUF_CACHE_DIR),mkdir -p $(BUF_CACHE_DIR))
	@$(DOCKER) run --rm $(protoUser) $(bufCache) -v $(CURDIR):/workspace --workdir /workspace \
		-v $(shell go env GOMODCACHE):$(shell go env GOMODCACHE):ro \
		-e SDK_PROTO=$(call swaggerModRoot,github.com/cosmos/cosmos-sdk) \
		-e EVM_PROTO=$(call swaggerModRoot,github.com/cosmos/evm) \
		-e IBC_PROTO=$(call swaggerModRoot,github.com/cosmos/ibc-go/v10) \
		-e RATELIMIT_PROTO=$(call swaggerModRoot,github.com/cosmos/ibc-apps/modules/rate-limiting/v10) \
		$(protoImageName) sh ./proto/scripts/protoc-swagger-gen.sh

# proto/ethermint and proto/evmos are copies of upstream files in the upstream style. Do not reformat them.
proto-format:
	@$(protoImage) find ./ -name "*.proto" -not -path "./proto/ethermint/*" -not -path "./proto/evmos/*" \
		-exec clang-format -i {} \;

proto-lint:
	@$(protoImage) buf lint --error-format=json

proto-check-breaking:
	@$(protoImage) buf breaking --against $(HTTPS_GIT)#branch=main

proto-update-deps:
	@echo "Updating Protobuf dependencies"
	$(DOCKER) run --rm $(protoUser) -v $(CURDIR)/proto:/workspace --workdir /workspace $(protoImageName) buf mod update

.PHONY: check-go-version bump-module proto-all proto-gen proto-swagger-gen proto-format proto-lint proto-check-breaking proto-update-deps
