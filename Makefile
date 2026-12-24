GO ?= go
export CGO_ENABLED=0

# VERSION is the one version every build reports, fed to the binary at link
# time (-X api-z/version.buildVersion) and to mygo build for installers and
# update manifests: the nearest tag on HEAD, else 0.0.0+<commit>. Release CI
# overrides it with the pushed tag. Set it to test another value:
#
#	make build VERSION=1.2.3
VERSION ?= $(shell sh tools/version.sh)
LDFLAGS ?= -X api-z/version.buildVersion=$(VERSION)

.PHONY: build run test vet fmt gofmt-check ci migrate icon installLinux clean perf perf-diff perf-ui

build:
	$(GO) build -trimpath -ldflags "$(LDFLAGS)" -o api-z .

run:
	$(GO) run -ldflags "$(LDFLAGS)" .

# 功能测试：跳过性能基准（*Perf、*FrameBudget），它们由 make perf / make perf-ui 单独跑。
PERF_SKIP := Perf$$|FrameBudget$$
test:
	$(GO) test -p 1 -skip '$(PERF_SKIP)' ./...

vet:
	$(GO) vet ./...
	$(GO) tool mygo vet .

gofmt-check:
	@unformatted="$$(gofmt -l .)"; \
	if [ -n "$$unformatted" ]; then \
		echo "gofmt found unformatted files:"; echo "$$unformatted"; exit 1; \
	fi

ci: gofmt-check vet test

# 无头性能体检：绑定 4 个逻辑 CPU 跑 PERF_ROUNDS 轮，报告写 <配置目录>/perf/。
# 每轮分位数取中位数合并；预算超限 exit 非零。需要 Linux taskset。
PERF_CPUS ?= 0-3
PERF_GOMAXPROCS ?= 4
PERF_ROUNDS ?= 3
PERF_UI_DURATION ?= 15s
perf:
	@command -v taskset >/dev/null 2>&1 || { echo "perf 需要 taskset（Linux）"; exit 1; }
	API_Z_PERF=1 GOMAXPROCS=$(PERF_GOMAXPROCS) taskset -c $(PERF_CPUS) $(GO) test ./ui -run 'Perf$$|FrameBudget$$' -p 1 -count $(PERF_ROUNDS) -v

# 并排对比两份报告：make perf-diff A=旧.json B=新.json [ARGS=-c,-d]
# 噪声带内（p50 5%、p95 12%、p99 15%）不算变化；ARGS 加 -f 时显著变慢即非零退出。
perf-diff:
	$(GO) run ./tools/perfcompare "$(A)" "$(B)" $(ARGS)

# 真实窗口渲染压测：开窗口渲染 600KB AGUI 响应，结果写 <配置目录>/perf-ui/。
perf-ui:
	@command -v taskset >/dev/null 2>&1 || { echo "perf-ui 需要 taskset（Linux）"; exit 1; }
	@test -n "$$DISPLAY$$WAYLAND_DISPLAY" || { echo "perf-ui 需要 DISPLAY 或 WAYLAND_DISPLAY"; exit 1; }
	GOMAXPROCS=$(PERF_GOMAXPROCS) taskset -c $(PERF_CPUS) $(GO) run . -perf-ui -perf-duration $(PERF_UI_DURATION)

fmt:
	gofmt -w .

migrate:
	$(GO) run . -migrate

icon:
	./tools/genicon.sh

# Build the Linux release archive and install it for the current user:
# ~/.local/api-z.app, ~/.local/bin/api-z, and
# ~/.local/share/applications/api-z.desktop, as the generated install.sh does.
installLinux:
	@test "$$(uname -s)" = Linux || { echo "installLinux: Linux only"; exit 1; }
	MYGO_LDFLAGS="$(LDFLAGS)" $(GO) tool mygo build -version "$(VERSION)" -platform linux/amd64
	sh dist/linux-amd64/install.sh

clean:
	rm -f api-z
