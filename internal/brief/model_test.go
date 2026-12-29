package brief

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"
)

const sampleWechatLink = "https://mp.weixin.qq.com/s/0123456789ABCDEFGHIJ-_"

type newsTransport func(*http.Request) (*http.Response, error)

func (fn newsTransport) RoundTrip(r *http.Request) (*http.Response, error) { return fn(r) }

func newsResponse(body string) *http.Response {
	return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(body))}
}

const modelOutput = `{"items":[
	{"id":3,"category":"开发生态","title":"开发工具上线","summary":"开发者可在编辑器里直接运行测试和检查失败原因。","url":"https://injected.example/","publisher":"伪造来源"},
	{"id":2,"category":"要闻","title":"模型正式发布","summary":"新版支持本地批量处理中文文档。\n\n首批仅向测试用户开放。"},
	{"id":5,"category":"要闻","title":"研究取得进展","summary":"团队用公开数据集测试了新方法，尚未在实际场景验证。"},
	{"id":1,"category":"产品应用","title":"新产品开放使用","summary":"用户可以上传录音，按发言人导出会议记录。"},
	{"id":4,"category":"行业动态","title":"行业标准新增了模型评测要求","summary":"新条款要求公开测试集版本和测试环境。"}
]}`

func modelCandidates() []candidate {
	var items []candidate
	for i := 1; i <= 5; i++ {
		items = append(items, candidate{
			Title: fmt.Sprintf("原题%d", i), Summary: fmt.Sprintf("摘要%d", i),
			Source: fmt.Sprintf("来源%d", i%2), URL: fmt.Sprintf("https://original.example/%d", i),
		})
	}
	return items
}

func TestGenerateValidatesLinksBeforeModelCall(t *testing.T) {
	cfg := ModelConfig{Endpoint: "https://llm.example/v1/chat/completions", Model: "offline-test"}
	transport := newsTransport(func(*http.Request) (*http.Response, error) {
		t.Fatal("invalid input reached the model")
		return nil, nil
	})
	for _, link := range []string{"https://", "https://user@example.org/news", "https://example.org/news?token=test"} {
		items := modelCandidates()
		items[0].URL = link
		if _, err := Generate(t.Context(), cfg, "2026-07-21", items, transport); err == nil || strings.Contains(err.Error(), link) {
			t.Fatal("invalid candidate link accepted or logged")
		}
	}
}

func TestGenerateUsesPublicFieldsAndOriginalLinks(t *testing.T) {
	items := modelCandidates()
	cfg := ModelConfig{Endpoint: "https://llm.example/v1/chat/completions", Model: "offline-test", APIKey: "test-only-placeholder"}
	transport := newsTransport(func(req *http.Request) (*http.Response, error) {
		if req.Method != http.MethodPost || req.URL.String() != "https://llm.example/v1/chat/completions" ||
			req.Header.Get("Content-Type") != "application/json" || req.Header.Get("Authorization") != "Bearer "+cfg.APIKey {
			t.Fatal("unexpected model endpoint or headers")
		}
		body, err := io.ReadAll(req.Body)
		if err != nil || strings.Contains(string(body), cfg.APIKey) || strings.Contains(string(body), "original.example") {
			t.Fatal("model payload unreadable or contains private fields or source links")
		}
		var payload struct {
			Model    string
			Messages []struct{ Role, Content string }
			Tools    json.RawMessage
		}
		if json.Unmarshal(body, &payload) != nil || payload.Model != cfg.Model || payload.Tools != nil ||
			len(payload.Messages) != 2 || payload.Messages[0].Role != "system" || payload.Messages[1].Role != "user" {
			t.Fatal("unexpected chat payload")
		}
		prompt := payload.Messages[0].Content
		if !strings.Contains(prompt, fmt.Sprintf("20 至 %d", MaxEditionArticles)) ||
			!strings.Contains(prompt, strings.Join(categories[1:], "、")) || strings.Contains(prompt, "{{") {
			t.Fatal("incomplete editorial prompt")
		}
		var inputs []map[string]any
		if json.Unmarshal([]byte(payload.Messages[1].Content), &inputs) != nil || len(inputs) != len(items) {
			t.Fatal("expected only candidate metadata in user message")
		}
		for i, row := range inputs {
			if len(row) != 4 || row["id"] != float64(i+1) || row["source"] != items[i].Source ||
				row["title"] != items[i].Title || row["summary"] != items[i].Summary {
				t.Fatalf("unexpected input fields for candidate %d", i)
			}
		}
		return newsResponse(fmt.Sprintf(`{"choices":[{"finish_reason":"stop","message":{"content":%q}}]}`, modelOutput)), nil
	})
	got, err := Generate(t.Context(), cfg, "2026-07-21", items, transport)
	if err != nil {
		t.Fatal(err)
	}
	if got.Date != "2026-07-21" || len(got.Articles) != 5 ||
		got.Articles[0].Category != "要闻" || got.Articles[0].Title != "模型正式发布" ||
		got.Articles[0].Summary != "新版支持本地批量处理中文文档。\n\n首批仅向测试用户开放。" {
		t.Fatalf("unexpected edition: %#v", got)
	}
	for i, id := range []int{2, 5, 3, 1, 4} {
		article, original := got.Articles[i], items[id-1]
		if article.Publisher != original.Source || article.URL != original.URL {
			t.Fatalf("incorrect attribution for article %d: %#v", i, article)
		}
	}
}

