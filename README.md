# Dawnprint · 晨印

每天早上七点，把过去 24 小时里值得读的 AI 动态收进一页纸。

它可以是复古铅字风的报纸长图，也可以是暖米色的早茶网页、一份干净的 Markdown、直接贴进微信公众号的排版、几张适合发动态的分享卡片，或者一条安静更新的 RSS。

全程在本地运行，信源和模型都由你挑。程序不把原文链接交给模型，也不替你决定什么该上头条。

<table>
  <tr>
    <td width="50%" align="center">
      <img src="docs/previews/newspaper.png" alt="复古铅字报预览"><br>
      <sub>复古铅字报 · <code>newspaper</code></sub>
    </td>
    <td width="50%" align="center">
      <img src="docs/previews/tea.png" alt="早茶纸刊预览"><br>
      <sub>早茶纸刊 · <code>tea</code></sub>
    </td>
  </tr>
  <tr>
    <td width="50%" align="center">
      <img src="docs/previews/swiss.png" alt="瑞士网格预览"><br>
      <sub>瑞士网格 · <code>swiss</code></sub>
    </td>
    <td width="50%" align="center">
      <img src="docs/previews/obsidian.png" alt="墨夜刊物预览"><br>
      <sub>墨夜刊物 · <code>obsidian</code></sub>
    </td>
  </tr>
</table>

<details>
<summary>展开查看单条分享卡片（概览卡与深度单条卡）</summary>
<br>
<table>
  <tr>
    <td width="50%" align="center" valign="top">
      <img src="docs/previews/card-overview.png" alt="概览分享卡预览"><br>
      <sub>封面概览卡 · <code>00-overview.png</code></sub>
    </td>
    <td width="50%" align="center" valign="top">
      <img src="docs/previews/card-story.png" alt="单条分享卡预览"><br>
      <sub>深度单条卡 · <code>01.png</code></sub>
    </td>
  </tr>
</table>
</details>

## 先印一份看看

需要 Go 1.25 或更新版本。内置的两份示例都是虚构新闻，不需要任何 API 密钥就能离线试跑。

```sh
make build

# 生成静态归档站、Markdown、公众号排版、分享卡片与 RSS（无需浏览器）
make demo-web

# 在浏览器里打开本地审稿台，切着看几种版式
./bin/dawnprint serve -sample juya
```

如果本机装有 Chrome、Chromium 或 Edge，也可以顺手印出长图（浏览器不在默认路径时设置 `AI_BRIEF_BROWSER`）：

```sh
./bin/dawnprint demo > paper.png
./bin/dawnprint demo -sample juya -format png > tea.png
```

也可以直接安装：

```sh
go install github.com/toszyrt/dawnprint/cmd/dawnprint@latest
```

## 它能印出什么

同一份 `brief.json`，可以按不同的阅读习惯反复印制：

- **早茶 / 瑞士网格 / 墨夜网页**：带今日目录、分类筛选、阅读时长和键盘切条（`J` / `K`），适合自己每天刷，也适合直接放上 GitHub Pages。
- **复古报长图**：1080px 宽，头条配独立版头与线描插图，由本地无头浏览器离线渲染，不加载外部字体和脚本。
- **Markdown 与公众号排版**：`YYYY-MM-DD.md` 方便存档和二次处理；`wechat` 输出纯内联样式 HTML，文末自动附上参考链接表，直接复制进公众号后台即可。
- **单条分享卡片**：封面概览卡加逐条 1080px 卡片（HTML / PNG），适合发朋友圈、小红书或作为视频素材。
- **静态归档站与订阅源**：`dawnprint site` 一次生成历史归档页、站内检索、`rss.xml` 和 `feed.json`。

## 写一套自己的主题

所有内置版式都在根目录的 [themes/](themes/) 下，每个主题只是一个含 `theme.json`、`page.html`（及可选 `card.html`）的独立文件夹。想换一种纸感或贡献新主题，不需要改任何 Go 代码：

