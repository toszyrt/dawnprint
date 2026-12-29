// Command dawnprint collects, composes, illustrates, edits, renders, and publishes an open-source AI morning digest.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"time"

	"github.com/toszyrt/dawnprint/internal/brief"
	"github.com/toszyrt/dawnprint/internal/config"
	"github.com/toszyrt/dawnprint/internal/illustrate"
	"github.com/toszyrt/dawnprint/internal/notify"
	"github.com/toszyrt/dawnprint/internal/render"
	"github.com/toszyrt/dawnprint/internal/source"
	"github.com/toszyrt/dawnprint/internal/workbench"
)

const usage = `Dawnprint · 晨印 AI 早报

用法  dawnprint <命令> [选项]

  init        生成默认配置文件 JSON（可重定向保存为 dawnprint.json）
  demo        离线编排示例，支持 png / json / markdown / wechat / html 与可插拔主题
  themes      列出内置排版主题（支持直接传本地主题目录 -theme ./themes/my-theme 调试）
  sources     列出当前启用的信源目录，或用 -check 测试单个 RSS/Atom 地址
  warm        预采集并缓存公开资讯，-retry 仅重试本期失败或未采集的来源
  collect     采集公开资讯，输出候选 JSON，不调用模型
  generate    从标准输入读取候选，调用模型生成早报 JSON 并保存本地历史（支持 brief / deep）
  illustrate  调用兼容 OpenAI 的生图接口为头条生成编辑插画，更新 image_url（支持 -dry-run）
  render      从标准输入读取早报 JSON，渲染为 png / markdown / wechat / html / cards
  site        从早报 JSON 目录构建多期静态归档站（HTML + 复古报 + MD + 公众号排版 + RSS + JSON Feed）
  serve       启动本地审稿台（127.0.0.1），支持候选池挑稿、可视化编辑、一键复制公众号排版
  notify      推送早报概览到飞书、钉钉、Telegram 或通用 Webhook（支持 -dry-run）
  run         一键串联采集、生成、归档、构建静态站与推送（也可用 -from-edition 仅发布）
  stats       查看近期各来源的采集和入选统计

PNG 是二进制数据，请重定向到文件。PNG 渲染需要本地 Chromium、Chrome 或 Edge。
  dawnprint demo > demo.png
  dawnprint demo -sample juya -format html > demo.html
  dawnprint demo -sample juya -format markdown > demo.md
  dawnprint demo -sample juya -format wechat > wechat.html
  dawnprint run -from-edition examples/juya-demo.json -editions editions -site dist

运行 dawnprint <命令> --help 查看选项。只有 generate 与 illustrate 会调用模型。
`

type batch struct {
	Date       string            `json:"date"`
	Candidates []brief.Candidate `json:"candidates"`
	Items      json.RawMessage   `json:"items,omitempty"`
}

// Keep access to the network, credentials, history, and side effects explicit at call sites.
type commands struct {
	warm       func(context.Context, string, time.Time, bool) error
	warmOpt    func(context.Context, string, time.Time, bool, source.Options) error
	collect    func(context.Context, string, time.Time) (string, []brief.Candidate, error)
	collectOp  func(context.Context, string, time.Time, source.Options) (string, []brief.Candidate, error)
	checkFeed  func(context.Context, string, string, time.Time, *http.Client) ([]brief.Candidate, error)
	generate   func(context.Context, brief.ModelConfig, string, []brief.Candidate, http.RoundTripper) (brief.Edition, error)
	illustrate func(context.Context, illustrate.Config, brief.Edition, http.RoundTripper) (brief.Edition, []illustrate.PlanItem, error)
	record     func(string, brief.Edition) error
	render     func(context.Context, io.Writer, brief.Edition) error
	renderThm  func(context.Context, io.Writer, brief.Edition, render.Theme) error
	sendNote   func(context.Context, notify.Options, brief.Edition, http.RoundTripper) error
	terminal   bool
	getenv     func(string) string
	errOut     io.Writer
}

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	cmd := commands{
		warm:       source.WarmLocal,
		warmOpt:    source.WarmWithOptions,
		collect:    source.CollectLocal,
		collectOp:  source.CollectWithOptions,
		checkFeed:  source.CheckFeed,
		generate:   brief.Generate,
		illustrate: illustrate.Generate,
		record:     source.RecordLocal,
		render:     render.RenderPNG,
		renderThm:  render.RenderPNGWithTheme,
		sendNote:   notify.Send,
		getenv:     os.Getenv,
		terminal:   terminalOutput(os.Stdout),
		errOut:     os.Stderr,
	}
	err := cmd.run(ctx, os.Args[1:], os.Stdin, os.Stdout)
	stop()
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

// Treat character devices conservatively, except for explicit redirection to the null device.
func terminalOutput(out *os.File) bool {
	info, err := out.Stat()
	if err != nil || info.Mode()&os.ModeCharDevice == 0 {
		return false
	}
	null, err := os.Stat(os.DevNull)
	return err != nil || !os.SameFile(info, null)
}

func help(s string) bool {
	return s == "help" || s == "-h" || s == "-help" || s == "--help"
}

func (cmd commands) env(key string) string {
	if cmd.getenv == nil {
		return ""
	}
	return strings.TrimSpace(cmd.getenv(key))
}

func (cmd commands) logf(format string, args ...any) {
	if cmd.errOut != nil {
		fmt.Fprintf(cmd.errOut, format+"\n", args...)
	}
}

func (cmd commands) sourceOptions(cfg config.Config, proxyFlag string) (source.Options, error) {
	loc, err := cfg.Location()
	if err != nil {
		return source.Options{}, err
	}
	extra := make([]source.Feed, len(cfg.Sources.ExtraRSS))
	for i, f := range cfg.Sources.ExtraRSS {
		extra[i] = source.Feed{Name: f.Name, URL: f.URL}
	}
	proxy := strings.TrimSpace(proxyFlag)
	if proxy == "" {
		proxy = cmd.env("AI_BRIEF_PROXY")
	}
	if proxy == "" {
		proxy = strings.TrimSpace(cfg.Sources.Proxy)
	}
	return source.Options{
		IncludeBuiltinOfficial:   cfg.UseBuiltinOfficial(),
		IncludeThirdPartyIndexes: cfg.UseThirdPartyIndexes(),
		ExtraRSS:                 extra,
		Disable:                  cfg.Sources.Disable,
		ProxyURL:                 proxy,
		Location:                 loc,
		CutoffHour:               cfg.Cutoff(),
	}, nil
}

