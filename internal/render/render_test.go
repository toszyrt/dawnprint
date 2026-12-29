package render

import (
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"image/png"
	"os"
	"strings"
	"testing"

	"github.com/toszyrt/dawnprint/internal/brief"
)

func readingDemo(t *testing.T) Edition {
	t.Helper()
	raw, err := os.ReadFile("../../examples/demo.json")
	if err != nil {
		t.Fatal(err)
	}
	var demo struct {
		Date       string
		Candidates []brief.Candidate
		Items      []struct {
			ID int `json:"id"`
		}
	}
	if err := json.Unmarshal(raw, &demo); err != nil {
		t.Fatal(err)
	}
	for i, item := range demo.Items {
		if item.ID != i+1 {
			t.Fatalf("nonconsecutive example id %d", item.ID)
		}
	}
	e, err := brief.Compose(demo.Date, demo.Candidates, string(raw), 0)
	if err != nil || len(e.Articles) != len(demo.Items) || len(e.Articles) != len(demo.Candidates) {
		t.Fatalf("expected all examples to pass editorial checks, got %d: %v", len(e.Articles), err)
	}
	return e
}

func TestPreviewKeepsScriptConstantAndLinksSeparate(t *testing.T) {
	e := readingDemo(t)
	e.Articles[0].URL = "https://example.org/news?a=1&b=2"
	e.Articles[0].Title = "中文标题含 '引号' 和 & 字符"
	page, err := RenderPreview(e)
	if err != nil {
		t.Fatal(err)
	}
	src := string(page)
	for _, fragment := range []string{"内部试稿", "保存长图", "/brief.json?date=" + e.Date,
		"https://example.org/news?a=1&amp;b=2", "中文标题含 &#39;引号&#39; 和 &amp; 字符"} {
		if !strings.Contains(src, fragment) {
			t.Fatalf("missing %q", fragment)
		}
	}
	if strings.Count(src, `target="_blank" rel="noopener noreferrer"`) != len(e.Articles) {
		t.Fatal("expected an isolated source link per story")
	}
	_, after, start := strings.Cut(src, "<script>")
	script, _, end := strings.Cut(after, "</script>")
	digest := sha256.Sum256([]byte(script))
	if !start || !end || strings.Count(src, "<script") != 1 || script != previewScript ||
		PreviewScriptHash() != "sha256-"+base64.StdEncoding.EncodeToString(digest[:]) {
		t.Fatal("CSP hash must cover exactly the fixed script served to the browser")
	}
	printPage, err := sheet(e)
	if err != nil || bytes.Contains(printPage, []byte("<script")) || bytes.Contains(printPage, []byte("<nav")) ||
		bytes.Contains(printPage, []byte("example.org")) {
		t.Fatal("preview controls leaked into the print edition")
	}
	e.Articles[0].URL = "javascript:alert(1)"
	if _, err := RenderPreview(e); err == nil {
		t.Fatal("unsafe source link accepted")
	}
}

func TestNewspaperLayout(t *testing.T) {
	e := readingDemo(t)
	page, err := sheet(e)
	if err != nil {
		t.Fatal(err)
	}
	src := string(page)
	for _, text := range []string{"2026.06.18", "星期四", "模拟样例", "虚构", "今日头条"} {
		if !strings.Contains(src, text) {
			t.Fatalf("missing %q", text)
		}
	}
	for _, a := range e.Articles {
		if strings.Count(src, a.Title) != 1 || !strings.Contains(src, a.Summary) || strings.Contains(src, a.URL) {
			t.Fatalf("invalid body or source URL printed for %s", a.Title)
		}
	}
	for i := range e.Articles {
		e.Articles[i].URL = strings.Replace(e.Articles[i].URL, "example.org", "test.example", 1)
	}
	e.Articles[1].Summary = "对话里写有 & 和单引号 '，换行后继续。"
	page, err = sheet(e)
	if err != nil || strings.Contains(string(page), "模拟样例") || !bytes.Contains(page, []byte("&amp;")) {
		t.Fatalf("escaped text: %v", err)
	}
	e.Articles[1].Summary = "<script>alert(1)</script>"
	var out bytes.Buffer
	if err := RenderPNG(t.Context(), &out, e); err == nil || out.Len() != 0 {
		t.Fatal("rendered unsafe edition")
	}
}

func TestNewspaperPNG(t *testing.T) {
	if os.Getenv("AI_BRIEF_BROWSER") == "" {
		t.Skip("set AI_BRIEF_BROWSER to run full rendering")
	}
	var out bytes.Buffer
	if err := RenderPNG(t.Context(), &out, readingDemo(t)); err != nil {
		t.Fatal(err)
	}
	im, err := png.Decode(&out)
	if err != nil {
		t.Fatal(err)
	}
	if im.Bounds().Dx() != 1080 || im.Bounds().Dy() <= 2500 {
		t.Fatalf("truncated paper: %s", im.Bounds())
	}
}
