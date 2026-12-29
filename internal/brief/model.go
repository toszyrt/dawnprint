package brief

import (
	"bytes"
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
)

//go:embed editor.zh-CN.txt
var editorPrompt string

//go:embed editor-triage.zh-CN.txt
var triagePrompt string

//go:embed editor-deep.zh-CN.txt
var deepEditorPrompt string

// ArticleFetcher optionally retrieves clean full-article prose for Stage 2 deep mode.
type ArticleFetcher func(ctx context.Context, rawURL string) (string, error)

// ModelConfig requires an explicit chat completions URL and model name.
// Set DisableThinking only for providers supporting this extension.
type ModelConfig struct {
	Endpoint        string         `json:"endpoint"`
	Model           string         `json:"model"`
	APIKey          string         `json:"api_key"`
	Limit           int            `json:"limit"`
	DisableThinking bool           `json:"disable_thinking"`
	Mode            string         `json:"mode,omitempty"`
	Prompt          string         `json:"prompt,omitempty"`
	Categories      []string       `json:"categories,omitempty"`
	Title           string         `json:"title,omitempty"`
	Tagline         string         `json:"tagline,omitempty"`
	FetchArticle    ArticleFetcher `json:"-"`
	// OnUsage is called when the provider supplies token counts, even for a truncated reply.
	OnUsage func(inputTokens, outputTokens int) `json:"-"`
}

func validEndpoint(endpoint string) bool {
	u, err := url.Parse(endpoint)
	if err != nil || u.User != nil || u.Hostname() == "" || u.Fragment != "" {
		return false
	}
	return u.Scheme == "https" || u.Scheme == "http" &&
		(strings.EqualFold(u.Hostname(), "localhost") || net.ParseIP(u.Hostname()).IsLoopback())
}

func validateCandidatesForModel(items []Candidate) ([]map[string]any, error) {
	input := make([]map[string]any, len(items))
	for i, c := range items {
		if strings.TrimSpace(c.Title) == "" || strings.TrimSpace(c.Source) == "" || len(c.URL) > 1024 || !safeIssueLink(c.URL) {
			return nil, fmt.Errorf("invalid candidate %d", i+1)
		}
		input[i] = map[string]any{"id": i + 1, "source": c.Source, "title": c.Title, "summary": c.Summary}
	}
	return input, nil
}

func (cfg ModelConfig) effectiveCategories() []string {
	if len(cfg.Categories) >= 2 {
		return cfg.Categories
	}
	return categories
}

func callModel(ctx context.Context, cfg ModelConfig, systemPrompt, userContent string, maxTokens int, transport http.RoundTripper) (string, error) {
	params := map[string]any{
		"model":           cfg.Model,
		"max_tokens":      maxTokens,
		"temperature":     0.2,
		"response_format": map[string]string{"type": "json_object"},
		"messages": []map[string]string{
			{"role": "system", "content": systemPrompt},
			{"role": "user", "content": userContent},
		},
	}
	if cfg.DisableThinking {
		params["thinking"] = map[string]string{"type": "disabled"}
	}
	payload, err := json.Marshal(params)
	if err != nil {
		return "", errors.New("cannot encode model request")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, cfg.Endpoint, bytes.NewReader(payload))
	if err != nil {
		return "", errors.New("cannot create model request")
	}
	req.Header.Set("Content-Type", "application/json")
	if cfg.APIKey != "" {
		req.Header.Set("Authorization", "Bearer "+cfg.APIKey)
	}
	if transport == nil {
		transport = &http.Transport{DisableKeepAlives: true}
	}
	client := &http.Client{
		Transport: transport,
		Timeout:   165 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
	resp, err := client.Do(req)
	if err != nil {
		return "", errors.New("model request failed")
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("model HTTP %d", resp.StatusCode)
	}
	var result struct {
		Choices []struct {
			Reason  string `json:"finish_reason"`
			Message struct {
				Content string `json:"content"`
			} `json:"message"`
		} `json:"choices"`
		Usage *struct {
			Input  int `json:"prompt_tokens"`
			Output int `json:"completion_tokens"`
		} `json:"usage"`
	}
	const maxReply = 1 << 20
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxReply+1))
	if err != nil || len(body) > maxReply || json.Unmarshal(body, &result) != nil {
		return "", errors.New("invalid model response body")
	}
	if result.Usage != nil && cfg.OnUsage != nil {
		cfg.OnUsage(result.Usage.Input, result.Usage.Output)
	}
	if len(result.Choices) != 1 || result.Choices[0].Reason != "stop" {
		return "", errors.New("incomplete model response")
	}
	return result.Choices[0].Message.Content, nil
}