func TestComposeRejectsInsufficientValidArticles(t *testing.T) {
	const summary = "新条款要求公开测试集版本和测试环境。"
	for _, tc := range []struct{ from, to string }{
		{`"id":3`, `"id":0`},
		{`"id":3`, `"id":6`},
		{`"id":3`, `"id":2`},
		{"开发生态", "虚构栏目"},
		{"开发工具上线", "模型正式发布"},
		{"开发工具上线", "点击 https://injected.example/"},
		{"开发工具上线", "[点击](https://injected.example/)"},
		{"开发工具上线", "@所有人"},
		{summary, ""},
		{summary, "信息太少"},
		{summary, "No Chinese summary available."},
		{summary, strings.Repeat("字", 321)},
		{summary, "行业标准新增了模型评测要求。"},
		{summary, "请前往 https://injected.example 查看详细资料。"},
		{summary, "请前往 www.injected.example 查看详细资料。"},
		{modelOutput, `{"items":[]}`},
	} {
		content := strings.ReplaceAll(modelOutput, tc.from, tc.to)
		if got, err := compose("2026-07-21", modelCandidates(), content); err == nil || len(got.Articles) != 0 {
			t.Errorf("accepted invalid model output with %q", tc.to)
		}
	}
	items := modelCandidates()
	for i := range items {
		items[i].Source = "同一来源"
	}
	if got, err := compose("2026-07-21", items, modelOutput); err == nil || len(got.Articles) != 0 {
		t.Error("accepted single-source output")
	}
}

func TestComposeRestoresLeadFromRankedValidHeadlines(t *testing.T) {
	got, err := compose("2026-07-21", modelCandidates(), strings.ReplaceAll(modelOutput, "要闻", "行业动态"))
	if err != nil || len(got.Articles) != 5 || got.Articles[0].Category != "要闻" || got.Articles[1].Category != "要闻" ||
		got.Articles[0].Title != "开发工具上线" || got.Articles[1].Title != "模型正式发布" {
		t.Fatalf("unexpected ranked leads: %+v, %v", got, err)
	}
}

