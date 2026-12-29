package config

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/toszyrt/dawnprint/internal/brief"
)

// Config holds non-secret project configuration loaded from JSON.
// Credentials such as API keys and webhook tokens must come from environment variables.
type Config struct {
	Title      string          `json:"title,omitempty"`
	Tagline    string          `json:"tagline,omitempty"`
	Timezone   string          `json:"timezone,omitempty"`
	CutoffHour *int            `json:"cutoff_hour,omitempty"`
	Sources    SourcesConfig   `json:"sources,omitempty"`
	Model      ModelSettings   `json:"model,omitempty"`
	Editorial  EditorialConfig `json:"editorial,omitempty"`
	Site       SiteConfig      `json:"site,omitempty"`
	Notify     NotifyConfig    `json:"notify,omitempty"`
}

type RSSFeed struct {
	Name string `json:"name"`
	URL  string `json:"url"`
}

type SourcesConfig struct {
	IncludeBuiltinOfficial   *bool     `json:"include_builtin_official,omitempty"`
	IncludeThirdPartyIndexes *bool     `json:"include_third_party_indexes,omitempty"`
	ExtraRSS                 []RSSFeed `json:"extra_rss,omitempty"`
	Disable                  []string  `json:"disable,omitempty"`
	Proxy                    string    `json:"proxy,omitempty"`
}

type ModelSettings struct {
	Endpoint        string `json:"endpoint,omitempty"`
	Model           string `json:"model,omitempty"`
	Mode            string `json:"mode,omitempty"`
	Limit           int    `json:"limit,omitempty"`
	DisableThinking bool   `json:"disable_thinking,omitempty"`
	PromptFile      string `json:"prompt_file,omitempty"`
	FetchFullText   *bool  `json:"fetch_full_text,omitempty"`
}

type EditorialConfig struct {
	Categories []string `json:"categories,omitempty"`
}

type SiteConfig struct {
	BaseURL      string `json:"base_url,omitempty"`
	Description  string `json:"description,omitempty"`
	DefaultTheme string `json:"default_theme,omitempty"`
}

type NotifyConfig struct {
	Channel string `json:"channel,omitempty"`
	SiteURL string `json:"site_url,omitempty"`
}

func BoolPtr(v bool) *bool { return &v }
func IntPtr(v int) *int    { return &v }

// Default returns the standard built-in configuration.
func Default() Config {
	return Config{
		Title:      "晨印 AI 早报",
		Tagline:    "聚焦大模型、开发生态与前沿产品动态",
		Timezone:   "Asia/Shanghai",
		CutoffHour: IntPtr(7),
		Sources: SourcesConfig{
			IncludeBuiltinOfficial:   BoolPtr(true),
			IncludeThirdPartyIndexes: BoolPtr(true),
		},
		Model: ModelSettings{
			Mode:          "brief",
			Limit:         brief.MaxEditionArticles,
			FetchFullText: BoolPtr(true),
		},
		Editorial: EditorialConfig{
			Categories: brief.DefaultCategories(),
		},
		Site: SiteConfig{
			Description:  "开源 AI 早报与多端归档站",
			DefaultTheme: "tea",
		},
	}
}

// Example returns a clean starter config suitable for open-source users (`dawnprint init`).
func Example() Config {
	cfg := Default()
	cfg.Sources.IncludeThirdPartyIndexes = BoolPtr(false)
	cfg.Sources.ExtraRSS = []RSSFeed{
		{Name: "OpenAI Engineering", URL: "https://openai.com/news/rss.xml"},
	}
	cfg.Sources.Disable = []string{"arXiv cs.AI"}
	cfg.Model.Mode = "deep"
	cfg.Model.Limit = 15
	cfg.Site.BaseURL = "https://your-name.github.io/dawnprint"
	cfg.Notify.Channel = "feishu"
	cfg.Notify.SiteURL = cfg.Site.BaseURL
	return cfg
}

// Load reads and validates a JSON configuration file, filling omitted values with defaults.
func Load(path string) (Config, error) {
	if strings.TrimSpace(path) == "" {
		return Default(), nil
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return Config{}, err
	}
	return Parse(raw)
}

// Parse decodes JSON bytes into a validated Config with defaults applied.
func Parse(raw []byte) (Config, error) {
	var cfg Config
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&cfg); err != nil {
		return Config{}, fmt.Errorf("invalid config JSON: %w", err)
	}
	var trailing any
	if dec.Decode(&trailing) == nil {
		return Config{}, errors.New("config must contain a single JSON object")
	}
	cfg.applyDefaults()
	if err := cfg.Validate(); err != nil {
		return Config{}, err
	}
	return cfg, nil
}