func (cmd commands) run(ctx context.Context, args []string, in io.Reader, out io.Writer) error {
	if len(args) == 0 || (len(args) == 1 && help(args[0])) {
		_, err := io.WriteString(out, usage)
		return err
	}
	if args[0] == "help" && len(args) == 2 {
		args = []string{args[1], "--help"}
	}
	name, args := args[0], args[1:]
	fs := flag.NewFlagSet(name, flag.ContinueOnError)
	// Flag parsing can echo arbitrary input, including a misplaced credential.
	fs.SetOutput(io.Discard)

	var (
		input, sample, state, cfgPath, format, themeRaw, mode, proxyURL string
		outDir, inDir, assetsDir, siteTitle, baseURL, addr, filePath    string
		candidatesPath, channel, siteURL, description, checkURL         string
		styleRaw, sizeRaw, publicBaseURL, editionsDir, siteDir          string
		fromCandidates, fromEdition, cardsDir, pngPath                  string
		retryOnly, disableThinking, noFullText, cardsPNG, dryRun        bool
		jsonOut, force, verbose, doNotify                               bool
		days, limit, count                                              int
	)

	switch name {
	case "init":
		description = "输出一份推荐的 dawnprint.json 初始配置，可重定向保存到本地。"
	case "themes":
		description = "列出 themes/ 下的全部内置主题及其别名。渲染或预览时也可直接传入任意本地主题目录路径。"
		fs.BoolVar(&jsonOut, "json", false, "以 JSON 格式输出主题列表")
	case "demo":
		description = "离线编排示例早报。默认输出复古报风 PNG，也可指定 -sample juya 或 -format json|markdown|wechat|html。\n  dawnprint demo > demo.png\n  dawnprint demo -sample juya -format html > demo.html"
		fs.StringVar(&sample, "sample", "classic", "内置示例：classic（经典快讯）或 juya（深度早报样例）")
		fs.StringVar(&input, "input", "", "自定义示例文件路径，使用 - 从标准输入读取")
		fs.StringVar(&format, "format", "png", "输出格式：png、json、markdown、wechat 或 html")
		fs.StringVar(&themeRaw, "theme", "", "主题名或本地主题目录（如 tea、newspaper、swiss、obsidian 或 ./themes/my-theme）")
	case "sources":
		description = "查看当前配置下启用的全部信源，或用 -check 实时测试单个 RSS/Atom 地址。"
		fs.StringVar(&cfgPath, "config", "", "可选配置文件路径（dawnprint.json）")
		fs.BoolVar(&jsonOut, "json", false, "以 JSON 格式输出信源列表")
		fs.StringVar(&checkURL, "check", "", "测试抓取并解析单个 HTTPS RSS/Atom 地址")
		fs.StringVar(&proxyURL, "proxy", "", "测试抓取时的可选代理地址")
	case "warm":
		description = "预采集本期公开来源并更新本地缓存，不调用模型。"
		fs.StringVar(&cfgPath, "config", "", "可选配置文件路径（dawnprint.json）")
		fs.StringVar(&state, "state", ".ai-brief", "私有状态目录")
		fs.BoolVar(&retryOnly, "retry", false, "仅重试本期失败或尚未采集的来源")
		fs.StringVar(&proxyURL, "proxy", "", "可选回退代理地址（http/https/socks5），也可用 AI_BRIEF_PROXY")
	case "collect":
		description = "采集公开资讯并输出含 date 和 candidates 的 JSON，不调用模型。"
		fs.StringVar(&cfgPath, "config", "", "可选配置文件路径（dawnprint.json）")
		fs.StringVar(&state, "state", ".ai-brief", "私有状态目录")
		fs.StringVar(&proxyURL, "proxy", "", "可选回退代理地址（http/https/socks5），也可用 AI_BRIEF_PROXY")
	case "generate":
		description = "从标准输入读取 collect 的 JSON，调用模型并输出早报 JSON。成功后保存本地历史，不对外发布。\n调用可能产生费用。请设置 AI_BRIEF_ENDPOINT 和 AI_BRIEF_MODEL。需要鉴权时请设置 AI_BRIEF_API_KEY。"
		fs.StringVar(&cfgPath, "config", "", "可选配置文件路径（dawnprint.json）")
		fs.StringVar(&state, "state", ".ai-brief", "私有状态目录")
		fs.StringVar(&mode, "mode", "", "生成模式：brief（单次快讯）或 deep（两阶段聚类 + 全文深度早报）")
		fs.IntVar(&limit, "limit", 0, "最多收录条数（brief 默认 30，deep 默认 15）")
		fs.BoolVar(&disableThinking, "disable-thinking", false, "向支持该扩展的模型请求关闭思考过程")
		fs.BoolVar(&noFullText, "no-fulltext", false, "deep 模式下禁用第二阶段全文抓取")
		fs.StringVar(&proxyURL, "proxy", "", "deep 模式抓取全文时的可选代理地址")
		fs.BoolVar(&verbose, "v", false, "向 stderr 输出非敏感的 token 消耗摘要")
	case "illustrate":
		description = "从标准输入读取早报 JSON，调用兼容 OpenAI 的生图接口为头条生成配图并输出更新后的早报 JSON。\n请设置 AI_BRIEF_IMAGE_ENDPOINT 与 AI_BRIEF_IMAGE_MODEL（密钥优先读取 AI_BRIEF_IMAGE_API_KEY，否则回退 AI_BRIEF_API_KEY）。"
		fs.StringVar(&outDir, "out", "assets", "生成图片保存目录")
		fs.StringVar(&styleRaw, "style", "juya", "画风预设：juya（暖橙早茶）、newspaper（复古版画）或 minimal（极简几何）")
		fs.IntVar(&count, "count", 1, "为前 N 条新闻生成配图（1 至 5）")
		fs.StringVar(&sizeRaw, "size", "1536x1024", "生成图片尺寸")
		fs.StringVar(&publicBaseURL, "public-base-url", "", "可选公网 HTTPS 基础地址，设置后自动回填各条目的 image_url")
		fs.BoolVar(&force, "force", false, "覆盖已有 image_url 的条目重新生成")
		fs.BoolVar(&dryRun, "dry-run", false, "仅输出生图提示词计划 JSON，不发起 API 请求")
	case "render":
		description = "从标准输入读取早报 JSON，渲染为 PNG 长图、Markdown、公众号排版 HTML、交互网页或单条分享卡片。\n  dawnprint render < brief.json > brief.png\n  dawnprint render -format markdown < brief.json > 2026-12-29.md\n  dawnprint render -format wechat < brief.json > wechat.html"
		fs.StringVar(&format, "format", "png", "输出格式：png、markdown、wechat、html 或 cards")
		fs.StringVar(&themeRaw, "theme", "newspaper", "主题名或本地主题目录（运行 dawnprint themes 查看内置主题）")
		fs.StringVar(&outDir, "out", "", "输出目录（-format cards 时必填）")
		fs.BoolVar(&cardsPNG, "png", false, "与 -format cards 配合使用，同时渲染每张卡片的 PNG")
	case "site":
		description = "读取目录下全部早报 JSON，生成可直接部署到 GitHub Pages 的静态归档站、rss.xml 与 feed.json。"
		fs.StringVar(&cfgPath, "config", "", "可选配置文件路径（dawnprint.json）")
		fs.StringVar(&inDir, "in", "", "存放早报 JSON 的输入目录（必填）")
		fs.StringVar(&outDir, "out", "dist", "静态站点输出目录")
		fs.StringVar(&assetsDir, "assets", "", "可选本地配图目录，将自动复制到输出站点的 assets/ 下")
		fs.StringVar(&siteTitle, "title", "", "站点标题（覆盖配置）")
		fs.StringVar(&baseURL, "base-url", "", "站点公网地址（用于 RSS、JSON Feed 与 OG 标签）")
		fs.StringVar(&themeRaw, "theme", "", "站点默认主题名或本地主题目录（如 tea、swiss、obsidian）")
	case "serve":
		description = "启动本地审稿台（仅监听 127.0.0.1），支持候选池挑稿、可视化编辑、实时预览与一键复制公众号排版。"
		fs.StringVar(&filePath, "file", "", "待编辑的早报 JSON 路径（留空则加载内置只读示例）")
		fs.StringVar(&candidatesPath, "candidates", "", "可选 candidates.json 路径，在审稿台内直接浏览候选池并一键加入早报")
		fs.StringVar(&sample, "sample", "juya", "无 -file 时的内置示例：juya 或 classic")
		fs.StringVar(&addr, "addr", "127.0.0.1:8787", "仅限本机回环的监听地址")
	case "notify":
		description = "从标准输入读取早报 JSON，推送今日概览到飞书、钉钉、Telegram 或通用 Webhook。\n凭据请通过环境变量提供：AI_BRIEF_NOTIFY_WEBHOOK、AI_BRIEF_TELEGRAM_TOKEN、AI_BRIEF_TELEGRAM_CHAT_ID。"
		fs.StringVar(&cfgPath, "config", "", "可选配置文件路径（dawnprint.json）")
		fs.StringVar(&channel, "channel", "", "推送渠道：feishu、dingtalk、telegram 或 webhook")
		fs.StringVar(&siteURL, "site-url", "", "可选站点根地址，用于附上「阅读完整早报」链接")
		fs.BoolVar(&dryRun, "dry-run", false, "仅输出推送 JSON 载荷，不发出网络请求")
	case "run":
		description = "一键编排每日出刊流程：采集 → 生成 → 归档（JSON/MD/公众号排版）→ 构建静态站与 RSS → 可选导出卡片/PNG 与推送。"
		fs.StringVar(&cfgPath, "config", "", "可选配置文件路径（dawnprint.json）")
		fs.StringVar(&state, "state", ".ai-brief", "私有状态目录")
		fs.StringVar(&mode, "mode", "", "生成模式：brief 或 deep")
		fs.IntVar(&limit, "limit", 0, "最多收录条数")
		fs.StringVar(&editionsDir, "editions", "editions", "每日早报归档目录（写入 YYYY-MM-DD.json/.md/.wechat.html）")
		fs.StringVar(&siteDir, "site", "dist", "静态站点输出目录（设为空字符串可跳过建站）")
		fs.StringVar(&assetsDir, "assets", "", "可选配图目录，将复制到静态站 assets/")
		fs.StringVar(&fromCandidates, "from-candidates", "", "跳过采集，直接读取指定的 candidates.json")
		fs.StringVar(&fromEdition, "from-edition", "", "跳过采集与模型生成，直接归档并发布指定的早报 JSON")
		fs.StringVar(&cardsDir, "cards", "", "可选分享卡片输出目录")
		fs.StringVar(&pngPath, "png", "", "可选整期长图 PNG 输出路径")
		fs.StringVar(&themeRaw, "theme", "tea", "长图与分享卡片主题名或本地主题目录（如 tea、newspaper、swiss、obsidian）")
		fs.BoolVar(&cardsPNG, "cards-png", false, "为分享卡片同时生成 PNG（需本地浏览器）")
		fs.BoolVar(&doNotify, "notify", false, "出刊后发送推送通知（读取配置或环境变量）")
		fs.StringVar(&channel, "channel", "", "推送渠道覆盖（配合 -notify）")
		fs.StringVar(&proxyURL, "proxy", "", "可选回退代理地址")
		fs.BoolVar(&disableThinking, "disable-thinking", false, "请求关闭模型思考过程")
		fs.BoolVar(&noFullText, "no-fulltext", false, "deep 模式下禁用第二阶段全文抓取")
		fs.BoolVar(&verbose, "v", false, "向 stderr 输出详细步骤与 token 摘要")
	case "stats":
		description = "按北京时间汇总各来源的请求成功率、候选数、入选数和失败原因。"
		fs.StringVar(&state, "state", ".ai-brief", "私有状态目录")
		fs.IntVar(&days, "days", 7, "统计最近天数，范围 1 至 14")
	default:
		return errors.New("命令无效，请用 dawnprint --help 查看用法")
	}

	if len(args) == 1 && args[0] == "help" {
		args = []string{"--help"}
	}
	err := fs.Parse(args)
	if errors.Is(err, flag.ErrHelp) {
		fs.SetOutput(out)
		fmt.Fprintf(out, "用法  dawnprint %s [选项]\n%s\n\n", name, description)
		fs.PrintDefaults()
		return nil
	}
	if err != nil || fs.NArg() > 0 {
		return fmt.Errorf("参数无效，请用 dawnprint %s --help 查看选项", name)
	}

	switch name {
	case "init":
		raw, err := config.Example().MarshalPretty()
		if err != nil {
			return errors.New("无法生成示例配置")
		}
		_, err = out.Write(raw)
		return err

	case "themes":
		list := render.ListThemes()
		if jsonOut {
			return writeJSON(out, list)
		}
		fmt.Fprintf(out, "共内置 %d 套排版主题（也支持直接传本地目录 -theme ./path/to/theme）\nID\t名称\t别名\t卡片\t说明\n", len(list))
		for _, t := range list {
			card := "回退"
			if t.HasCard {
				card = "独立"
			}
			fmt.Fprintf(out, "%s\t%s\t%s\t%s\t%s\n", t.ID, t.Name, strings.Join(t.Aliases, ","), card, t.Description)
		}
		return nil

	case "sources":
		return cmd.inspectSources(ctx, cfgPath, checkURL, proxyURL, jsonOut, out)

	case "warm", "collect":
		if err := privateState(state); err != nil {
			return err
		}
		useOpts := cfgPath != "" || proxyURL != "" || cmd.env("AI_BRIEF_PROXY") != ""
		var opts source.Options
		if useOpts {
			cfg, err := config.Load(cfgPath)
			if err != nil {
				return errors.New("无法加载配置文件，请检查 -config 路径与内容")
			}
			opts, err = cmd.sourceOptions(cfg, proxyURL)
			if err != nil {
				return errors.New("来源配置无效，请检查时区与代理设置")
			}
		}
		if name == "warm" {
			var err error
			if useOpts && cmd.warmOpt != nil {
				err = cmd.warmOpt(ctx, state, time.Now(), retryOnly, opts)
			} else {
				err = cmd.warm(ctx, state, time.Now(), retryOnly)
			}
			if err != nil {
				return errors.New("预采集失败，请检查网络、可用来源和状态目录")
			}
			return nil
		}
		var (
			date  string
			items []brief.Candidate
		)
		if useOpts && cmd.collectOp != nil {
			date, items, err = cmd.collectOp(ctx, state, time.Now(), opts)
		} else {
			date, items, err = cmd.collect(ctx, state, time.Now())
		}
		if err != nil {
			return errors.New("采集失败，请检查网络、可用来源和状态目录")
		}
		return writeJSON(out, batch{Date: date, Candidates: items})

	case "generate":
		return cmd.generateBrief(ctx, cfgPath, state, mode, limit, disableThinking, noFullText, proxyURL, verbose, in, out)

	case "illustrate":
		return cmd.illustrateEdition(ctx, outDir, styleRaw, sizeRaw, publicBaseURL, count, force, dryRun, in, out)

	case "stats":
		if days < 1 || days > 14 {
			return errors.New("统计天数应为 1 至 14")
		}
		if source.ReportSourceStats(state, time.Now(), days, out) != nil {
			return errors.New("无法读取或输出来源统计")
		}
		return nil

	case "site":
		return cmd.buildSite(cfgPath, inDir, outDir, assetsDir, siteTitle, baseURL, themeRaw, out)

	case "serve":
		return cmd.serveWorkbench(ctx, filePath, candidatesPath, sample, addr, out)

	case "notify":
		return cmd.notifyEdition(ctx, cfgPath, channel, siteURL, dryRun, in, out)

	case "run":
		return cmd.runPipeline(ctx, runParams{
			cfgPath:         cfgPath,
			state:           state,
			mode:            mode,
			limit:           limit,
			editionsDir:     editionsDir,
			siteDir:         siteDir,
			assetsDir:       assetsDir,
			fromCandidates:  fromCandidates,
			fromEdition:     fromEdition,
			cardsDir:        cardsDir,
			pngPath:         pngPath,
			themeRaw:        themeRaw,
			cardsPNG:        cardsPNG,
			doNotify:        doNotify,
			channel:         channel,
			proxyURL:        proxyURL,
			disableThinking: disableThinking,
			noFullText:      noFullText,
			verbose:         verbose,
		}, out)

	case "demo":
		return cmd.runDemo(ctx, sample, input, format, themeRaw, in, out)

	case "render":
		return cmd.runRender(ctx, format, themeRaw, outDir, cardsPNG, in, out)
	}
	return nil
}

