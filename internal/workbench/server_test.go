package workbench

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/toszyrt/ai-brief/internal/brief"
)

func sampleEdition() brief.Edition {
	return brief.Edition{
		Date:    "2026-12-29",
		Title:   "AI 早报",
		Tagline: "测试副标题",
		Articles: []brief.Article{
			{Title: "模型正式发布上线", Category: "要闻", Summary: "新版支持本地批量处理中文文档。", Publisher: "来源A", URL: "https://example.org/1"},
			{Title: "研究取得重要进展", Category: "要闻", Summary: "团队在公开数据集上验证了新方法。", Publisher: "来源B", URL: "https://example.org/2"},
			{Title: "开发工具全面升级", Category: "开发生态", Summary: "开发者可在编辑器里直接运行测试。", Publisher: "来源A", URL: "https://example.org/3"},
			{Title: "新产品面向公众开放", Category: "产品应用", Summary: "用户可上传录音按发言人导出纪要。", Publisher: "来源B", URL: "https://example.org/4"},
			{Title: "行业评测标准更新", Category: "行业动态", Summary: "新条款要求公开测试集版本与环境。", Publisher: "来源A", URL: "https://example.org/5"},
		},
	}
}

func TestValidateLoopbackAddr(t *testing.T) {
	for _, ok := range []string{"127.0.0.1:8787", "localhost:8787", "[::1]:8787"} {
		if err := ValidateLoopbackAddr(ok); err != nil {
			t.Fatalf("rejected loopback %s: %v", ok, err)
		}
	}
	for _, bad := range []string{"0.0.0.0:8787", "192.168.1.5:8787", ":8787", "example.com:8787"} {
		if err := ValidateLoopbackAddr(bad); err == nil {
			t.Fatalf("accepted non-loopback %s", bad)
		}
	}
}

func TestWorkbenchHandlersAndSave(t *testing.T) {
	savePath := filepath.Join(t.TempDir(), "brief.json")
	ed := sampleEdition()
	cands := []brief.Candidate{{Title: "Missed Story", Summary: "Details", Source: "OpenAI", URL: "https://openai.com/missed"}}
	srv, err := NewWithCandidates(ed, savePath, cands)
	if err != nil {
		t.Fatal(err)
	}
	h := srv.Handler()

	// Candidates endpoint
	creq := httptest.NewRequest(http.MethodGet, "/api/candidates", nil)
	crec := httptest.NewRecorder()
	h.ServeHTTP(crec, creq)
	if crec.Code != http.StatusOK || !strings.Contains(crec.Body.String(), "Missed Story") {
		t.Fatalf("GET /api/candidates failed: %d %s", crec.Code, crec.Body.String())
	}

	// Root UI
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "ai-brief 审稿台") {
		t.Fatalf("GET / failed: %d", rec.Code)
	}

	// Preview markdown, blueprint & wechat
	body, _ := json.Marshal(ed)
	for _, q := range []string{"format=html&theme=juya", "format=html&theme=blueprint", "format=wechat", "format=markdown"} {
		req := httptest.NewRequest(http.MethodPost, "/api/preview?"+q, bytes.NewReader(body))
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK || rec.Body.Len() == 0 {
			t.Fatalf("preview %s failed: %d %s", q, rec.Code, rec.Body.String())
		}
	}

	// Reject cross-origin POST
	req = httptest.NewRequest(http.MethodPost, "/api/save", bytes.NewReader(body))
	req.Header.Set("Origin", "https://evil.example")
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for cross-origin save, got %d", rec.Code)
	}

	// Save modified edition
	ed.Articles[0].Commentary = "这是一条审稿台新增的编辑点评。"
	updated, _ := json.Marshal(ed)
	req = httptest.NewRequest(http.MethodPost, "/api/save", bytes.NewReader(updated))
	req.Header.Set("Origin", "http://127.0.0.1:8787")
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("save failed: %d %s", rec.Code, rec.Body.String())
	}
	savedRaw, err := os.ReadFile(savePath)
	if err != nil || !strings.Contains(string(savedRaw), "审稿台新增的编辑点评") {
		t.Fatalf("saved file missing update: %v", err)
	}
}