func (c *Config) applyDefaults() {
	def := Default()
	if strings.TrimSpace(c.Title) == "" {
		c.Title = def.Title
	}
	if strings.TrimSpace(c.Tagline) == "" {
		c.Tagline = def.Tagline
	}
	if strings.TrimSpace(c.Timezone) == "" {
		c.Timezone = def.Timezone
	}
	if c.CutoffHour == nil {
		c.CutoffHour = IntPtr(*def.CutoffHour)
	}
	if c.Sources.IncludeBuiltinOfficial == nil {
		c.Sources.IncludeBuiltinOfficial = BoolPtr(true)
	}
	if c.Sources.IncludeThirdPartyIndexes == nil {
		c.Sources.IncludeThirdPartyIndexes = BoolPtr(true)
	}
	if strings.TrimSpace(c.Model.Mode) == "" {
		c.Model.Mode = def.Model.Mode
	}
	if c.Model.Limit == 0 {
		if c.Model.Mode == "deep" {
			c.Model.Limit = 15
		} else {
			c.Model.Limit = brief.MaxEditionArticles
		}
	}
	if c.Model.FetchFullText == nil {
		c.Model.FetchFullText = BoolPtr(true)
	}
	if len(c.Editorial.Categories) == 0 {
		c.Editorial.Categories = def.Editorial.Categories
	}
	if strings.TrimSpace(c.Site.Description) == "" {
		c.Site.Description = def.Site.Description
	}
	if strings.TrimSpace(c.Site.DefaultTheme) == "" {
		c.Site.DefaultTheme = def.Site.DefaultTheme
	}
}

// Location resolves the configured timezone, falling back to fixed UTC+8 for Asia/Shanghai
// when system tzdata is unavailable in minimal containers.
func (c Config) Location() (*time.Location, error) {
	tz := strings.TrimSpace(c.Timezone)
	if tz == "" || tz == "Asia/Shanghai" {
		if loc, err := time.LoadLocation("Asia/Shanghai"); err == nil {
			return loc, nil
		}
		return brief.Shanghai, nil
	}
	if tz == "UTC" {
		return time.UTC, nil
	}
	return time.LoadLocation(tz)
}

func (c Config) Cutoff() int {
	if c.CutoffHour == nil {
		return 7
	}
	return *c.CutoffHour
}

func (c Config) UseBuiltinOfficial() bool {
	return c.Sources.IncludeBuiltinOfficial == nil || *c.Sources.IncludeBuiltinOfficial
}

func (c Config) UseThirdPartyIndexes() bool {
	return c.Sources.IncludeThirdPartyIndexes == nil || *c.Sources.IncludeThirdPartyIndexes
}

func (c Config) UseFullText() bool {
	return c.Model.FetchFullText == nil || *c.Model.FetchFullText
}

func (c Config) Validate() error {
	if _, err := c.Location(); err != nil {
		return fmt.Errorf("invalid timezone %q", c.Timezone)
	}
	if h := c.Cutoff(); h < 0 || h > 23 {
		return fmt.Errorf("cutoff_hour must be between 0 and 23")
	}
	if c.Model.Mode != "brief" && c.Model.Mode != "deep" {
		return fmt.Errorf("model.mode must be brief or deep")
	}
	if c.Model.Limit < 5 || c.Model.Limit > brief.MaxEditionArticles {
		return fmt.Errorf("model.limit must be between 5 and %d", brief.MaxEditionArticles)
	}
	if strings.TrimSpace(c.Site.DefaultTheme) == "" || strings.ContainsAny(c.Site.DefaultTheme, "\r\n") {
		return fmt.Errorf("site.default_theme must be a valid theme name or directory")
	}
	if c.Notify.Channel != "" && !slices.Contains([]string{"feishu", "dingtalk", "telegram", "webhook"}, c.Notify.Channel) {
		return fmt.Errorf("notify.channel must be feishu, dingtalk, telegram, or webhook")
	}
	for i, f := range c.Sources.ExtraRSS {
		if strings.TrimSpace(f.Name) == "" || !brief.SafeIssueLink(f.URL) {
			return fmt.Errorf("sources.extra_rss[%d] requires a name and safe HTTPS URL", i)
		}
	}
	if len(c.Editorial.Categories) < 2 {
		return errors.New("editorial.categories requires at least 2 categories (lead + body)")
	}
	seenCat := map[string]bool{}
	for _, cat := range c.Editorial.Categories {
		cat = strings.TrimSpace(cat)
		if cat == "" || seenCat[cat] {
			return errors.New("editorial.categories must contain unique non-empty names")
		}
		seenCat[cat] = true
	}
	return nil
}

// MarshalPretty serializes a config cleanly for `dawnprint init`.
func (c Config) MarshalPretty() ([]byte, error) {
	b, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		return nil, err
	}
	return append(b, '\n'), nil
}
