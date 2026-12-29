# Dawnprint · 晨印

**开源、本地优先、防幻觉的 AI 早报采编与多端发布引擎。**

专为复刻并开源化「高信息密度 AI 早报」完整生产链路而设计：从公开一手信源采集、去重、两阶段深度采编（跨源事件聚类 + 按需安全抓全文），到本地可视化审稿台挑稿微调与 AI 编辑配图，再到一键输出 **Markdown 归档、微信公众号内联排版 HTML、四套主题网页与 PNG 长图、单条分享卡片、RSS 2.0 / JSON Feed 1.1 与多期静态归档站**——全流程单二进制运行，零重依赖，模型服务完全由你选择。

---

## 核心特性

- **高信噪比采集与信源诊断**
  - 内置 68 个 AI 领域一手信源（官方博客 RSS/Atom、主流模型与 Agent 开源仓库 Releases、研究机构索引），支持通过 `dawnprint.json` 零代码增删 RSS、禁用噪声源、自定义时区/截稿时间与代理。
  - `dawnprint sources` 一键列出当前启用的全部信源，并用 `-check <URL>` 实时测试任意新 RSS/Atom 源（兼容 RFC 3339、单日位 RFC 822 与 RSS 1.0 RDF）。
  - 支持 `warm / -retry / collect` 分时段容错缓存、7 天历史去重、arXiv 修订/空预发布 tag 降噪、14 天来源健康度与入选率统计（`stats`）。
- **双模式生成 + 防幻觉护栏**
  - **`brief` 快讯模式**：单次模型调用产出 20–30 条精炼中文快讯，低成本高效率。
  - **`deep` 深度模式**：两阶段采编——第一阶段选题初筛与跨源事件聚类，第二阶段对入选条目安全抓取原文正文（SSRF 防护 + Readability 提取正文与表格），生成带 **今日概览 `#1..#N`、导语引用块、深度正文、关键要点、参数/定价对比表、编辑点评、多来源引用** 的结构化早报。
  - **严格溯源校验**：原文 URL 不喂给模型，输出按候选 ID 回填官方出处和链接，自动剥离模型偶发的 JSON 代码块围栏，校验数字/日期与媒体署名一致性，并完整支持自定义分类透传到所有下游渲染器。
- **可选 AI 编辑配图（`illustrate`）**
  - 对接任意兼容 OpenAI Images API 的生图服务（`gpt-image-1`、`dall-e-3`、Flux 等），内置 `juya`（暖橙早茶）、`newspaper`（复古版画）、`minimal`（极简几何）三套无文字画风预设，支持 `-dry-run` 零成本预览提示词并自动回填 `image_url`。
- **多端发布与开源生态**
  - `markdown`：结构化 `YYYY-MM-DD.md`（带 `#1..#N` 概览与表格），便于 GitHub 归档与社区二次开发。
  - `wechat`：100% 内联样式 HTML，直接粘贴进微信公众号后台（附文末参考链接表）。
  - `html` / `png`：内置四套视觉主题——**橘鸦早茶 (`juya`)**、**蓝图极简 (`blueprint`)**、**晨印复古报 (`newspaper`)**、**墨夜极简 (`ink`)**，PNG 长图全程本地无头浏览器离线渲染。
  - `cards`：导出封面概览卡 + 逐条 1080px 分享卡片（HTML / 可选 PNG），适合小红书、朋友圈、B 站动态或视频素材。
  - `site`：一键构建含日期归档、关键词搜索（按 `/` 聚焦）、阅读时长、快捷键（`J/K`、`[/]`）、OG 分享标签、每期复古报版、`rss.xml` 与 `feed.json`（JSON Feed 1.1）的静态站点，直接部署 GitHub Pages / Cloudflare Pages。
- **人机协同审稿台 & 一键编排发布**
  - `dawnprint serve`：仅监听 `127.0.0.1` 的本地审稿台，支持加载 `-candidates candidates.json` 浏览原始候选池并一键「+ 加入早报」，可视化编辑正文/要点/表格/配图/多来源，6 模式实时预览，**一键复制公众号排版**与导出长图。
  - `dawnprint run`：一条命令串联 `采集 → 生成 → 归档（JSON/MD/公众号排版）→ 构建静态站与 RSS/JSON Feed → 卡片/PNG → 飞书/钉钉/Telegram/Webhook 推送`，也支持 `-from-edition` 在人工审稿后一键发布。

---

## 快速体验（无需 API 密钥）

需要 Go 1.25 或更新版本。仅 PNG 离线渲染需要本机安装 Chrome、Chromium 或 Edge（如不在常用路径，可设置 `AI_BRIEF_BROWSER`）。

```sh
# 也可直接通过 go install 安装：
# go install github.com/toszyrt/dawnprint/cmd/dawnprint@latest

make build

# 1. 无需浏览器：一键从内置橘鸦示例生成 Markdown、公众号排版、分享卡片、静态归档站、RSS 与 JSON Feed
make demo-web

# 2. 启动本地审稿台（编辑、切主题、一键复制公众号排版）
./bin/dawnprint serve -sample juya

# 3. 离线导出橘鸦早茶风 / 蓝图极简 / 复古报风产物（含 PNG 长图需本机浏览器）
./bin/dawnprint demo -sample juya -format png > juya-demo.png
./bin/dawnprint demo -sample juya -format html -theme blueprint > blueprint-demo.html
./bin/dawnprint demo > newspaper-demo.png
```

