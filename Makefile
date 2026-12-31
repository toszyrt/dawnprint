GO ?= go
.DEFAULT_GOAL := help

.PHONY: help build demo demo-juya demo-web site-demo serve-demo check go-test

help:
	@printf '%s\n' \
		'make build       构建 bin/ai-brief' \
		'make demo        离线渲染复古报风 bin/demo.png（需要本机浏览器）' \
		'make demo-juya   离线渲染橘鸦早茶风 bin/juya-demo.png、Markdown、公众号排版与网页' \
		'make demo-web    无需浏览器，一键产出 Markdown、公众号排版、卡片与静态归档站（dist/）' \
		'make site-demo   用示例早报生成多端静态归档站到 dist/' \
		'make serve-demo  启动本地审稿台（http://127.0.0.1:8787）预览示例早报' \
		'make check       运行全部单元测试（含竞态检查）与静态分析'

build:
	$(GO) build -buildvcs=false -trimpath -o bin/ai-brief ./cmd/ai-brief

demo: build
	./bin/ai-brief demo > bin/demo.png

demo-juya: build
	./bin/ai-brief demo -sample juya -format png > bin/juya-demo.png
	./bin/ai-brief demo -sample juya -format markdown > bin/juya-demo.md
	./bin/ai-brief demo -sample juya -format wechat > bin/juya-demo.wechat.html
	./bin/ai-brief demo -sample juya -format html > bin/juya-demo.html

demo-web: build
	./bin/ai-brief run -from-edition examples/juya-demo.json -editions bin/demo-editions -site dist -cards cards

site-demo: build
	@mkdir -p bin/demo-editions
	@cp examples/juya-demo.json bin/demo-editions/2026-06-18.json
	./bin/ai-brief site -in bin/demo-editions -out dist

serve-demo: build
	./bin/ai-brief serve -sample juya

go-test:
	$(GO) test -race ./...

check: go-test
	$(GO) vet ./...