func (cmd commands) inspectSources(ctx context.Context, cfgPath, checkURL, proxyURL string, jsonOut bool, out io.Writer) error {
	if strings.TrimSpace(checkURL) != "" {
		check := cmd.checkFeed
		if check == nil {
			check = source.CheckFeed
		}
		proxy := strings.TrimSpace(proxyURL)
		if proxy == "" {
			proxy = cmd.env("AI_BRIEF_PROXY")
		}
		items, err := check(ctx, checkURL, proxy, time.Now(), nil)
		if err != nil {
			return errors.New("抓取或解析失败，请检查 HTTPS 地址、网络与 RSS/Atom 格式")
		}
		if jsonOut {
			return writeJSON(out, items)
		}
		fmt.Fprintf(out, "解析成功：近 24 小时共 %d 条候选\n", len(items))
		for i, c := range items {
			if i >= 10 {
				fmt.Fprintf(out, "… 其余 %d 条已省略（加 -json 查看全部）\n", len(items)-10)
				break
			}
			fmt.Fprintf(out, "%2d. %s\n    %s\n", i+1, c.Title, c.URL)
		}
		return nil
	}
	cfg, err := config.Load(cfgPath)
	if err != nil {
		return errors.New("无法加载配置文件，请检查 -config 路径与内容")
	}
	opts, err := cmd.sourceOptions(cfg, proxyURL)
	if err != nil {
		return errors.New("来源配置无效")
	}
	list := source.ListSources(opts)
	if jsonOut {
		return writeJSON(out, list)
	}
	fmt.Fprintf(out, "共启用 %d 个信源\n类型\t名称\t地址\n", len(list))
	for _, s := range list {
		fmt.Fprintf(out, "%s\t%s\t%s\n", s.Kind, s.Name, s.URL)
	}
	return nil
}

