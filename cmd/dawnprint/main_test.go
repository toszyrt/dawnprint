package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/toszyrt/dawnprint/internal/brief"
	"github.com/toszyrt/dawnprint/internal/notify"
	"github.com/toszyrt/dawnprint/internal/render"
	"github.com/toszyrt/dawnprint/internal/source"
)

func example(t *testing.T) []byte {
	t.Helper()
	raw, err := os.ReadFile("../../examples/demo.json")
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func TestOfflineDemoAndRender(t *testing.T) {
	raw := example(t)
	t.Chdir("../..")
	var cmd commands // no model, collector, credentials or history
	var out bytes.Buffer
	if err := cmd.run(t.Context(), []string{"demo", "-format", "json"}, nil, &out); err != nil {
		t.Fatal(err)
	}
	var issue brief.Edition
	if err := json.Unmarshal(out.Bytes(), &issue); err != nil || issue.Validate() != nil ||
		!strings.Contains(out.String(), `"articles":`) || strings.Contains(out.String(), `"candidates":`) {
		t.Fatal("demo did not emit an edition")
	}
	png := []byte("\x89PNG\r\n\x1a\n\x00")
	cmd.render = func(_ context.Context, w io.Writer, e brief.Edition) error {
		if e.Date != issue.Date || !reflect.DeepEqual(e.Articles, issue.Articles) {
			t.Fatal("renderer did not receive the complete edition")
		}
		_, err := w.Write(png)
		return err
	}
	for _, tc := range []struct {
		args []string
		in   []byte
	}{
		{[]string{"demo"}, nil},
		{[]string{"demo", "-input", "-", "-format", "png"}, raw},
		{[]string{"render"}, out.Bytes()},
	} {
		var got bytes.Buffer
		if err := cmd.run(t.Context(), tc.args, bytes.NewReader(tc.in), &got); err != nil || !bytes.Equal(got.Bytes(), png) {
			t.Fatalf("%v should write exactly one unmodified PNG: %v", tc.args, err)
		}
	}

	// Verify new Juya sample and multi-format outputs offline.
	for _, tc := range []struct {
		args []string
		want string
	}{
		{[]string{"demo", "-sample", "juya", "-format", "markdown"}, "## 概览"},
		{[]string{"demo", "-sample", "juya", "-format", "wechat"}, "参考链接"},
		{[]string{"demo", "-sample", "juya", "-format", "html"}, "今日目录"},
		{[]string{"demo", "-sample", "juya", "-format", "html", "-theme", "swiss"}, "SWISS INDEX EDITION"},
		{[]string{"demo", "-sample", "juya", "-format", "html", "-theme", "obsidian"}, "NOCTURNE EDITION"},
	} {
		var got bytes.Buffer
		if err := cmd.run(t.Context(), tc.args, nil, &got); err != nil || !strings.Contains(got.String(), tc.want) {
			t.Fatalf("%v missing %q (err=%v)", tc.args, tc.want, err)
		}
	}

	for _, tc := range []struct {
		args []string
		want string
	}{
		{[]string{"render", "-format", "markdown"}, "# 晨印 AI 早报"},
		{[]string{"render", "-format", "wechat"}, "今日概览"},
		{[]string{"render", "-format", "html", "-theme", "tea"}, "今日目录"},
	} {
		var got bytes.Buffer
		if err := cmd.run(t.Context(), tc.args, bytes.NewReader(out.Bytes()), &got); err != nil || !strings.Contains(got.String(), tc.want) {
			t.Fatalf("%v missing %q (err=%v)", tc.args, tc.want, err)
		}
	}

	// Share cards HTML export
	cardsDir := t.TempDir()
	var cardOut bytes.Buffer
	if err := cmd.run(t.Context(), []string{"render", "-format", "cards", "-theme", "juya", "-out", cardsDir}, bytes.NewReader(out.Bytes()), &cardOut); err != nil {
		t.Fatalf("render cards failed: %v", err)
	}
	if _, err := os.Stat(filepath.Join(cardsDir, "00-overview.html")); err != nil {
		t.Fatalf("missing card output: %v", err)
	}

	for _, args := range [][]string{{"demo", "-format", "pdf"}, {"render", "-format", "json"}, {"render", "-format", "cards"}} {
		if err := cmd.run(t.Context(), args, bytes.NewReader(out.Bytes()), io.Discard); err == nil {
			t.Fatalf("accepted invalid format: %v", args)
		}
	}
}

func TestInitSiteAndNotifyCLI(t *testing.T) {
	t.Chdir("../..")
	var cmd commands

	var initOut bytes.Buffer
	if err := cmd.run(t.Context(), []string{"init"}, nil, &initOut); err != nil || !json.Valid(initOut.Bytes()) || !strings.Contains(initOut.String(), `"mode": "deep"`) {
		t.Fatalf("init failed: %v", err)
	}

	// Build static site from juya-demo.json
	inDir := t.TempDir()
	juyaRaw, err := os.ReadFile("examples/juya-demo.json")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(inDir, "2026-06-18.json"), juyaRaw, 0644); err != nil {
		t.Fatal(err)
	}
	siteOutDir := t.TempDir()
	var siteMsg bytes.Buffer
	if err := cmd.run(t.Context(), []string{"site", "-in", inDir, "-out", siteOutDir, "-base-url", "https://example.github.io/dawnprint"}, nil, &siteMsg); err != nil {
		t.Fatalf("site failed: %v", err)
	}
	for _, rel := range []string{"index.html", "rss.xml", "archive.json", "issues/2026-06-18.md", "issues/2026-06-18.wechat.html"} {
		if _, err := os.Stat(filepath.Join(siteOutDir, rel)); err != nil {
			t.Fatalf("missing %s: %v", rel, err)
		}
	}

	// Notify dry-run
	var notifyOut bytes.Buffer
	if err := cmd.run(t.Context(), []string{"notify", "-channel", "feishu", "-dry-run", "-site-url", "https://example.github.io/dawnprint"}, bytes.NewReader(juyaRaw), &notifyOut); err != nil {
		t.Fatalf("notify dry-run failed: %v", err)
	}
	if !json.Valid(notifyOut.Bytes()) || !strings.Contains(notifyOut.String(), `"msg_type": "interactive"`) {
		t.Fatalf("unexpected notify payload: %s", notifyOut.String())
	}

	// Notify real send redacts webhook errors
	cmd.getenv = func(k string) string {
		if k == "AI_BRIEF_NOTIFY_WEBHOOK" {
			return "https://hooks.example/secret-token"
		}
		return ""
	}
	cmd.sendNote = func(_ context.Context, opts notify.Options, _ brief.Edition, _ http.RoundTripper) error {
		if opts.WebhookURL != "https://hooks.example/secret-token" {
			t.Fatal("missing webhook URL from env")
		}
		return errors.New("secret-token")
	}
	if err := cmd.run(t.Context(), []string{"notify", "-channel", "feishu"}, bytes.NewReader(juyaRaw), io.Discard); err == nil || strings.Contains(err.Error(), "secret-token") {
		t.Fatalf("notify error leaked secret or succeeded: %v", err)
	}

	// Serve rejects non-loopback addresses
	if err := cmd.run(t.Context(), []string{"serve", "-addr", "0.0.0.0:8787"}, nil, io.Discard); err == nil {
		t.Fatal("serve accepted non-loopback address")
	}

	// Themes inspector
	var themesOut bytes.Buffer
	if err := cmd.run(t.Context(), []string{"themes", "-json"}, nil, &themesOut); err != nil || !json.Valid(themesOut.Bytes()) || !strings.Contains(themesOut.String(), `"swiss"`) {
		t.Fatalf("themes command failed: %v", err)
	}

	// Sources inspector
	var srcOut bytes.Buffer
	if err := cmd.run(t.Context(), []string{"sources", "-config", "configs/dawnprint.example.json", "-json"}, nil, &srcOut); err != nil || !json.Valid(srcOut.Bytes()) || strings.Contains(srcOut.String(), `"third-party-index"`) {
		t.Fatalf("sources inspection failed: %v", err)
	}

	// Illustrate dry-run
	var illOut bytes.Buffer
	if err := cmd.run(t.Context(), []string{"illustrate", "-dry-run", "-count", "2", "-style", "juya", "-public-base-url", "https://example.github.io/dawnprint/assets"}, bytes.NewReader(juyaRaw), &illOut); err != nil || !json.Valid(illOut.Bytes()) || !strings.Contains(illOut.String(), "2026-06-18-01.png") {
		t.Fatalf("illustrate dry-run failed: %v %s", err, illOut.String())
	}

	// One-shot run orchestrator from an existing edition
	runEdDir := filepath.Join(t.TempDir(), "editions")
	runSiteDir := filepath.Join(t.TempDir(), "dist")
	runCardsDir := filepath.Join(t.TempDir(), "cards")
	var runOut bytes.Buffer
	if err := cmd.run(t.Context(), []string{
		"run", "-config", "configs/dawnprint.example.json",
		"-from-edition", "examples/juya-demo.json",
		"-editions", runEdDir, "-site", runSiteDir, "-cards", runCardsDir,
	}, nil, &runOut); err != nil {
		t.Fatalf("run orchestrator failed: %v", err)
	}
	if !json.Valid(runOut.Bytes()) || !strings.Contains(runOut.String(), `"date": "2026-06-18"`) {
		t.Fatalf("unexpected run report: %s", runOut.String())
	}
	for _, path := range []string{
		filepath.Join(runEdDir, "2026-06-18.json"),
		filepath.Join(runEdDir, "2026-06-18.md"),
		filepath.Join(runEdDir, "2026-06-18.wechat.html"),
		filepath.Join(runSiteDir, "index.html"),
		filepath.Join(runSiteDir, "rss.xml"),
		filepath.Join(runSiteDir, "feed.json"),
		filepath.Join(runCardsDir, "00-overview.html"),
	} {
		if _, err := os.Stat(path); err != nil {
			t.Fatalf("run orchestrator missing %s: %v", path, err)
		}
	}
}

