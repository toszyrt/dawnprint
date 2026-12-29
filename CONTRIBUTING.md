# Contributing to Dawnprint · 晨印

欢迎为 Dawnprint 贡献代码、信源、主题或文档。本项目追求**极简依赖、本地优先、严格防幻觉与安全默认**，提交 PR 前请了解以下约定。

## 架构约定

| 目录 | 职责 | 依赖规则 |
| --- | --- | --- |
| `internal/brief` | 核心 `Edition`/`Article` Schema、单/两阶段生成、防幻觉数字与署名校验 | 仅 Go 标准库 |
| `internal/config` | 外部 JSON 配置解析与校验（严禁存放密钥） | 标准库 + `internal/brief` |
| `internal/source` | 信源目录、RSS/Atom/索引采集、SSRF 防护全文提取、缓存与健康统计 | + `golang.org/x/net/html` |
| `internal/render` | Markdown、公众号内联 HTML、多主题阅读器、PNG、分享卡片、RSS/JSON Feed、静态站 | 仅标准库 + `internal/brief` |
| `internal/illustrate` | OpenAI 兼容生图客户端与风格预设 | 仅标准库 + `internal/brief` |
| `internal/workbench` | 仅限本机回环的交互审稿台 | 标准库 + `brief` + `render` |
| `internal/notify` | 飞书 / 钉钉 / Telegram / Webhook 推送器 | 仅标准库 + `internal/brief` |
| `cmd/dawnprint` | CLI 子命令编排 | 仅组合上述包 |

## 安全与质量红线

1. **零新增重依赖**：优先使用 Go 标准库与现有 `golang.org/x/net`，保持单二进制离线可构建。
2. **模型不碰原文链接**：候选 URL 不发给模型；文章 `Publisher`、`URL` 与 `Sources` 必须按 ID 从原始候选回填。
3. **凭据不进配置与错误日志**：API Key、Webhook Token 只能从环境变量读取，不得写入配置文件、CLI 参数回显或错误文案。
4. **渲染零 XSS**：所有模板基于 `html/template` 自动转义，正文与表格采用结构化字段而非原始 HTML 注入；PNG 离线渲染严格隔离外部网络。
5. **新功能必带单测**：新增信源解析、渲染格式、推送渠道或 CLI 行为均需附带离线可运行的单元测试。

## 本地验证

```sh
make check
go test -race -count=1 ./...
```