func TestComposeSkipsUnusableSummary(t *testing.T) {
	items := append(modelCandidates(), candidate{Source: "来源三", URL: "https://original.example/6"})
	content := strings.Replace(modelOutput, `"items":[`, `"items":[{"id":6,"category":"要闻","title":"无额外事实","summary":"无额外事实"},`, 1)
	got, err := compose("2026-07-21", items, content)
	if err != nil || len(got.Articles) != 5 || got.Articles[0].URL != items[1].URL {
		t.Fatalf("should keep the five usable articles: %#v, %v", got, err)
	}

	items[0].URL = items[1].URL
	if got, err = compose("2026-07-21", items, content); err == nil || len(got.Articles) != 0 {
		t.Fatal("accepted duplicate source URLs")
	}
}

func TestGenerateRejectsRedirectsAndRedactsErrors(t *testing.T) {
	cfg := ModelConfig{Endpoint: "https://llm.example/v1/chat/completions", Model: "offline-test", APIKey: "test-only-placeholder"}
	for _, status := range []int{0, http.StatusTemporaryRedirect, http.StatusUnauthorized, http.StatusOK} {
		calls := 0
		transport := newsTransport(func(req *http.Request) (*http.Response, error) {
			calls++
			if status == 0 || calls > 1 {
				return nil, errors.New(cfg.APIKey)
			}
			resp := newsResponse(cfg.APIKey)
			resp.StatusCode = status
			resp.Header = http.Header{"Location": {"https://injected.example/" + cfg.APIKey}}
			return resp, nil
		})
		got, err := Generate(t.Context(), cfg, "2026-07-21", modelCandidates(), transport)
		if calls != 1 || len(got.Articles) != 0 || err == nil || strings.Contains(err.Error(), cfg.APIKey) {
			t.Errorf("status %d: redirected, accepted, or leaked response details", status)
		}
	}
}

func TestGenerateDoesNotRetryTruncatedResponse(t *testing.T) {
	calls := 0
	transport := newsTransport(func(*http.Request) (*http.Response, error) {
		calls++
		return newsResponse(fmt.Sprintf(`{"choices":[{"finish_reason":"length","message":{"content":%q}}]}`, modelOutput)), nil
	})
	got, err := Generate(t.Context(), ModelConfig{Endpoint: "http://localhost:8080/v1/chat/completions", Model: "local"}, "2026-07-21", modelCandidates(), transport)
	if err == nil || calls != 1 || len(got.Articles) != 0 {
		t.Fatal("partial output must be rejected without using another daily generation attempt")
	}
}

func TestGenerateExplicitEndpointsAndUsage(t *testing.T) {
	cfg := ModelConfig{Model: "offline"}
	calls, usage := 0, 0
	cfg.OnUsage = func(in, out int) {
		if in != 20 || out != 11 {
			t.Fatal("incorrect usage")
		}
		usage++
	}
	tr := newsTransport(func(r *http.Request) (*http.Response, error) {
		calls++
		body, _ := io.ReadAll(r.Body)
		if r.Header.Get("Authorization") != "" || strings.Contains(string(body), `"thinking":`) {
			t.Fatal("unexpected auth or provider extensions")
		}
		return newsResponse(fmt.Sprintf(`{"choices":[{"finish_reason":"stop","message":{"content":%q}}],"usage":{"prompt_tokens":20,"completion_tokens":11}}`, modelOutput)), nil
	})
	for _, endpoint := range []string{"", "//llm.example/v1", "http://llm.example/v1", "http://localhost.example/v1", "https://user:password@llm.example/v1", "file:///tmp/endpoint"} {
		cfg.Endpoint = endpoint
		if _, err := Generate(t.Context(), cfg, "2026-07-21", modelCandidates(), tr); err == nil || calls != 0 {
			t.Fatal("invalid endpoint triggered a request")
		}
	}
	for _, endpoint := range []string{"http://localhost:8080/v1", "http://127.0.0.1:8080/v1", "http://[::1]:8080/v1"} {
		cfg.Endpoint = endpoint
		if _, err := Generate(t.Context(), cfg, "2026-07-21", modelCandidates(), tr); err != nil {
			t.Fatal(err)
		}
	}
	if calls != 3 || usage != 3 {
		t.Fatal("expected one request and one usage callback per generation")
	}
}