func TestPNGRequiresRedirection(t *testing.T) {
	cmd := commands{terminal: true}
	for _, name := range []string{"demo", "render"} {
		var out bytes.Buffer
		if err := cmd.run(t.Context(), []string{name}, nil, &out); err == nil || !strings.Contains(err.Error(), "> brief.png") || out.Len() != 0 {
			t.Fatalf("%s should refuse binary terminal output before reading input: %v", name, err)
		}
		if err := cmd.run(t.Context(), []string{name, "--help"}, nil, &out); err != nil || !strings.Contains(out.String(), "dawnprint "+name) {
			t.Fatalf("missing help for %s: %v", name, err)
		}
	}
	var out bytes.Buffer
	if err := cmd.run(t.Context(), []string{"demo", "-input", "-", "-format", "json"}, bytes.NewReader(example(t)), &out); err != nil || !json.Valid(out.Bytes()) {
		t.Fatalf("terminal JSON should still work: %v", err)
	}
}

func TestWarmOffline(t *testing.T) {
	t.Chdir(t.TempDir())
	for _, tc := range []struct {
		args  []string
		state string
		retry bool
	}{
		{[]string{"warm"}, ".ai-brief", false},
		{[]string{"warm", "-retry", "-state", "private"}, "private", true},
	} {
		calls := 0
		// Leave model, credentials and regular collection unavailable.
		cmd := commands{warm: func(_ context.Context, state string, now time.Time, retry bool) error {
			calls++
			info, err := os.Stat(state)
			if state != tc.state || retry != tc.retry || now.IsZero() || err != nil || info.Mode().Perm() != 0700 {
				t.Fatalf("incorrect warm inputs for %v", tc.args)
			}
			return nil
		}}
		var out bytes.Buffer
		if err := cmd.run(t.Context(), tc.args, nil, &out); err != nil || calls != 1 || out.Len() != 0 {
			t.Fatalf("warm %v: %v, calls=%d", tc.args, err, calls)
		}
	}
	cmd := commands{warm: func(context.Context, string, time.Time, bool) error {
		return errors.New("private-value")
	}}
	if err := cmd.run(t.Context(), []string{"warm"}, nil, io.Discard); err == nil || strings.Contains(err.Error(), "private-value") {
		t.Fatal("warm failure lost or leaked details")
	}
}