func (cmd commands) runDemo(ctx context.Context, sample, input, format, themeRaw string, in io.Reader, out io.Writer) error {
	switch format {
	case "png", "json", "markdown", "wechat", "html":
	default:
		return errors.New("示例输出格式仅支持 png、json、markdown、wechat 或 html")
	}
	if format == "png" && cmd.terminal {
		return errors.New("PNG 是二进制图片，请在命令后加 > brief.png 保存到文件")
	}
	if themeRaw == "" {
		if sample == "juya" {
			themeRaw = "tea"
		} else {
			themeRaw = "newspaper"
		}
	}
	theme, err := render.ParseTheme(themeRaw)
	if err != nil {
		return errors.New("未找到该主题，请运行 dawnprint themes 查看内置主题或传入有效主题目录")
	}

	edition, err := loadDemoEdition(sample, input, in)
	if err != nil {
		return err
	}
	return cmd.outputEdition(ctx, edition, format, theme, "", false, out)
}

func loadDemoEdition(sample, input string, in io.Reader) (brief.Edition, error) {
	if input == "" {
		switch sample {
		case "", "classic":
			input = "examples/demo.json"
		case "juya":
			input = "examples/juya-demo.json"
		default:
			return brief.Edition{}, errors.New("示例类型仅支持 classic 或 juya")
		}
	}
	var raw []byte
	var err error
	if input == "-" {
		raw, err = io.ReadAll(io.LimitReader(in, (4<<20)+1))
	} else {
		raw, err = os.ReadFile(input)
	}
	if err != nil || len(raw) > 4<<20 {
		return brief.Edition{}, errors.New("无法打开示例文件，请检查 -input 路径")
	}

	// Support both direct Edition JSON (examples/juya-demo.json) and batch demo JSON (examples/demo.json).
	var direct brief.Edition
	if json.Unmarshal(raw, &direct) == nil && len(direct.Articles) > 0 {
		if err := direct.Validate(); err != nil {
			return brief.Edition{}, errors.New("示例早报 JSON 无效")
		}
		return direct, nil
	}

	var example batch
	if json.Unmarshal(raw, &example) != nil {
		return brief.Edition{}, errors.New("请输入单个不超过 4 MiB 的有效 JSON 对象")
	}
	reply, err := json.Marshal(map[string]json.RawMessage{"items": example.Items})
	if err != nil {
		return brief.Edition{}, errors.New("示例条目无效")
	}
	edition, err := brief.Compose(example.Date, example.Candidates, string(reply), brief.MaxEditionArticles)
	if err != nil {
		return brief.Edition{}, errors.New("示例编排失败，请检查日期、候选和入选条目")
	}
	return edition, nil
}

