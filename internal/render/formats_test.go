package render

import (
	"encoding/json"
	"encoding/xml"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/toszyrt/dawnprint/internal/brief"
)

func richDemoEdition(t *testing.T) Edition {
	t.Helper()
	e := readingDemo(t)
	e.Title = "晨印 AI 早报"
	e.Tagline = "高信息密度开源 AI 行业速递"
	e.Overview = []string{
		"砚池开放「听溪」离线语音识别权重",
		"栈桥代码助手支持按文件撤销改动",
		"松针评测揭示长文问答证据位置衰减",
		"禾页发布「连帙」跨页表格解析模型",
		"砚池公开「分声」说话人切分模型",
		"栈桥开源 120 个工具调用测试用例",
		"禾页校对台支持溯源扫描件明细行",
		"松针实测去重页眉对检索召回的影响",
	}
	e.Articles[0].Body = "砚池实验室正式公开「听溪」流式语音模型权重与推理代码，采用 640 毫秒音频分块，4 位量化仅占 460 MB，可在普通消费级设备离线运行。"
	e.Articles[0].KeyPoints = []string{"640ms 流式分块转写", "4 位量化体积 460 MB，支持本地离线"}
	e.Articles[0].Table = &brief.Table{
		Headers: []string{"指标", "规格"},
		Rows:    [][]string{{"分块延迟", "640 ms"}, {"量化体积", "460 MB"}},
	}
	e.Articles[0].Commentary = "离线低体积流式 ASR 降低了端侧语音助手和隐私会议场景的部署门槛。"
	e.Articles[0].Sources = []brief.SourceRef{{Publisher: "开源语音周刊", URL: "https://example.org/voice-weekly/tingxi"}}
	return e
}

func TestRenderMarkdownAndWeChat(t *testing.T) {
	e := richDemoEdition(t)

	md, err := RenderMarkdown(e)
	if err != nil {
		t.Fatal(err)
	}
	mdStr := string(md)
	for _, want := range []string{
		"# 晨印 AI 早报 2026-06-18",
		"## 概览",
		"`#1`",
		"## 砚池开放「听溪」权重，语音转写可离线运行 #1",
		"| 指标 | 规格 |",
		"| 量化体积 | 460 MB |",
		"**点评**：离线低体积",
		"[开源语音周刊](https://example.org/voice-weekly/tingxi)",
	} {
		if !strings.Contains(mdStr, want) {
			t.Fatalf("markdown missing %q", want)
		}
	}

	wx, err := RenderWeChat(e)
	if err != nil {
		t.Fatal(err)
	}
	wxStr := string(wx)
	for _, want := range []string{
		"style=",
		"今日概览",
		"#1",
		"640ms 流式分块转写",
		"460 MB",
		"编辑点评：",
		"参考链接",
		"https://example.org/yanchi/tingxi",
	} {
		if !strings.Contains(wxStr, want) {
			t.Fatalf("wechat html missing %q", want)
		}
	}
	if strings.Contains(wxStr, "<style") || strings.Contains(wxStr, "<script") {
		t.Fatal("wechat HTML must stay inline-styled without style/script tags")
	}
}

func TestRenderAllBuiltinThemesAndExternalThemeDir(t *testing.T) {
	e := richDemoEdition(t)
	all := ListThemes()
	if len(all) < 4 {
		t.Fatalf("expected at least 4 built-in themes, got %d", len(all))
	}
	for _, info := range all {
		page, err := RenderHTML(e, Theme(info.ID))
		if err != nil {
			t.Fatalf("RenderHTML(%s): %v", info.ID, err)
		}
		s := string(page)
		if !strings.Contains(s, e.Articles[0].Title) {
			t.Fatalf("theme %s missing lead title", info.ID)
		}
		if info.Mode != "newspaper" && !strings.Contains(s, "og:title") {
			t.Fatalf("theme %s missing OG meta tags", info.ID)
		}
		if _, err := RenderCoverCardHTML(e, Theme(info.ID)); err != nil {
			t.Fatalf("RenderCoverCardHTML(%s): %v", info.ID, err)
		}
		if _, err := RenderCardHTML(e, 0, Theme(info.ID)); err != nil {
			t.Fatalf("RenderCardHTML(%s): %v", info.ID, err)
		}
	}

	// Legacy aliases must keep resolving cleanly.
	for alias, wantID := range map[string]Theme{
		"juya":      ThemeTea,
		"blueprint": ThemeSwiss,
		"ink":       ThemeObsidian,
		"classic":   ThemeNewspaper,
	} {
		got, err := ParseTheme(alias)
		if err != nil || got != wantID {
			t.Fatalf("alias %q -> %q, %v (want %q)", alias, got, err, wantID)
		}
	}

	// External contributor theme directory works with zero Go edits.
	customDir := t.TempDir()
	if err := os.WriteFile(filepath.Join(customDir, "theme.json"), []byte(`{"id":"sakura","name":"樱花","description":"custom"}`), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(customDir, "page.html"), []byte(`<!doctype html><html><body><h1>{{.Title}}</h1><p>{{(index .Articles 0).Title}}</p></body></html>`), 0644); err != nil {
		t.Fatal(err)
	}
	customTheme, err := ParseTheme(customDir)
	if err != nil {
		t.Fatalf("ParseTheme(external dir): %v", err)
	}
	customPage, err := RenderHTML(e, customTheme)
	if err != nil || !strings.Contains(string(customPage), e.Articles[0].Title) {
		t.Fatalf("external theme render failed: %v", err)
	}

	cardsDir := t.TempDir()
	files, err := RenderCards(t.Context(), cardsDir, e, CardOptions{Theme: ThemeTea, PNG: false})
	if err != nil {
		t.Fatal(err)
	}
	if len(files) != len(e.Articles)+1 {
		t.Fatalf("expected %d card files, got %d", len(e.Articles)+1, len(files))
	}
	cover, err := os.ReadFile(filepath.Join(cardsDir, "00-overview.html"))
	if err != nil || !strings.Contains(string(cover), "今日目录") {
		t.Fatalf("invalid cover card: %v", err)
	}
}