func TestCollectGenerateAndStats(t *testing.T) {
	var sample batch
	if err := json.Unmarshal(example(t), &sample); err != nil {
		t.Fatal(err)
	}
	sample.Date = time.Now().UTC().Format(time.DateOnly)
	t.Chdir(t.TempDir())
	cmd := commands{collect: func(_ context.Context, state string, now time.Time) (string, []brief.Candidate, error) {
		info, err := os.Stat(state)
		if state != ".ai-brief" || err != nil || info.Mode().Perm() != 0700 || now.IsZero() {
			t.Fatal("missing private state")
		}
		return sample.Date, sample.Candidates, nil
	}}
	var in, out bytes.Buffer
	if err := cmd.run(t.Context(), []string{"collect"}, nil, &in); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(in.String(), `"items"`) || !strings.Contains(in.String(), `"candidates"`) || !strings.Contains(in.String(), `"source"`) {
		t.Fatal("unexpected collect payload")
	}
	cmd.getenv = func(k string) string {
		return map[string]string{"AI_BRIEF_ENDPOINT": "https://model.example/api", "AI_BRIEF_MODEL": "demo", "AI_BRIEF_API_KEY": "private-value"}[k]
	}
	cmd.generate = func(_ context.Context, cfg brief.ModelConfig, date string, items []brief.Candidate, _ http.RoundTripper) (brief.Edition, error) {
		if cfg.Endpoint != "https://model.example/api" || cfg.Model != "demo" || cfg.APIKey != "private-value" || cfg.Limit != 30 ||
			date != sample.Date || len(items) != len(sample.Candidates) {
			t.Fatal("incorrect generation inputs")
		}
		return brief.Compose(date, items, `{"items":`+string(sample.Items)+"}", cfg.Limit)
	}
	cmd.record = source.RecordLocal
	cmd.renderThm = render.RenderPNGWithTheme
	if err := cmd.run(t.Context(), []string{"generate", "-state", "private"}, &in, &out); err != nil {
		t.Fatal(err)
	}
	var result brief.Edition
	if json.Unmarshal(out.Bytes(), &result) != nil || result.Validate() != nil || result.Date != sample.Date ||
		!strings.Contains(out.String(), `"articles"`) || strings.Contains(out.String(), "private-value") {
		t.Fatal("unexpected generated edition")
	}
	out.Reset()
	if err := cmd.run(t.Context(), []string{"stats", "-state", "private"}, nil, &out); err != nil ||
		!strings.Contains(out.String(), "近 7 天") || !strings.Contains(out.String(), result.Articles[0].Publisher) {
		t.Fatalf("stats: %v, %s", err, out.String())
	}
}