func (cmd commands) runRender(ctx context.Context, format, themeRaw, outDir string, cardsPNG bool, in io.Reader, out io.Writer) error {
	switch format {
	case "png", "markdown", "wechat", "html", "cards":
	default:
		return errors.New("渲染格式仅支持 png、markdown、wechat、html 或 cards")
	}
	if format == "png" && cmd.terminal {
		return errors.New("PNG 是二进制图片，请在命令后加 > brief.png 保存到文件")
	}
	if format == "cards" && strings.TrimSpace(outDir) == "" {
		return errors.New("渲染分享卡片请通过 -out 指定输出目录")
	}
	theme, err := render.ParseTheme(themeRaw)
	if err != nil {
		return errors.New("未找到该主题，请运行 dawnprint themes 查看内置主题或传入有效主题目录")
	}
	var edition brief.Edition
	if readJSON(in, &edition) != nil || edition.Validate() != nil {
		return errors.New("早报 JSON 无效，请提供含 date 和 articles 的完整早报")
	}
	return cmd.outputEdition(ctx, edition, format, theme, outDir, cardsPNG, out)
}

func (cmd commands) outputEdition(ctx context.Context, edition brief.Edition, format string, theme render.Theme, outDir string, cardsPNG bool, out io.Writer) error {
	switch format {
	case "json":
		return writeJSON(out, edition)
	case "markdown":
		b, err := render.RenderMarkdown(edition)
		if err != nil {
			return errors.New("Markdown 渲染失败")
		}
		_, err = out.Write(b)
		return err
	case "wechat":
		b, err := render.RenderWeChat(edition)
		if err != nil {
			return errors.New("公众号排版渲染失败")
		}
		_, err = out.Write(b)
		return err
	case "html":
		b, err := render.RenderHTML(edition, theme)
		if err != nil {
			return errors.New("HTML 渲染失败")
		}
		_, err = out.Write(b)
		return err
	case "cards":
		files, err := render.RenderCards(ctx, outDir, edition, render.CardOptions{Theme: theme, PNG: cardsPNG})
		if err != nil {
			return fmt.Errorf("卡片渲染失败：%w", err)
		}
		for _, f := range files {
			fmt.Fprintln(out, f)
		}
		return nil
	case "png":
		if theme == render.ThemeNewspaper || cmd.renderThm == nil {
			return cmd.render(ctx, out, edition)
		}
		return cmd.renderThm(ctx, out, edition, theme)
	default:
		return errors.New("不支持的输出格式")
	}
}

func (cmd commands) buildModelConfig(cfgPath, modeFlag string, limitFlag int, disableThinkingFlag, noFullText bool, proxyFlag string, verbose bool) (brief.ModelConfig, config.Config, error) {
	fileCfg, err := config.Load(cfgPath)
	if err != nil {
		return brief.ModelConfig{}, config.Config{}, errors.New("无法加载配置文件，请检查 -config 路径与内容")
	}
	endpoint := cmd.env("AI_BRIEF_ENDPOINT")
	if endpoint == "" {
		endpoint = strings.TrimSpace(fileCfg.Model.Endpoint)
	}
	modelName := cmd.env("AI_BRIEF_MODEL")
	if modelName == "" {
		modelName = strings.TrimSpace(fileCfg.Model.Model)
	}
	if endpoint == "" || modelName == "" {
		return brief.ModelConfig{}, config.Config{}, errors.New("请设置 AI_BRIEF_ENDPOINT 和 AI_BRIEF_MODEL")
	}

	effMode := strings.TrimSpace(modeFlag)
	if effMode == "" {
		effMode = fileCfg.Model.Mode
	}
	if effMode != "" && effMode != "brief" && effMode != "deep" {
		return brief.ModelConfig{}, config.Config{}, errors.New("生成模式仅支持 brief 或 deep")
	}
	effLimit := limitFlag
	if effLimit == 0 {
		if cfgPath != "" {
			effLimit = fileCfg.Model.Limit
		} else if effMode == "deep" {
			effLimit = 15
		} else {
			effLimit = brief.MaxEditionArticles
		}
	}

	var customPrompt string
	if pf := strings.TrimSpace(fileCfg.Model.PromptFile); pf != "" {
		rawPrompt, err := os.ReadFile(pf)
		if err != nil {
			return brief.ModelConfig{}, config.Config{}, errors.New("无法读取自定义提示词文件")
		}
		customPrompt = string(rawPrompt)
	}

	var fetcher brief.ArticleFetcher
	if effMode == "deep" && !noFullText && fileCfg.UseFullText() {
		proxy := strings.TrimSpace(proxyFlag)
		if proxy == "" {
			proxy = cmd.env("AI_BRIEF_PROXY")
		}
		if proxy == "" {
			proxy = strings.TrimSpace(fileCfg.Sources.Proxy)
		}
		proxyClient, err := source.NewProxyClient(proxy)
		if err != nil {
			return brief.ModelConfig{}, config.Config{}, errors.New("代理地址无效")
		}
		fetcher = source.NewArticleFetcher(nil, proxyClient)
	}

	envDisableThink := cmd.env("AI_BRIEF_DISABLE_THINKING")
	disableThink := disableThinkingFlag || fileCfg.Model.DisableThinking || envDisableThink == "1" || strings.EqualFold(envDisableThink, "true")

	cfg := brief.ModelConfig{
		Endpoint:        endpoint,
		Model:           modelName,
		APIKey:          cmd.env("AI_BRIEF_API_KEY"),
		Limit:           effLimit,
		DisableThinking: disableThink,
		Mode:            effMode,
		Prompt:          customPrompt,
		Categories:      fileCfg.Editorial.Categories,
		FetchArticle:    fetcher,
	}
	if cfgPath != "" {
		cfg.Title = fileCfg.Title
		cfg.Tagline = fileCfg.Tagline
	}
	if verbose {
		cfg.OnUsage = func(inTok, outTok int) {
			cmd.logf("[dawnprint] 模型用量：输入 %d tokens，输出 %d tokens", inTok, outTok)
		}
	}
	return cfg, fileCfg, nil
}