---

## 完整生产工作流

### 1. 生成配置并检查信源

```sh
./bin/dawnprint init > dawnprint.json
./bin/dawnprint sources -config dawnprint.json

# 实时测试准备新增的自定义 RSS/Atom 地址
./bin/dawnprint sources -check "https://openai.com/news/rss.xml"
```

参考 [configs/dawnprint.example.json](configs/dawnprint.example.json)。开源默认示例关闭第三方聚合站索引（`include_third_party_indexes: false`），优先使用稳定的一手官方源。

### 2. 全自动一键出刊（推荐用于 Cron / GitHub Actions）

```sh
export AI_BRIEF_ENDPOINT="https://your-provider.example/v1/chat/completions"
export AI_BRIEF_MODEL="your-model"
export AI_BRIEF_API_KEY="your-key"

# 一步完成：采集 → 深度生成 → 归档 JSON/MD/公众号 HTML → 构建静态站与 RSS/JSON Feed
./bin/dawnprint run -config dawnprint.json -editions editions -site dist -v
```

### 3. 半自动人机协同（推荐用于精编公众号 / 社群早报）

```sh
# 1) 采集候选并初稿生成
./bin/dawnprint collect -config dawnprint.json > candidates.json
./bin/dawnprint generate -config dawnprint.json -mode deep -v < candidates.json > brief.json

# 2) 可选：为头条生成编辑配图（先用 -dry-run 预览提示词）
./bin/dawnprint illustrate -dry-run -style juya < brief.json

# 3) 打开本地审稿台：核对候选池遗漏、微调文案与表格、一键复制公众号排版
./bin/dawnprint serve -file brief.json -candidates candidates.json

# 4) 审稿保存后，一键归档、更新静态站、导出分享卡片并推送到群
./bin/dawnprint run -config dawnprint.json -from-edition brief.json -editions editions -site dist -cards cards -notify
```

---

## 定时采集与 GitHub Actions 托管

### 本地 Cron 稳态采集（默认按北京时间 07:00 截稿）

| 时间 | 命令 | 用途 |
| --- | --- | --- |
| 06:30 | `bin/dawnprint warm` | 预采集并缓存候选 |
| 06:50 | `bin/dawnprint warm -retry` | 仅补采失败/未采来源，跳过已限流来源 |
| 06:58 | `bin/dawnprint warm` | 刷新临近截稿的报道并保留既有缓存 |
| 07:00 | `bin/dawnprint run -config dawnprint.json -editions editions -site dist` | 去重生成并一键归档建站 |

### GitHub Actions 一键自托管

项目自带 [.github/workflows/daily-brief.yml](.github/workflows/daily-brief.yml)：
1. 在仓库 Secrets 中配置 `AI_BRIEF_ENDPOINT`、`AI_BRIEF_MODEL`、`AI_BRIEF_API_KEY`（可选 `AI_BRIEF_NOTIFY_WEBHOOK` 或 `AI_BRIEF_TELEGRAM_TOKEN` + `AI_BRIEF_TELEGRAM_CHAT_ID`）。
2. 在仓库 Settings → Pages 中将 Source 设为 **GitHub Actions**。
3. 每日北京时间 07:00 自动出刊、归档到 `editions/`、更新静态站、`rss.xml` 与 `feed.json`。

---

## 项目结构

```text
dawnprint/
├── cmd/dawnprint/        # CLI 入口与全部子命令（init/demo/sources/warm/collect/generate/illustrate/render/site/serve/notify/run/stats）
├── internal/
│   ├── brief/            # 核心 Schema、单/两阶段深度生成、防幻觉与署名校验
│   ├── source/           # 信源目录、RSS/Atom/RDF、SSRF 防护全文提取器、缓存、去重、健康统计与诊断
│   ├── config/           # 外部 JSON 配置加载与校验
│   ├── illustrate/       # OpenAI 兼容 AI 编辑插画生成器与画风预设
│   ├── render/           # Markdown、公众号 HTML、四套主题、PNG、卡片、RSS 2.0、JSON Feed 1.1 与静态归档站
│   ├── workbench/        # 本机回环审稿台（候选池挑稿 + 表格/多源编辑 + 6 模式预览 + 一键复制公众号排版）
│   └── notify/           # 飞书 / 钉钉 / Telegram / Webhook 推送器
├── configs/              # 配置示例（dawnprint.example.json）
├── examples/             # 离线示例（demo.json、juya-demo.json）
└── .github/workflows/    # CI 与每日自动出刊 GitHub Actions
```

---

## 开发与贡献

请查看 [CONTRIBUTING.md](CONTRIBUTING.md)，提交前运行：

```sh
make check
```

## License

[MIT](LICENSE)