func TestHelpAndValidationAreOffline(t *testing.T) {
	var cmd commands
	for _, sub := range []string{"init", "demo", "themes", "sources", "warm", "generate", "illustrate", "collect", "render", "site", "serve", "notify", "run", "stats"} {
		for _, args := range [][]string{{sub, "--help"}, {"help", sub}, {sub, "help"}} {
			var out bytes.Buffer
			if err := cmd.run(t.Context(), args, nil, &out); err != nil || !strings.Contains(out.String(), "dawnprint "+sub) {
				t.Fatalf("help %v: %v", args, err)
			}
		}
	}
	private := filepath.Join(t.TempDir(), "private")
	for _, args := range [][]string{{"warm", "-retry=private-value"}, {"stats", "-days", "0"}, {"stats", "-days", "15"}, {"render", "-format", "json"}, {"generate", "--private-value"}, {"demo", "-input", private}, {"generate", "-state", private}} {
		err := cmd.run(t.Context(), args, strings.NewReader("{}{}"), io.Discard)
		if err == nil || strings.Contains(err.Error(), "private-value") {
			t.Fatalf("invalid arguments accepted or leaked: %v", args)
		}
	}
	if _, err := os.Stat(private); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("unexpected state directory")
	}
}

func TestGenerateProtectsCredentialsAndKeepsPaidResult(t *testing.T) {
	var sample batch
	if err := json.Unmarshal(example(t), &sample); err != nil {
		t.Fatal(err)
	}
	sample.Date = time.Now().UTC().Format(time.DateOnly)
	raw, err := json.Marshal(sample)
	if err != nil {
		t.Fatal(err)
	}
	state := t.TempDir()
	if err := os.Chmod(state, 0700); err != nil {
		t.Fatal(err)
	}
	cmd := commands{getenv: func(string) string { return "private-value" }}
	run := func(w io.Writer) error {
		return cmd.run(t.Context(), []string{"generate", "-state", state}, bytes.NewReader(raw), w)
	}
	failure := errors.New("private-value")
	var out bytes.Buffer
	cmd.generate = func(context.Context, brief.ModelConfig, string, []brief.Candidate, http.RoundTripper) (brief.Edition, error) {
		return brief.Edition{}, failure
	}
	if err := run(&out); err == nil || strings.Contains(err.Error(), "private-value") || out.Len() != 0 {
		t.Fatal("model failure was not isolated")
	}
	cmd.generate = func(_ context.Context, cfg brief.ModelConfig, date string, items []brief.Candidate, _ http.RoundTripper) (brief.Edition, error) {
		return brief.Compose(date, items, `{"items":`+string(sample.Items)+"}", cfg.Limit)
	}
	cmd.record = func(string, brief.Edition) error { return failure }
	if err := run(&out); err == nil || strings.Contains(err.Error(), "private-value") || !json.Valid(out.Bytes()) {
		t.Fatal("history failure lost the generated edition or leaked details")
	}
	if err := os.Chmod(state, 0755); err != nil {
		t.Fatal(err)
	}
	cmd.generate = nil
	if run(io.Discard) == nil {
		t.Fatal("public state path accepted")
	}
}
