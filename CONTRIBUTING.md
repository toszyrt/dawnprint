# 参与贡献

欢迎提交 PR、补充稳定的官方信源、打磨版式或修补问题。这个项目体量不大，尽量保持安静、好读、好改。

## 目录划分

- `themes/`：可插拔排版主题（每个主题独立目录，新增主题无需修改 Go 代码，见 [themes/README.md](themes/README.md)）
- `internal/brief`：早报数据结构、单/两阶段生成、数字与媒体署名校验（仅依赖标准库）
- `internal/config`：外部 JSON 配置读取与校验
- `internal/source`：信源目录、RSS/Atom/索引采集、正文提取、缓存去重与统计
- `internal/render`：Markdown、公众号内联排版、四套主题、PNG、卡片、RSS/JSON Feed 与静态站
- `internal/illustrate`：OpenAI 兼容生图客户端与画风预设
- `internal/workbench`：本机回环审稿台
- `internal/notify`：飞书 / 钉钉 / Telegram / Webhook 推送
- `cmd/dawnprint`：CLI 命令入口

## 几条约定

- 尽量不引入新依赖，保持 `go build` 离线即可完成。
- 原文链接不喂给模型，出处和 URL 始终从原始候选回填。
- API Key、Webhook Token 只走环境变量，不落盘配置文件，也不回显在报错里。
- 模板一律走 `html/template` 自动转义，不拼接未转义的 HTML。
- 改动或新增功能时顺手补上离线可跑的单元测试。

提交前跑一遍：

```sh
make check
```