func TestRenderRSSAndBuildSite(t *testing.T) {
	e1 := richDemoEdition(t)
	e2 := richDemoEdition(t)
	e2.Date = "2026-06-19"

	edDir := t.TempDir()
	for _, e := range []Edition{e1, e2} {
		raw, _ := json.Marshal(e)
		if err := os.WriteFile(filepath.Join(edDir, e.Date+".json"), raw, 0644); err != nil {
			t.Fatal(err)
		}
	}
	loaded, err := LoadEditionsDir(edDir)
	if err != nil || len(loaded) != 2 || loaded[0].Date != "2026-06-19" {
		t.Fatalf("LoadEditionsDir = %d, err = %v", len(loaded), err)
	}

	meta := SiteMeta{Title: "晨印 AI 早报", BaseURL: "https://example.github.io/dawnprint", DefaultTheme: ThemeJuya}
	rssBytes, err := RenderRSS(loaded, meta)
	if err != nil {
		t.Fatal(err)
	}
	var parsed struct {
		Channel struct {
			Title string `xml:"title"`
			Items []struct {
				Title string `xml:"title"`
				Link  string `xml:"link"`
			} `xml:"item"`
		} `xml:"channel"`
	}
	if err := xml.Unmarshal(rssBytes, &parsed); err != nil || len(parsed.Channel.Items) != 2 ||
		!strings.HasSuffix(parsed.Channel.Items[0].Link, "/issues/2026-06-19.html") {
		t.Fatalf("invalid RSS output: %v, %+v", err, parsed)
	}

	assetsDir := t.TempDir()
	if err := os.WriteFile(filepath.Join(assetsDir, "cover.png"), []byte("\x89PNG\r\n\x1a\n1234"), 0644); err != nil {
		t.Fatal(err)
	}
	meta.AssetsDir = assetsDir
	siteDir := t.TempDir()
	if err := BuildSite(loaded, siteDir, meta); err != nil {
		t.Fatal(err)
	}
	for _, rel := range []string{
		"index.html",
		"archive.json",
		"rss.xml",
		"feed.json",
		"assets/cover.png",
		"issues/2026-06-19.html",
		"issues/2026-06-19.paper.html",
		"issues/2026-06-19.md",
		"issues/2026-06-19.wechat.html",
		"issues/2026-06-19.json",
		"issues/2026-06-18.html",
	} {
		if _, err := os.Stat(filepath.Join(siteDir, rel)); err != nil {
			t.Fatalf("missing generated site artifact %s: %v", rel, err)
		}
	}
	feedRaw, err := os.ReadFile(filepath.Join(siteDir, "feed.json"))
	if err != nil || !json.Valid(feedRaw) || !strings.Contains(string(feedRaw), "https://jsonfeed.org/version/1.1") {
		t.Fatalf("invalid feed.json: %v", err)
	}
}

func TestCheckedInJuyaDemoValidatesAndRendersAllFormats(t *testing.T) {
	raw, err := os.ReadFile("../../examples/juya-demo.json")
	if err != nil {
		t.Fatal(err)
	}
	var e Edition
	if err := json.Unmarshal(raw, &e); err != nil {
		t.Fatal(err)
	}
	if err := e.Validate(); err != nil {
		t.Fatalf("juya-demo.json failed Validate(): %v", err)
	}
	if _, err := RenderMarkdown(e); err != nil {
		t.Fatalf("RenderMarkdown: %v", err)
	}
	if _, err := RenderWeChat(e); err != nil {
		t.Fatalf("RenderWeChat: %v", err)
	}
	for _, theme := range []Theme{ThemeNewspaper, ThemeJuya, ThemeBlueprint, ThemeInk} {
		if _, err := RenderHTML(e, theme); err != nil {
			t.Fatalf("RenderHTML(%s): %v", theme, err)
		}
	}
}

func TestCustomCategoriesRenderAcrossAllFormats(t *testing.T) {
	e := richDemoEdition(t)
	e.Categories = []string{"今日头条", "开源模型", "开发工具"}
	for i := range e.Articles {
		switch i {
		case 0:
			e.Articles[i].Category = "今日头条"
		case 1, 2:
			e.Articles[i].Category = "开源模型"
		default:
			e.Articles[i].Category = "开发工具"
		}
	}
	if err := e.Validate(); err != nil {
		t.Fatalf("custom category edition invalid: %v", err)
	}
	if md, err := RenderMarkdown(e); err != nil || !strings.Contains(string(md), "**今日头条**") {
		t.Fatalf("markdown custom category failed: %v", err)
	}
	if wx, err := RenderWeChat(e); err != nil || !strings.Contains(string(wx), "开源模型") {
		t.Fatalf("wechat custom category failed: %v", err)
	}
	if err := BuildSite([]Edition{e}, t.TempDir(), SiteMeta{Title: "Custom Brief", DefaultTheme: ThemeBlueprint}); err != nil {
		t.Fatalf("BuildSite custom category failed: %v", err)
	}
}
