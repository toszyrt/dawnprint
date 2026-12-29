package source

import (
	"regexp"
	"strings"
	"time"
)

// Only for ordering the public index. No per-account requests or implicit
// endorsement of claims from any handle.
var radarAccounts = regexp.MustCompile(`(?i)^(openai|openaidevs|anthropicai|claudeai|claudedevs|googledeepmind|googleai|antigravity|xai|grok|bot|spacexsi|qwen|qwenlm|deepseek_ai|kimi_moonshot|minimax_ai|mistralai|opencode|thsottiaux|_mohansolo|officiallogank|elonmusk)$`)

// Social indexes are discovery channels. Never fetch post URLs from them.
const (
	radarIndex  = "https://prodclub.ai/radar/news"
	wechatIndex = "https://ai-bot.cn/daily-ai-news/"
	wechatRSS   = "https://yunyingai.net/news/rss.xml"
	miniMaxBlog = "https://www.minimax.cn/blog"
)

var discoverySources = []newsSource{
	{"MiniMax", miniMaxBlog},
	{"ProdClub · X", radarIndex},
	{"樱桃 AI · 公众号", wechatRSS},
	{"AI 工具集 · 公众号", wechatIndex},
}

// Only these subscriptions are fetched here. RSS item links are metadata.
var newsSources = []newsSource{
	{"OpenAI", "https://openai.com/news/rss.xml"},
	{"Google DeepMind", "https://deepmind.google/blog/rss.xml"},
	{"Hugging Face", "https://huggingface.co/blog/feed.xml"},
	{"量子位", "https://www.qbitai.com/feed"},
	{"AWS Machine Learning", "https://aws.amazon.com/blogs/machine-learning/feed/"},
	{"Cloudflare AI", "https://blog.cloudflare.com/tag/ai/rss/"},
	{"PyTorch", "https://pytorch.org/blog/feed/"},
	{"Apple Machine Learning Research", "https://machinelearning.apple.com/rss.xml"},
	{"arXiv cs.AI", "https://rss.arxiv.org/rss/cs.AI"},
	{"TechCrunch AI", "https://techcrunch.com/category/artificial-intelligence/feed/"},
	{"The Verge AI", "https://www.theverge.com/rss/ai-artificial-intelligence/index.xml"},
	{"MIT Technology Review", "https://www.technologyreview.com/topic/artificial-intelligence/feed/"},

	// Official updates and independent reporting on product announcements.
	{"Grok Bot", "https://grok.com/product/bot/changelog/rss.xml"},
	{"Tesla North · Grok", "https://teslanorth.com/tag/grok/feed/"},
	{"9to5Mac · Grok", "https://9to5mac.com/?s=Grok&feed=rss2"},
	{"TestingCatalog", "https://www.testingcatalog.com/rss/"},

	// Model providers and product updates.
	{"Claude Platform", "https://platform.claude.com/docs/en/release-notes/feed.xml"},
	{"Claude Changelog", "https://claude.com/changelog/rss.xml"},
	{"Mistral AI", "https://mistral.ai/news/rss"},
	{"Google DeepMind · The Keyword", "https://blog.google/innovation-and-ai/models-and-research/google-deepmind/rss/"},
	{"Google AI", "https://blog.google/innovation-and-ai/technology/ai/rss/"},
	{"Together AI", "https://www.together.ai/blog/rss.xml"},
	{"ElevenLabs", "https://elevenlabs.io/blog/rss.xml"},
	{"Cursor", "https://cursor.com/changelog/rss.xml"},
	{"Model Context Protocol", "https://blog.modelcontextprotocol.io/index.xml"},
	{"NVIDIA Generative AI", "https://blogs.nvidia.com/blog/category/generative-ai/feed/"},
	{"NVIDIA Technical Blog", "https://developer.nvidia.com/blog/feed/"},

	// Research groups and technical publications.
	{"Google Research", "https://research.google/blog/rss/"},
	{"Microsoft Research", "https://www.microsoft.com/en-us/research/blog/feed/"},
	{"MIT News AI", "https://news.mit.edu/rss/topic/artificial-intelligence2"},
	{"Berkeley AI Research", "https://bair.berkeley.edu/blog/feed.xml"},
	{"AI Alignment Forum", "https://www.alignmentforum.org/feed.xml"},
	{"fast.ai", "https://www.fast.ai/index.xml"},
	{"Sebastian Raschka", "https://sebastianraschka.com/rss_feed.xml"},

	// AI reporting, commentary and hands-on reviews.
	{"人人都是产品经理 AI", "https://www.woshipm.com/ai/feed"},
	{"AI 超元域", "https://www.aivi.fyi/feed.xml"},
	{"The Decoder", "https://the-decoder.com/feed/"},
	{"Ars Technica AI", "https://arstechnica.com/ai/feed/"},
	{"Interconnects", "https://www.interconnects.ai/feed"},
	{"Latent Space", "https://latent.space/feed"},
	{"Simon Willison AI", "https://simonwillison.net/tags/ai.atom"},

	// Official GitHub releases.
	{"Claude Code", "https://github.com/anthropics/claude-code/releases.atom"},
	{"Claude Agent SDK", "https://github.com/anthropics/claude-agent-sdk-python/releases.atom"},
	{"Anthropic Python SDK", "https://github.com/anthropics/anthropic-sdk-python/releases.atom"},
	{"Mistral Vibe", "https://github.com/mistralai/mistral-vibe/releases.atom"},
	{"Mistral Python SDK", "https://github.com/mistralai/client-python/releases.atom"},
	{"OpenAI Codex", "https://github.com/openai/codex/releases.atom"},
	{"OpenAI Python SDK", "https://github.com/openai/openai-python/releases.atom"},
	{"OpenAI Agents SDK", "https://github.com/openai/openai-agents-python/releases.atom"},
	{"Gemini CLI", "https://github.com/google-gemini/gemini-cli/releases.atom"},
	{"Google Gen AI SDK", "https://github.com/googleapis/python-genai/releases.atom"},
	{"Qwen Code", "https://github.com/QwenLM/qwen-code/releases.atom"},
	{"ModelScope SWIFT", "https://github.com/modelscope/ms-swift/releases.atom"},
	{"Hugging Face Transformers", "https://github.com/huggingface/transformers/releases.atom"},
	{"Ollama", "https://github.com/ollama/ollama/releases.atom"},
	{"vLLM", "https://github.com/vllm-project/vllm/releases.atom"},
	{"SGLang", "https://github.com/sgl-project/sglang/releases.atom"},
	{"LangChain", "https://github.com/langchain-ai/langchain/releases.atom"},
	{"LangGraph", "https://github.com/langchain-ai/langgraph/releases.atom"},
	{"MCP Python SDK", "https://github.com/modelcontextprotocol/python-sdk/releases.atom"},
	{"Apple MLX", "https://github.com/ml-explore/mlx/releases.atom"},
}