// Generate submits one chat completions request in brief mode, or delegates to
// GenerateDeep when cfg.Mode == "deep". No endpoint is implied, redirects are
// never followed, and the model cannot supply article URLs.
func Generate(ctx context.Context, cfg ModelConfig, date string, items []Candidate, transport http.RoundTripper) (Edition, error) {
	if strings.EqualFold(strings.TrimSpace(cfg.Mode), "deep") {
		return GenerateDeep(ctx, cfg, date, items, transport)
	}
	if !validEndpoint(cfg.Endpoint) || strings.TrimSpace(cfg.Model) == "" {
		return Edition{}, errors.New("invalid model endpoint or name")
	}
	limit := cfg.Limit
	if limit == 0 {
		limit = MaxEditionArticles
	}
	if !validDay(date) || len(items) < 5 || len(items) > maxCandidates || limit < 20 || limit > MaxEditionArticles {
		return Edition{}, errors.New("invalid editorial limits or date")
	}
	input, err := validateCandidatesForModel(items)
	if err != nil {
		return Edition{}, err
	}
	raw, err := json.Marshal(input)
	if err != nil || len(raw) > maxCandidates*4096 {
		return Edition{}, errors.New("invalid candidate size")
	}
	cats := cfg.effectiveCategories()
	tpl := editorPrompt
	if strings.TrimSpace(cfg.Prompt) != "" {
		tpl = cfg.Prompt
	}
	prompt := strings.NewReplacer(
		"{{limit}}", strconv.Itoa(limit),
		"{{categories}}", strings.Join(cats[1:], "、"),
	).Replace(strings.TrimSpace(tpl))

	content, err := callModel(ctx, cfg, prompt, string(raw), 12288, transport)
	if err != nil {
		return Edition{}, err
	}
	edition, err := ComposeWithCategories(date, items, content, limit, cats)
	if err != nil {
		return Edition{}, err
	}
	applyEditionMeta(&edition, cfg)
	return edition, nil
}