func (cmd commands) generateBrief(ctx context.Context, cfgPath, state, modeFlag string, limitFlag int, disableThinkingFlag, noFullText bool, proxyFlag string, verbose bool, in io.Reader, out io.Writer) error {
	var b batch
	if err := readJSON(in, &b); err != nil {
		return err
	}
	if day, err := time.Parse(time.DateOnly, b.Date); err != nil || day.Year() == 0 || b.Date > time.Now().UTC().Add(8*time.Hour).Format(time.DateOnly) || len(b.Candidates) < 5 {
		return errors.New("请提供不晚于今天的有效日期和至少 5 条候选")
	}
	for _, item := range b.Candidates {
		if strings.TrimSpace(item.Title) == "" || strings.TrimSpace(item.Source) == "" || !strings.HasPrefix(item.URL, "https://") {
			return errors.New("每条候选需包含标题、来源和 HTTPS 原文链接")
		}
	}
	cfg, _, err := cmd.buildModelConfig(cfgPath, modeFlag, limitFlag, disableThinkingFlag, noFullText, proxyFlag, verbose)
	if err != nil {
		return err
	}
	if err := privateState(state); err != nil {
		return err
	}
	edition, err := cmd.generate(ctx, cfg, b.Date, b.Candidates, nil)
	if err != nil {
		return errors.New("生成失败，请检查模型配置、候选内容和网络")
	}
	// Preserve a paid result even if recording the local history fails.
	historyErr := cmd.record(state, edition)
	if err := writeJSON(out, edition); err != nil {
		return err
	}
	if historyErr != nil {
		return errors.New("早报已输出，本地历史保存失败")
	}
	return nil
}

func (cmd commands) illustrateEdition(ctx context.Context, outDir, styleRaw, sizeRaw, publicBaseURL string, count int, force, dryRun bool, in io.Reader, out io.Writer) error {
	var ed brief.Edition
	if readJSON(in, &ed) != nil || ed.Validate() != nil {
		return errors.New("早报 JSON 无效，请提供含 date 和 articles 的完整早报")
	}
	style, err := illustrate.ParseStyle(styleRaw)
	if err != nil {
		return errors.New("画风仅支持 juya、newspaper 或 minimal")
	}
	apiKey := cmd.env("AI_BRIEF_IMAGE_API_KEY")
	if apiKey == "" {
		apiKey = cmd.env("AI_BRIEF_API_KEY")
	}
	cfg := illustrate.Config{
		Endpoint:      cmd.env("AI_BRIEF_IMAGE_ENDPOINT"),
		Model:         cmd.env("AI_BRIEF_IMAGE_MODEL"),
		APIKey:        apiKey,
		Style:         style,
		Size:          sizeRaw,
		Count:         count,
		OutDir:        outDir,
		PublicBaseURL: publicBaseURL,
		Force:         force,
	}
	if dryRun {
		plan, err := illustrate.BuildPlan(cfg, ed)
		if err != nil {
			return errors.New("无法生成配图计划，请检查参数与公网地址")
		}
		return writeJSON(out, plan)
	}
	if cfg.Endpoint == "" || cfg.Model == "" {
		return errors.New("请设置 AI_BRIEF_IMAGE_ENDPOINT 和 AI_BRIEF_IMAGE_MODEL")
	}
	gen := cmd.illustrate
	if gen == nil {
		gen = illustrate.Generate
	}
	updated, _, err := gen(ctx, cfg, ed, nil)
	if err != nil {
		return errors.New("配图生成失败，请检查生图接口配置与网络")
	}
	return writeJSON(out, updated)
}

func (cmd commands) buildSite(cfgPath, inDir, outDir, assetsDir, titleFlag, baseURLFlag, themeRaw string, out io.Writer) error {
	if strings.TrimSpace(inDir) == "" {
		return errors.New("请使用 -in 指定存放早报 JSON 的目录")
	}
	fileCfg, err := config.Load(cfgPath)
	if err != nil {
		return errors.New("无法加载配置文件，请检查 -config 路径与内容")
	}
	editions, err := render.LoadEditionsDir(inDir)
	if err != nil {
		return errors.New("无法从输入目录读取有效的早报 JSON")
	}
	themeVal := themeRaw
	if themeVal == "" {
		themeVal = fileCfg.Site.DefaultTheme
	}
	theme, err := render.ParseTheme(themeVal)
	if err != nil {
		return errors.New("未找到该主题，请运行 dawnprint themes 查看内置主题或传入有效主题目录")
	}
	title := strings.TrimSpace(titleFlag)
	if title == "" {
		title = fileCfg.Title
	}
	base := strings.TrimSpace(baseURLFlag)
	if base == "" {
		base = fileCfg.Site.BaseURL
	}
	meta := render.SiteMeta{
		Title:        title,
		Description:  fileCfg.Site.Description,
		BaseURL:      base,
		DefaultTheme: theme,
		AssetsDir:    assetsDir,
	}
	if err := render.BuildSite(editions, outDir, meta); err != nil {
		return errors.New("静态站点构建失败")
	}
	fmt.Fprintf(out, "已生成 %d 期早报静态站、RSS 与 JSON Feed -> %s\n", len(editions), filepath.Clean(outDir))
	return nil
}

