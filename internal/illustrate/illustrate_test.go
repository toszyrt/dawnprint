package illustrate

import (
	"encoding/base64"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/toszyrt/dawnprint/internal/brief"
)

type rtFunc func(*http.Request) (*http.Response, error)

func (fn rtFunc) RoundTrip(r *http.Request) (*http.Response, error) { return fn(r) }

func sampleEdition() brief.Edition {
	return brief.Edition{
		Date:  "2026-12-29",
		Title: "晨印 AI 早报",
		Articles: []brief.Article{
			{Title: "模型正式发布上线", Category: "要闻", Summary: "新版支持本地批量处理中文文档。", Publisher: "来源A", URL: "https://example.org/1"},
			{Title: "研究取得重要进展", Category: "要闻", Summary: "团队在公开数据集上验证了新方法。", Publisher: "来源B", URL: "https://example.org/2"},
			{Title: "开发工具全面升级", Category: "开发生态", Summary: "开发者可在编辑器里直接运行测试。", Publisher: "来源A", URL: "https://example.org/3"},
			{Title: "新产品面向公众开放", Category: "产品应用", Summary: "用户可上传录音按发言人导出纪要。", Publisher: "来源B", URL: "https://example.org/4"},
			{Title: "行业评测标准更新", Category: "行业动态", Summary: "新条款要求公开测试集版本与环境。", Publisher: "来源A", URL: "https://example.org/5"},
		},
	}
}

func TestBuildPlanAndGenerate(t *testing.T) {
	ed := sampleEdition()
	outDir := t.TempDir()
	fakePNG := []byte("\x89PNG\r\n\x1a\n00000000")
	b64 := base64.StdEncoding.EncodeToString(fakePNG)

	tr := rtFunc(func(r *http.Request) (*http.Response, error) {
		if r.Header.Get("Authorization") != "Bearer secret-img-key" {
			t.Fatal("missing auth header")
		}
		body, _ := io.ReadAll(r.Body)
		if !strings.Contains(string(body), "strictly no text") {
			t.Fatalf("missing art directive in prompt: %s", body)
		}
		return &http.Response{
			StatusCode: http.StatusOK,
			Body:       io.NopCloser(strings.NewReader(fmt.Sprintf(`{"data":[{"b64_json":%q}]}`, b64))),
		}, nil
	})

	cfg := Config{
		Endpoint:      "https://images.example/v1/images/generations",
		Model:         "gpt-image-1",
		APIKey:        "secret-img-key",
		Style:         StyleJuya,
		Count:         2,
		OutDir:        outDir,
		PublicBaseURL: "https://demo.github.io/dawnprint/assets",
	}
	updated, plan, err := Generate(t.Context(), cfg, ed, tr)
	if err != nil {
		t.Fatal(err)
	}
	if len(plan) != 2 {
		t.Fatalf("expected 2 generated illustrations, got %d", len(plan))
	}
	if updated.Articles[0].ImageURL != "https://demo.github.io/dawnprint/assets/2026-12-29-01.png" ||
		updated.Articles[1].ImageURL != "https://demo.github.io/dawnprint/assets/2026-12-29-02.png" ||
		updated.Articles[2].ImageURL != "" {
		t.Fatalf("unexpected image URLs: %+v", updated.Articles)
	}
	gotBytes, err := os.ReadFile(filepath.Join(outDir, "2026-12-29-01.png"))
	if err != nil || string(gotBytes) != string(fakePNG) {
		t.Fatalf("saved PNG mismatch: %v", err)
	}
}

func TestGenerateRedactsErrorsAndRejectsBadImages(t *testing.T) {
	ed := sampleEdition()
	cfg := Config{
		Endpoint: "https://images.example/v1/images/generations",
		Model:    "flux",
		APIKey:   "super-secret-token",
		OutDir:   t.TempDir(),
	}
	tr := rtFunc(func(r *http.Request) (*http.Response, error) {
		return &http.Response{
			StatusCode: http.StatusOK,
			Body:       io.NopCloser(strings.NewReader(`{"data":[{"b64_json":"bm90LWEtcG5n"}]}`)),
		}, nil
	})
	if _, _, err := Generate(t.Context(), cfg, ed, tr); err == nil || strings.Contains(err.Error(), "super-secret-token") {
		t.Fatalf("expected bad image rejection without leaking key, got %v", err)
	}
}