// These official indexes supply calendar dates only. At the morning cutoff
// take the previous calendar day once, avoiding a rolling two-day overlap.
const (
	kimiIndex      = "https://www.kimi.com/blog/"
	anthropicIndex = "https://www.anthropic.com/research"
	metrIndex      = "https://metr.org/"
)

var officialIndexes = []newsSource{
	{"Kimi", kimiIndex},
	{"Anthropic Research", anthropicIndex},
	{"METR", metrIndex},
}

// Feed defines a user-supplied RSS/Atom source.
type Feed struct {
	Name string
	URL  string
}

// Options customizes source selection, schedule cutoff, and optional proxy fallback.
type Options struct {
	IncludeBuiltinOfficial   bool
	IncludeThirdPartyIndexes bool
	ExtraRSS                 []Feed
	Disable                  []string
	ProxyURL                 string
	Location                 *time.Location
	CutoffHour               int
}

// DefaultOptions preserves the classic built-in catalog and 07:00 Shanghai cutoff.
func DefaultOptions() Options {
	return Options{
		IncludeBuiltinOfficial:   true,
		IncludeThirdPartyIndexes: true,
		Location:                 shanghai,
		CutoffHour:               7,
	}
}

func buildCatalog(opts Options) []newsSource {
	disabled := make(map[string]bool, len(opts.Disable))
	for _, name := range opts.Disable {
		disabled[strings.ToLower(strings.TrimSpace(name))] = true
	}
	var out []newsSource
	seen := map[string]bool{}
	add := func(list []newsSource) {
		for _, s := range list {
			key := strings.ToLower(strings.TrimSpace(s.name))
			if disabled[key] || seen[key] {
				continue
			}
			seen[key] = true
			out = append(out, s)
		}
	}
	if opts.IncludeBuiltinOfficial {
		add(officialIndexes)
	}
	if opts.IncludeThirdPartyIndexes {
		add(discoverySources)
	}
	if opts.IncludeBuiltinOfficial {
		add(newsSources)
	}
	for _, extra := range opts.ExtraRSS {
		if strings.TrimSpace(extra.Name) == "" || strings.TrimSpace(extra.URL) == "" {
			continue
		}
		add([]newsSource{{name: strings.TrimSpace(extra.Name), feed: strings.TrimSpace(extra.URL)}})
	}
	return out
}