func (cmd commands) serveWorkbench(ctx context.Context, filePath, candidatesPath, sample, addr string, out io.Writer) error {
	if err := workbench.ValidateLoopbackAddr(addr); err != nil {
		return errors.New("审稿台仅允许监听 localhost 或本机回环地址（如 127.0.0.1:8787）")
	}
	var ed brief.Edition
	var err error
	if strings.TrimSpace(filePath) != "" {
		raw, rerr := os.ReadFile(filePath)
		if rerr != nil {
			return errors.New("无法读取指定的早报 JSON 文件")
		}
		if json.Unmarshal(raw, &ed) != nil || ed.Validate() != nil {
			return errors.New("早报 JSON 无效，请提供含 date 和 articles 的完整早报")
		}
	} else {
		ed, err = loadDemoEdition(sample, "", nil)
		if err != nil {
			return err
		}
	}
	var cands []brief.Candidate
	if strings.TrimSpace(candidatesPath) != "" {
		raw, rerr := os.ReadFile(candidatesPath)
		if rerr != nil {
			return errors.New("无法读取候选 JSON 文件")
		}
		var b batch
		if json.Unmarshal(raw, &b) == nil && len(b.Candidates) > 0 {
			cands = b.Candidates
		} else if json.Unmarshal(raw, &cands) != nil {
			return errors.New("候选 JSON 格式无效")
		}
	}
	srv, err := workbench.NewWithCandidates(ed, filePath, cands)
	if err != nil {
		return errors.New("无法初始化本地审稿台")
	}
	return srv.Serve(ctx, addr, func(url string) {
		fmt.Fprintf(out, "Dawnprint 审稿台已启动：%s （按 Ctrl+C 停止）\n", url)
	})
}

func (cmd commands) notifyEdition(ctx context.Context, cfgPath, channelFlag, siteURLFlag string, dryRun bool, in io.Reader, out io.Writer) error {
	var ed brief.Edition
	if readJSON(in, &ed) != nil || ed.Validate() != nil {
		return errors.New("早报 JSON 无效，请提供含 date 和 articles 的完整早报")
	}
	return cmd.dispatchNotify(ctx, cfgPath, channelFlag, siteURLFlag, dryRun, ed, out)
}

func (cmd commands) dispatchNotify(ctx context.Context, cfgPath, channelFlag, siteURLFlag string, dryRun bool, ed brief.Edition, out io.Writer) error {
	fileCfg, err := config.Load(cfgPath)
	if err != nil {
		return errors.New("无法加载配置文件，请检查 -config 路径与内容")
	}
	ch := strings.TrimSpace(channelFlag)
	if ch == "" {
		ch = fileCfg.Notify.Channel
	}
	if ch == "" {
		return errors.New("请指定推送渠道 -channel（feishu、dingtalk、telegram 或 webhook）")
	}
	sURL := strings.TrimSpace(siteURLFlag)
	if sURL == "" {
		sURL = fileCfg.Notify.SiteURL
	}
	if sURL == "" {
		sURL = fileCfg.Site.BaseURL
	}
	opts := notify.Options{
		Channel:        ch,
		WebhookURL:     cmd.env("AI_BRIEF_NOTIFY_WEBHOOK"),
		TelegramToken:  cmd.env("AI_BRIEF_TELEGRAM_TOKEN"),
		TelegramChatID: cmd.env("AI_BRIEF_TELEGRAM_CHAT_ID"),
		SiteURL:        sURL,
	}
	if dryRun {
		if opts.WebhookURL == "" && ch != "telegram" {
			opts.WebhookURL = "https://example.invalid/dry-run-webhook"
		}
		if ch == "telegram" {
			if opts.TelegramToken == "" {
				opts.TelegramToken = "dry-run-token"
			}
			if opts.TelegramChatID == "" {
				opts.TelegramChatID = "@dry-run"
			}
		}
		_, payload, err := notify.BuildPayload(opts, ed)
		if err != nil {
			return errors.New("无法构造推送载荷，请检查渠道和早报格式")
		}
		_, err = out.Write(payload)
		return err
	}
	send := cmd.sendNote
	if send == nil {
		send = notify.Send
	}
	if err := send(ctx, opts, ed, nil); err != nil {
		return errors.New("推送失败，请检查渠道环境变量与网络")
	}
	return nil
}

type runParams struct {
	cfgPath         string
	state           string
	mode            string
	limit           int
	editionsDir     string
	siteDir         string
	assetsDir       string
	fromCandidates  string
	fromEdition     string
	cardsDir        string
	pngPath         string
	themeRaw        string
	cardsPNG        bool
	doNotify        bool
	channel         string
	proxyURL        string
	disableThinking bool
	noFullText      bool
	verbose         bool
}

type runReport struct {
	Date         string   `json:"date"`
	Articles     int      `json:"articles"`
	EditionJSON  string   `json:"edition_json"`
	MarkdownPath string   `json:"markdown_path"`
	WeChatPath   string   `json:"wechat_path"`
	SiteDir      string   `json:"site_dir,omitempty"`
	PNGPath      string   `json:"png_path,omitempty"`
	CardFiles    []string `json:"card_files,omitempty"`
	Notified     bool     `json:"notified,omitempty"`
}

