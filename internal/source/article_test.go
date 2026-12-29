package source

import (
	"net/http"
	"strings"
	"testing"
)

func TestExtractArticleTextPrefersArticleAndPreservesTables(t *testing.T) {
	page := `<!doctype html><html><body>
	<nav><a href="/">Home</a><a href="/pricing">Pricing</a></nav>
	<main>
		<article>
			<h1>Model X Launch</h1>
			<p>Model X cuts latency by 40% and supports 256K context.</p>
			<table>
				<tr><th>Tier</th><th>Price</th></tr>
				<tr><td>Input</td><td>$0.40 / 1M</td></tr>
				<tr><td>Output</td><td>$1.20 / 1M</td></tr>
			</table>
			<script>console.log("ignore")</script>
		</article>
	</main>
	<footer>Copyright 2026</footer>
	</body></html>`
	got := ExtractArticleText([]byte(page), 1000)
	for _, want := range []string{"Model X Launch", "40%", "Tier | Price", "Input | $0.40 / 1M"} {
		if !strings.Contains(got, want) {
			t.Fatalf("missing %q in %q", want, got)
		}
	}
	for _, unwanted := range []string{"Home", "Copyright", "console.log"} {
		if strings.Contains(got, unwanted) {
			t.Fatalf("unexpected chrome %q in %q", unwanted, got)
		}
	}
}

func TestArticleFetcherSafety(t *testing.T) {
	calls := 0
	client := &http.Client{Transport: newsTransport(func(r *http.Request) (*http.Response, error) {
		calls++
		resp := newsResponse(`<article><p>Official release notes with 128K context and $0.25 pricing.</p></article>`)
		resp.Header = http.Header{"Content-Type": {"text/html; charset=utf-8"}}
		return resp, nil
	})}
	fetch := NewArticleFetcher(client, nil)
	for _, blocked := range []string{
		"http://example.org/post",
		"https://127.0.0.1/secret",
		"https://10.0.0.1/internal",
		"https://localhost/admin",
		"https://example.org/post?api_key=123",
		sampleWechatLink,
		"https://x.com/openai/status/2000000000000000001",
	} {
		if _, err := fetch(t.Context(), blocked); err == nil {
			t.Fatalf("expected %q to be blocked", blocked)
		}
	}
	if calls != 0 {
		t.Fatalf("blocked URLs triggered %d requests", calls)
	}
	text, err := fetch(t.Context(), "https://blog.example.org/release")
	if err != nil || !strings.Contains(text, "128K context") {
		t.Fatalf("unexpected fetch result: %q, %v", text, err)
	}
}