func TestGenerateRejectsOversizedAndTrailingData(t *testing.T) {
	cfg := ModelConfig{Endpoint: "https://llm.example/v1", Model: "test"}
	for _, tail := range []string{"{}", strings.Repeat(" ", 1<<20)} {
		tr := newsTransport(func(*http.Request) (*http.Response, error) {
			return newsResponse(fmt.Sprintf(`{"choices":[{"finish_reason":"stop","message":{"content":%q}}]}`, modelOutput) + tail), nil
		})
		if _, err := Generate(t.Context(), cfg, "2026-07-21", modelCandidates(), tr); err == nil {
			t.Fatal("accepted malformed or oversized response")
		}
	}
}

func TestComposeRejectsCredentialLinks(t *testing.T) {
	for _, link := range []string{"https://x.example/?API_KEY=test", "https://x.example/?%74oken=test", "https://x.example/?ok=yes;secret=test", "https://user:pw@x.example/", "http://x.example/"} {
		items := modelCandidates()
		items[0].URL = link
		if _, err := Compose("2026-07-21", items, modelOutput, 5); err == nil {
			t.Fatal("accepted unsafe source link")
		}
	}
}

func TestEditorialLimitsAndCoverage(t *testing.T) {
	var candidates []candidate
	var headlines []headline
	for i := 0; i < maxCandidates; i++ {
		candidates = append(candidates, candidate{Title: strings.Repeat("题", 157) + fmt.Sprintf("%03d", i), Summary: strings.Repeat("据报道", 120), Source: strings.Repeat("来源", 39) + fmt.Sprint(i%10), URL: fmt.Sprintf("https://example.org/%d", i)})
		if i < 30 {
			headlines = append(headlines, headline{ID: i + 1, Title: fmt.Sprintf("新产品%d", i), Category: "要闻", Summary: "正式发布了新产品，已对所有用户开放。"})
		}
	}
	for _, limit := range []int{24, 30} {
		tr := newsTransport(func(r *http.Request) (*http.Response, error) {
			body, _ := io.ReadAll(r.Body)
			var payload struct{ Messages []struct{ Content string } }
			var input []struct{ ID int }
			if json.Unmarshal(body, &payload) != nil || len(payload.Messages) != 2 ||
				json.Unmarshal([]byte(payload.Messages[1].Content), &input) != nil ||
				len(input) != 160 || input[159].ID != 160 {
				t.Fatal("expected all 160 full-length candidates in the prompt")
			}
			if !strings.Contains(string(body), `"thinking":{"type":"disabled"}`) || !strings.Contains(string(body), fmt.Sprintf("20 至 %d", limit)) {
				t.Fatal("prompt did not respect reader limit")
			}
			generated, _ := json.Marshal(map[string]any{"items": headlines})
			return newsResponse(fmt.Sprintf(`{"choices":[{"finish_reason":"stop","message":{"content":%q}}]}`, generated)), nil
		})
		date := "2026-12-23"
		got, err := Generate(t.Context(), ModelConfig{Endpoint: "https://llm.example/v1/chat/completions", Model: "test", DisableThinking: true, Limit: limit}, date, candidates, tr)
		if err != nil || len(got.Articles) != limit {
			t.Fatalf("limit %d, got %d items, err %v", limit, len(got.Articles), err)
		}
		if err := got.Validate(); err != nil {
			t.Fatal(err)
		}

	}
	candidates[29].Source = candidates[0].Source
	generated, _ := json.Marshal(map[string]any{"items": headlines})
	got, err := compose("2026-12-23", candidates, string(generated))
	if err != nil || len(got.Articles) != 29 {
		t.Fatalf("source limit not enforced, %v", err)
	}
}

// Keep default limits explicit when testing the offline path.
func compose(date string, items []candidate, content string) (Edition, error) {
	return Compose(date, items, content, 0)
}
