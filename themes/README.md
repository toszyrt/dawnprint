# Dawnprint 主题制作与贡献指南

Dawnprint 的渲染模板全部放在根目录的 `themes/` 下，新增一套主题**不需要修改任何 Go 代码**。

## 目录结构

每个主题是一个独立文件夹：

```text
themes/
└── my-theme/
    ├── theme.json   # 必填：主题元信息
    ├── page.html    # 必填：网页阅读 + 1080px 长图模板（Go html/template）
    └── card.html    # 可选：单条分享卡片模板（留空时自动回退到 tea 卡片）
```

## 1. 编写 `theme.json`

```json
{
  "id": "my-theme",
  "name": "我的主题",
  "aliases": ["myalias"],
  "description": "一句话描述这套版式的纸感、配色与适用场景",
  "author": "你的名字或 GitHub ID",
  "background": "#f7f3eb"
}
```

## 2. 模板可用字段

### `page.html` 接收的数据

- `{{.Title}}` / `{{.Tagline}}` / `{{.Description}}`：早报名称、副标题、摘要
- `{{.Date}}` / `{{.MonthDay}}` / `{{.Year}}` / `{{.Weekday}}`：日期（`2026-06-18`、`06.18`、`2026`、`星期四`）
- `{{.Count}}` / `{{.ReadMinutes}}` / `{{.Sample}}`：条数、预计阅读分钟数、是否为模拟样例
- `{{.Interactive}}`：`true` 表示浏览器交互阅读模式，`false` 表示 1080px 离线长图模式（务必在 `not .Interactive` 时设置 `body { width: 1080px }` 且不输出外部图片和脚本）
- `{{.Overview}}`：`[]string`，今日概览列表
- `{{.Categories}}`：`[]string`，本期出现的分类列表
- `{{.Articles}}`：`[]Article`，每条包含 `.Title`、`.Category`、`.Summary`、`.Body`、`.KeyPoints`、`.Table`（`.Headers` / `.Rows`）、`.Commentary`、`.ImageURL`、`.Publisher`、`.URL`、`.AllSources`
- 导航链接（仅静态站模式非空）：`{{.HomeURL}}`、`{{.PrevURL}}`、`{{.NextURL}}`、`{{.MarkdownURL}}`、`{{.WeChatURL}}`、`{{.PaperURL}}`、`{{.RSSURL}}`、`{{.CanonicalURL}}`
- 主题切换列表：`{{.Themes}}`（所有可切换的内置主题 `{ID, Name}`）
- 内置模板函数：`add1`、`pad2`（输出 `01`..`09`）、`paragraphs`（按换行拆段落）

### `card.html` 接收的数据

- `{{.Title}}` / `{{.Tagline}}` / `{{.Date}}` / `{{.MonthDay}}` / `{{.Weekday}}` / `{{.Total}}` / `{{.Number}}`
- `{{.IsCover}}`：`true` 为封面概览卡（使用 `{{.Overview}}`），`false` 为单条内容卡（使用 `{{.Article}}` 与 `{{.SourceLabel}}`）

## 3. 零编译本地实时调试

直接把本地目录路径传给 `-theme`，无需重新编译即可调试 HTML、PNG 和分享卡片：

```sh
./bin/dawnprint demo -sample juya -format html -theme ./themes/my-theme > preview.html
./bin/dawnprint demo -sample juya -format png -theme ./themes/my-theme > preview.png
./bin/dawnprint render -format cards -theme ./themes/my-theme -out ./cards -png < examples/juya-demo.json
```

## 4. 提交 PR

把你的主题目录放进 `themes/<id>/`，运行 `make check` 确认所有内置主题渲染测试自动通过后即可提 PR。