```sh
# 查看内置主题
./bin/dawnprint themes

# 复制一份改完即可零编译直接调试
cp -r themes/tea themes/my-theme
./bin/dawnprint demo -sample juya -format html -theme ./themes/my-theme > my-theme.html
./bin/dawnprint demo -sample juya -format png -theme ./themes/my-theme > my-theme.png
```

模板可用字段和提交说明见 [themes/README.md](themes/README.md)。

## 每天怎么出一期

先生成一份配置文件，按自己的口味增删信源、改标题或调整截稿时间：

```sh
./bin/dawnprint init > dawnprint.json
./bin/dawnprint sources -config dawnprint.json
```

默认启用 64 个一手官方源（厂商博客、开源仓库 Releases、研究机构索引），公开示例里关闭了第三方聚合站索引，省去上游改版带来的麻烦。新增自定义源前，可以用 `dawnprint sources -check <RSS地址>` 先试抓一次。

接着配置任意兼容 OpenAI Chat Completions 且支持 JSON 输出的模型：

```sh
export AI_BRIEF_ENDPOINT="https://your-provider.example/v1/chat/completions"
export AI_BRIEF_MODEL="your-model"
export AI_BRIEF_API_KEY="your-key"
```

想省心的话，一条命令就能把采集、撰稿、存档和建站走完：

```sh
./bin/dawnprint run -config dawnprint.json -editions editions -site dist -v
```

如果习惯发之前自己看一眼，可以把步骤拆开：

```sh
# 1. 采集候选并生成初稿（-mode deep 会对入选条目补抓正文，-mode brief 为单次快讯）
./bin/dawnprint collect -config dawnprint.json > candidates.json
./bin/dawnprint generate -config dawnprint.json -mode deep -v < candidates.json > brief.json

# 2. 打开本地审稿台（仅监听 127.0.0.1），核对候选池遗漏、改字、调序、一键复制公众号排版
./bin/dawnprint serve -file brief.json -candidates candidates.json

# 3. 满意后归档、更新站点、出卡片，有需要再推到群里
./bin/dawnprint run -config dawnprint.json -from-edition brief.json -editions editions -site dist -cards cards
```

只有 `generate` 和可选的 `illustrate` 会请求模型。想给头条配一张无文字插画时，可以先跑 `./bin/dawnprint illustrate -dry-run < brief.json` 看看提示词，满意再接生图接口。推送支持飞书、钉钉、Telegram 和通用 Webhook，同样支持 `-dry-run` 预演。

## 几点克制

- **原文与归属**：模型只看编号、来源、标题和素材文本，拿不到原始 URL；程序按编号回填官方出处和链接，并核对数字、日期和媒体署名，尽量不让幻觉溜进版面。发布前仍建议顺手点开原文核实关键数字与传闻。
- **稳态采集**：按北京时间 07:00 截稿。可用定时任务在 06:30 预采（`warm`）、06:50 补采失败源（`warm -retry`）、06:58 刷新，07:00 汇总输出，结合 7 天本地历史去重与 14 天来源健康统计（`stats`）。
- **少依赖**：除 `golang.org/x/net` 用于解析 HTML 外全部基于 Go 标准库，所有密钥只走环境变量，不落配置文件。

## 放上 GitHub Pages

仓库里已经带了 [.github/workflows/daily-brief.yml](.github/workflows/daily-brief.yml)。Fork 后在仓库 Secrets 里填好 `AI_BRIEF_ENDPOINT`、`AI_BRIEF_MODEL`、`AI_BRIEF_API_KEY`，再把 Pages 的 Source 改成 **GitHub Actions**，每天早上七点就会自动归档并更新站点。

想一起修修补补，见 [CONTRIBUTING.md](CONTRIBUTING.md)。运行 `make check` 可执行全部测试和静态检查。

[MIT License](LICENSE)