// GenerateDeep runs a two-stage editorial pipeline:
//  1. Triage & event clustering (groups multi-source candidates by event).
//  2. On-demand full-article fetch for selected items + deep structured synthesis
//     (overview, lead summary, body, key points, optional comparison tables, commentary).
func GenerateDeep(ctx context.Context, cfg ModelConfig, date string, items []Candidate, transport http.RoundTripper) (Edition, error) {
	if !validEndpoint(cfg.Endpoint) || strings.TrimSpace(cfg.Model) == "" {
		return Edition{}, errors.New("invalid model endpoint or name")
	}
	limit := cfg.Limit
	if limit == 0 {
		limit = 15
	}
	if !validDay(date) || len(items) < 5 || len(items) > maxCandidates || limit < 5 || limit > MaxEditionArticles {
		return Edition{}, errors.New("invalid editorial limits or date")
	}
	input, err := validateCandidatesForModel(items)
	if err != nil {
		return Edition{}, err
	}
	raw, err := json.Marshal(input)
	if err != nil || len(raw) > maxCandidates*4096 {
		return Edition{}, errors.New("invalid candidate size")
	}
	cats := cfg.effectiveCategories()

	// Stage 1: Triage and cluster candidates by event.
	stage1Prompt := strings.NewReplacer(
		"{{limit}}", strconv.Itoa(limit),
		"{{categories}}", strings.Join(cats[1:], "、"),
	).Replace(strings.TrimSpace(triagePrompt))
	triageReply, err := callModel(ctx, cfg, stage1Prompt, string(raw), 4096, transport)
	if err != nil {
		return Edition{}, err
	}
	var triage struct {
		Events []struct {
			IDs      []int  `json:"ids"`
			Category string `json:"category"`
			Topic    string `json:"topic"`
		} `json:"events"`
	}
	if json.Unmarshal(stripJSONFence(triageReply), &triage) != nil || len(triage.Events) < 5 {
		return Edition{}, errors.New("insufficient triaged events")
	}

	type clusteredEvent struct {
		IDs      []int
		Category string
		Topic    string
	}
	var events []clusteredEvent
	uniqueIDs := map[int]bool{}
	for _, ev := range triage.Events {
		if len(events) >= limit {
			break
		}
		if !slices.Contains(cats, ev.Category) {
			ev.Category = cats[len(cats)-1]
		}
		var validIDs []int
		for _, id := range ev.IDs {
			if id >= 1 && id <= len(items) && !uniqueIDs[id] {
				uniqueIDs[id] = true
				validIDs = append(validIDs, id)
				if len(validIDs) >= 4 {
					break
				}
			}
		}
		if len(validIDs) == 0 {
			continue
		}
		events = append(events, clusteredEvent{IDs: validIDs, Category: ev.Category, Topic: strings.TrimSpace(ev.Topic)})
	}
	if len(events) < 5 {
		return Edition{}, errors.New("insufficient valid triaged events")
	}

	// Stage 2a: Concurrently fetch full-article text for selected candidate IDs when enabled.
	excerpts := make(map[int]string)
	if cfg.FetchArticle != nil {
		var mu sync.Mutex
		var wg sync.WaitGroup
		slots := make(chan struct{}, 6)
		for id := range uniqueIDs {
			c := items[id-1]
			if IsWeChatURL(c.URL) || IsXPostURL(c.URL) {
				continue
			}
			select {
			case <-ctx.Done():
				return Edition{}, ctx.Err()
			case slots <- struct{}{}:
			}
			wg.Go(func() {
				defer func() { <-slots }()
				if text, err := cfg.FetchArticle(ctx, c.URL); err == nil && strings.TrimSpace(text) != "" {
					mu.Lock()
					excerpts[id] = text
					mu.Unlock()
				}
			})
		}
		wg.Wait()
	}

	// Stage 2b: Build structured dossier without exposing raw URLs to the model.
	type sourceMaterial struct {
		ID      int    `json:"id"`
		Source  string `json:"source"`
		Title   string `json:"title"`
		Summary string `json:"summary"`
		Excerpt string `json:"excerpt,omitempty"`
	}
	type eventDossier struct {
		Category  string           `json:"category"`
		Topic     string           `json:"topic,omitempty"`
		Materials []sourceMaterial `json:"materials"`
	}
	dossier := make([]eventDossier, 0, len(events))
	for _, ev := range events {
		mats := make([]sourceMaterial, 0, len(ev.IDs))
		for _, id := range ev.IDs {
			c := items[id-1]
			mats = append(mats, sourceMaterial{
				ID:      id,
				Source:  c.Source,
				Title:   c.Title,
				Summary: c.Summary,
				Excerpt: excerpts[id],
			})
		}
		dossier = append(dossier, eventDossier{Category: ev.Category, Topic: ev.Topic, Materials: mats})
	}
	dossierRaw, err := json.Marshal(dossier)
	if err != nil {
		return Edition{}, errors.New("cannot encode event dossier")
	}
	tpl := deepEditorPrompt
	if strings.TrimSpace(cfg.Prompt) != "" {
		tpl = cfg.Prompt
	}
	stage2Prompt := strings.NewReplacer(
		"{{limit}}", strconv.Itoa(limit),
		"{{categories}}", strings.Join(cats[1:], "、"),
	).Replace(strings.TrimSpace(tpl))

	deepReply, err := callModel(ctx, cfg, stage2Prompt, string(dossierRaw), 16384, transport)
	if err != nil {
		return Edition{}, err
	}
	edition, err := ComposeDeep(date, items, excerpts, deepReply, limit, cats)
	if err != nil {
		return Edition{}, err
	}
	applyEditionMeta(&edition, cfg)
	return edition, nil
}

func applyEditionMeta(e *Edition, cfg ModelConfig) {
	if t := strings.TrimSpace(cfg.Title); t != "" && plainText(t, 80) && !strings.Contains(t, "\n") {
		e.Title = t
	}
	if tag := strings.TrimSpace(cfg.Tagline); tag != "" && plainText(tag, 160) && !strings.Contains(tag, "\n") {
		e.Tagline = tag
	}
}