func (cmd commands) runPipeline(ctx context.Context, p runParams, out io.Writer) error {
	theme, err := render.ParseTheme(p.themeRaw)
	if err != nil {
		return errors.New("未找到该主题，请运行 dawnprint themes 查看内置主题或传入有效主题目录")
	}
	fileCfg, err := config.Load(p.cfgPath)
	if err != nil {
		return errors.New("无法加载配置文件，请检查 -config 路径与内容")
	}

	var edition brief.Edition
	if strings.TrimSpace(p.fromEdition) != "" {
		raw, err := os.ReadFile(p.fromEdition)
		if err != nil || json.Unmarshal(raw, &edition) != nil || edition.Validate() != nil {
			return errors.New("无法读取或校验 -from-edition 指定的早报 JSON")
		}
	} else {
		var b batch
		if strings.TrimSpace(p.fromCandidates) != "" {
			raw, err := os.ReadFile(p.fromCandidates)
			if err != nil || json.Unmarshal(raw, &b) != nil {
				return errors.New("无法读取 -from-candidates 指定的候选 JSON")
			}
		} else {
			if err := privateState(p.state); err != nil {
				return err
			}
			opts, err := cmd.sourceOptions(fileCfg, p.proxyURL)
			if err != nil {
				return errors.New("来源配置无效")
			}
			if p.verbose {
				cmd.logf("[dawnprint] 正在采集候选…")
			}
			useOpts := p.cfgPath != "" || p.proxyURL != "" || cmd.env("AI_BRIEF_PROXY") != ""
			if useOpts && cmd.collectOp != nil {
				b.Date, b.Candidates, err = cmd.collectOp(ctx, p.state, time.Now(), opts)
			} else {
				b.Date, b.Candidates, err = cmd.collect(ctx, p.state, time.Now())
			}
			if err != nil {
				return errors.New("采集失败，请检查网络、可用来源和状态目录")
			}
		}
		if len(b.Candidates) < 5 {
			return errors.New("候选数量不足（至少需要 5 条）")
		}
		modelCfg, _, err := cmd.buildModelConfig(p.cfgPath, p.mode, p.limit, p.disableThinking, p.noFullText, p.proxyURL, p.verbose)
		if err != nil {
			return err
		}
		if err := privateState(p.state); err != nil {
			return err
		}
		if p.verbose {
			cmd.logf("[dawnprint] 正在调用模型生成 %s 早报（模式：%s，候选：%d 条）…", b.Date, modelCfg.Mode, len(b.Candidates))
		}
		edition, err = cmd.generate(ctx, modelCfg, b.Date, b.Candidates, nil)
		if err != nil {
			return errors.New("生成失败，请检查模型配置、候选内容和网络")
		}
		if cmd.record != nil {
			_ = cmd.record(p.state, edition)
		}
	}

	if err := os.MkdirAll(p.editionsDir, 0755); err != nil {
		return errors.New("无法创建归档目录")
	}
	jsonPath := filepath.Join(p.editionsDir, edition.Date+".json")
	mdPath := filepath.Join(p.editionsDir, edition.Date+".md")
	wxPath := filepath.Join(p.editionsDir, edition.Date+".wechat.html")

	rawJSON, err := json.MarshalIndent(edition, "", "  ")
	if err != nil || os.WriteFile(jsonPath, append(rawJSON, '\n'), 0644) != nil {
		return errors.New("无法保存早报 JSON")
	}
	mdBytes, err := render.RenderMarkdown(edition)
	if err != nil || os.WriteFile(mdPath, mdBytes, 0644) != nil {
		return errors.New("无法保存 Markdown 归档")
	}
	wxBytes, err := render.RenderWeChat(edition)
	if err != nil || os.WriteFile(wxPath, wxBytes, 0644) != nil {
		return errors.New("无法保存公众号排版 HTML")
	}

	rep := runReport{
		Date:         edition.Date,
		Articles:     len(edition.Articles),
		EditionJSON:  filepath.Clean(jsonPath),
		MarkdownPath: filepath.Clean(mdPath),
		WeChatPath:   filepath.Clean(wxPath),
	}

	if strings.TrimSpace(p.siteDir) != "" {
		editions, err := render.LoadEditionsDir(p.editionsDir)
		if err != nil {
			return errors.New("无法加载归档目录构建静态站")
		}
		siteTheme, _ := render.ParseTheme(fileCfg.Site.DefaultTheme)
		meta := render.SiteMeta{
			Title:        fileCfg.Title,
			Description:  fileCfg.Site.Description,
			BaseURL:      fileCfg.Site.BaseURL,
			DefaultTheme: siteTheme,
			AssetsDir:    p.assetsDir,
		}
		if err := render.BuildSite(editions, p.siteDir, meta); err != nil {
			return errors.New("静态站点构建失败")
		}
		rep.SiteDir = filepath.Clean(p.siteDir)
	}

	if strings.TrimSpace(p.cardsDir) != "" {
		files, err := render.RenderCards(ctx, p.cardsDir, edition, render.CardOptions{Theme: theme, PNG: p.cardsPNG})
		if err != nil {
			return fmt.Errorf("卡片渲染失败：%w", err)
		}
		rep.CardFiles = files
	}

	if strings.TrimSpace(p.pngPath) != "" {
		if err := os.MkdirAll(filepath.Dir(p.pngPath), 0755); err != nil {
			return errors.New("无法创建 PNG 输出目录")
		}
		f, err := os.Create(p.pngPath)
		if err != nil {
			return errors.New("无法创建 PNG 输出文件")
		}
		var rerr error
		if theme == render.ThemeNewspaper || cmd.renderThm == nil {
			rerr = cmd.render(ctx, f, edition)
		} else {
			rerr = cmd.renderThm(ctx, f, edition, theme)
		}
		cerr := f.Close()
		if rerr != nil || cerr != nil {
			_ = os.Remove(p.pngPath)
			return errors.New("PNG 长图渲染失败")
		}
		rep.PNGPath = filepath.Clean(p.pngPath)
	}

	if p.doNotify {
		if err := cmd.dispatchNotify(ctx, p.cfgPath, p.channel, "", false, edition, io.Discard); err != nil {
			return err
		}
		rep.Notified = true
	}

	return writeJSON(out, rep)
}

func privateState(path string) error {
	if os.MkdirAll(path, 0700) != nil {
		return errors.New("无法创建状态目录")
	}
	info, err := os.Lstat(path)
	if err != nil || !info.IsDir() || info.Mode().Perm()&0077 != 0 {
		return errors.New("请使用仅当前用户可访问的私有状态目录")
	}
	return nil
}

func readJSON(in io.Reader, v any) error {
	const maxBytes = 4 << 20
	raw, err := io.ReadAll(io.LimitReader(in, maxBytes+1))
	if err != nil || len(raw) > maxBytes || json.Unmarshal(raw, v) != nil {
		return errors.New("请输入单个不超过 4 MiB 的有效 JSON 对象")
	}
	return nil
}

func writeJSON(out io.Writer, v any) error {
	enc := json.NewEncoder(out)
	enc.SetIndent("", "  ")
	if enc.Encode(v) != nil {
		return errors.New("无法输出 JSON")
	}
	return nil
}
